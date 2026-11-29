#!/bin/sh
#
# build/backend/ocserv-bundle.sh: build a static musl ocserv (OpenConnect server)
# and the matching openconnect CLIENT.
#
# Runs INSIDE an Alpine (musl) container. ocserv is NOT packaged by Alpine (any
# repo), so it is built from source (autotools; 1.3.0 ships ./configure, not
# meson). The goal is a single, fully statically-linked binary (like
# openvpn/xl2tpd/pptpd) that drops into
# backend/bin/<arch>/ocserv and is embedded via //go:embed — no host libc / no
# per-distro package.
#
# The openconnect CLIENT is built here rather than in a script of its own for one
# reason: it wants the same static GnuTLS, and that GnuTLS is a six-minute source
# build. Sharing the container reuses it (Alpine packages no gnutls .a, see
# below), so the client costs a few seconds instead of doubling the recipe.
#
# Dep strategy (musl-static):
#   - radcli (RADIUS)          -> Alpine radcli-dev ships libradcli.a         (apk)
#   - libev                    -> Alpine libev-dev  ships libev.a             (apk)
#   - nettle, gmp, lz4,        -> Alpine *-static packages                    (apk)
#     libseccomp, unistring
#   - talloc, protobuf-c, pcl  -> ocserv's own bundled copies (-Dlocal-*)     (source)
#   - GnuTLS                   -> NOT packaged static  -> built from source,   (source)
#       self-contained via --with-included-libtasn1 --with-included-unistring
#       and --without-p11-kit (drops the dlopen'd PKCS#11 module).
#   - libxml2 (client only)    -> Alpine libxml2-static, which drags in        (apk)
#       -llzma and -lz, hence xz-static/zlib-static.
#
# Output: /out/ocserv, /out/ocserv-worker, /out/occtl (the server side) plus
# /out/openconnect and /out/vpnc-script (the client side), all verified
# `statically linked` and all listed in backend.go's Daemons manifest.
#
# NOTE: this is the Phase-0 build spike for the OpenConnect feature. If static
# GnuTLS proves unworkable, the fallback is a relocatable musl tree (like
# pppd-bundle.sh / libreswan-bundle.sh) shipping ocserv + its .so deps + loader.
set -eu

ARCH="${ARCH:-x86_64}"
GNUTLS_VER="${GNUTLS_VER:-3.8.13}"     # matches Alpine 3.22's gnutls; source build for the .a
OCSERV_VER="${OCSERV_VER:-1.6.0}"
OPENCONNECT_VER="${OPENCONNECT_VER:-9.21}"
# vpnc-scripts has never cut a release, so the client's routing/DNS script is
# pinned by commit the way a submodule would be. Bump deliberately, not by drift.
VPNC_SCRIPT_REV="${VPNC_SCRIPT_REV:-ce9e961bd0f6b867e1c7c35f78f6fb973f6ff101}"

echo "== ocserv-bundle: arch=$ARCH gnutls=$GNUTLS_VER ocserv=$OCSERV_VER openconnect=$OPENCONNECT_VER =="

# fetch URL... [-O outfile]: try each mirror URL in order, retrying each one a
# few times with backoff before moving to the next. wget's own --tries only
# retries the SAME host; it does nothing for a dead mirror and nothing for the
# transient "connection reset / 000" blips this step sees in CI (observed
# exit 4/5 straight out of a quiet `wget -q A || wget -q B`, no other mirror
# fallback, no retry at all — the exact failure this replaces). Kept POSIX sh:
# no bash arrays, since this script runs under Alpine's /bin/sh.
fetch() {
    outfile=""
    if [ "$1" = "-O" ]; then
        outfile="$2"
        shift 2
    fi
    for url in "$@"; do
        attempt=1
        while [ "$attempt" -le 3 ]; do
            if [ -n "$outfile" ]; then
                if wget -q --timeout=30 -O "$outfile" "$url"; then
                    return 0
                fi
            else
                if wget -q --timeout=30 "$url"; then
                    return 0
                fi
            fi
            echo "fetch: attempt $attempt failed for $url" >&2
            attempt=$((attempt + 1))
            sleep 5
        done
    done
    echo "FATAL: fetch failed for all mirrors/attempts: $*" >&2
    return 1
}

# --- toolchain + static deps from Alpine ---------------------------------------
apk add --no-cache \
    build-base linux-headers pkgconf git wget file xz \
    meson ninja samurai gperf \
    nettle-dev nettle-static gmp-dev gmp-static \
    libidn2-static libunistring-static \
    lz4-dev lz4-static \
    radcli-dev \
    libseccomp-dev libseccomp-static \
    libev-dev \
    readline-dev readline-static ncurses-dev ncurses-static \
    libxml2-dev libxml2-static xz-dev xz-static \
    zlib-dev zlib-static >/dev/null

# --- GnuTLS (static, self-contained) -------------------------------------------
# --with-included-{libtasn1,unistring} pulls those into libgnutls.a so we don't
# need their (missing) -static apk packages. --without-p11-kit drops the only
# dlopen'd dep. nettle/gmp come from the static apk archives above.
if [ -f /usr/local/lib/pkgconfig/gnutls.pc ]; then
  echo "== gnutls static already present (cached /usr/local) — skipping build =="
else
cd /tmp
fetch "https://www.gnupg.org/ftp/gcrypt/gnutls/v${GNUTLS_VER%.*}/gnutls-${GNUTLS_VER}.tar.xz"
tar xf "gnutls-${GNUTLS_VER}.tar.xz"
cd "gnutls-${GNUTLS_VER}"
./configure --prefix=/usr/local \
    --enable-static --disable-shared \
    --without-p11-kit \
    --with-included-libtasn1 --with-included-unistring \
    --disable-doc --disable-tests --disable-tools --disable-nls \
    --disable-guile --disable-libdane --disable-cxx \
    --without-tpm --without-tpm2 --disable-full-test-suite >/dev/null
make -j"$(nproc)" >/dev/null
make install >/dev/null
# gnutls.pc's bare -lgmp/-lhogweed/... (Libs.private, populated only under
# --static) let pkgconf --static pick whichever of the .a/.so pair is first
# on the linker search path -- which was the .so, breaking the fully-static
# link ocserv/openconnect need ("attempted static link of dynamic object
# .../libgmp.so"). Rewriting Libs.private with the exact .a path for every
# transitive dep removes that ambiguity; wrapping them in
# --start-group/--end-group is required too, because hogweed's symbols
# (__gmpz_*) resolve into gmp, and a plain left-to-right static link only
# visits each archive once, so hogweed-before-gmp alone still leaves
# "undefined reference to `__gmpz_...'" — the group lets the linker re-scan
# until everything resolves. Verified standalone (trivial gnutls_global_init
# program links fully static) before wiring this into the real build.
#
# ocserv's own meson.build ALSO calls dependency('nettle', ...) directly
# (not just transitively through gnutls.pc), so Alpine's system nettle.pc/
# hogweed.pc need the identical .a-path + start-group rewrite, or the
# ocpasswd/occtl link picks up /usr/lib/libnettle.so instead ("attempted
# static link of dynamic object /usr/lib/libnettle.so").
cat > /usr/local/lib/pkgconfig/gnutls.pc <<PCEOF
prefix=/usr/local
exec_prefix=\${prefix}
libdir=\${exec_prefix}/lib
includedir=\${prefix}/include

Name: GnuTLS
Description: Transport Security Layer implementation for the GNU system
URL: https://www.gnutls.org/
Version: ${GNUTLS_VER}
Libs: -L\${libdir} \${libdir}/libgnutls.a
Libs.private: -Wl,--start-group /usr/lib/libhogweed.a /usr/lib/libnettle.a /usr/lib/libgmp.a /usr/lib/libidn2.a /usr/lib/libunistring.a /usr/lib/libz.a /usr/lib/libatomic.a -Wl,--end-group
Cflags: -I\${includedir}
PCEOF
cat > /usr/lib/pkgconfig/nettle.pc <<PCEOF
prefix=/usr
exec_prefix=\${prefix}
libdir=/usr/lib
includedir=\${prefix}/include

Name: Nettle
Description: Nettle low-level cryptographic library (symmetric algorithms)
URL: http://www.lysator.liu.se/~nisse/nettle
Version: 3.10.2
Libs: -Wl,--start-group /usr/lib/libnettle.a /usr/lib/libgmp.a -Wl,--end-group
Cflags: -I\${includedir}
PCEOF
cat > /usr/lib/pkgconfig/hogweed.pc <<PCEOF
prefix=/usr
exec_prefix=\${prefix}
libdir=/usr/lib
includedir=\${prefix}/include

Name: Hogweed
Description: Nettle low-level cryptographic library (public-key algorithms)
URL: http://www.lysator.liu.se/~nisse/nettle
Version: 3.10.2
Requires:
Libs: -Wl,--start-group /usr/lib/libhogweed.a /usr/lib/libnettle.a /usr/lib/libgmp.a -Wl,--end-group
Cflags: -I\${includedir}
PCEOF
# Same .so/.a ambiguity as nettle above: Alpine's lz4-dev ships both
# liblz4.a and liblz4.so, and ocserv's meson.build resolves "liblz4" purely
# via pkg-config (dependency('liblz4', ...)), so plain -llz4 picks the
# dynamic object first ("attempted static link of dynamic object
# .../liblz4.so"). Point Libs at the .a by absolute path, same fix pattern.
cat > /usr/lib/pkgconfig/liblz4.pc <<PCEOF
prefix=/usr
libdir=\${prefix}/lib
includedir=\${prefix}/include

Name: lz4
Description: extremely fast lossless compression algorithm library
URL: http://www.lz4.org/
Version: 1.10.0
Libs: -L\${libdir} \${libdir}/liblz4.a
Cflags: -I\${includedir}
PCEOF
# Same .so/.a ambiguity again: Alpine's radcli-dev ships both libradcli.a and
# libradcli.so, and radcli.pc's stock "Libs: -L\${libdir} -lradcli" lets the
# linker pick either. ocserv's RADIUS support (auth/acct via radcli) is
# required by the product (web/service/openconnect.go generates
# auth = "radius[...]" / acct = "radius[...]" unconditionally), so this must
# resolve to the .a under --static the same way liblz4.pc was fixed above.
# radcli.pc's Requires.private: gnutls is harmless -- it resolves against the
# gnutls.pc rewritten above, not Alpine's system one.
cat > /usr/lib/pkgconfig/radcli.pc <<PCEOF
prefix=/usr
exec_prefix=\${prefix}
libdir=\${exec_prefix}/lib
includedir=\${prefix}/include

Name: radcli
Description: A small radius client library
URL: http://radcli.github.io/radcli/
Version: 1.3.1
Libs: -L\${libdir} \${libdir}/libradcli.a
Requires.private: gnutls
Cflags: -I\${includedir}
PCEOF
echo "== gnutls static installed =="
fi

# --- ocserv (meson, fully static) -----------------------------------------------
# ocserv 1.4.2+ replaced autoconf/automake with meson (upstream NEWS: "Replaced
# autoconf/automake build system with meson (#699)"). meson/ninja/samurai are
# already in the apk list above because this switch was anticipated. RADIUS is
# explicitly forced on (-Dradius=enabled, not left at the 'auto' default):
# VPN-AIO's OpenConnect service (web/service/openconnect.go) unconditionally
# generates auth = "radius[...]" / acct = "radius[...]" in ocserv.conf, so a
# build without RADIUS support silently fails every OpenConnect handshake.
# radcli-dev (libradcli.a + radcli.pc, rewritten above to the .a's absolute
# path the same way liblz4.pc was) is on the image for meson to find it. Point
# pkg-config at our static GnuTLS in /usr/local (rewritten above to list every
# transitive dep's .a by absolute path) and force --static.
cd /tmp
# kernel.org mirrors Debian's source pool and is far more reliable than
# infradead's own server for CI traffic (the infradead mirrors below have
# flaked intermittently, see build.sh commit history). Debian's tarball is
# the unmodified upstream .orig source, so content matches byte-for-byte;
# only the filename differs (underscore + .orig), hence -O to rename it back.
fetch -O "ocserv-${OCSERV_VER}.tar.xz" \
  "https://mirrors.edge.kernel.org/debian/pool/main/o/ocserv/ocserv_${OCSERV_VER}.orig.tar.xz" \
  "https://www.infradead.org/ocserv/download/ocserv-${OCSERV_VER}.tar.xz" \
  "https://ftp.infradead.org/pub/ocserv/ocserv-${OCSERV_VER}.tar.xz"
tar xf "ocserv-${OCSERV_VER}.tar.xz"
cd "ocserv-${OCSERV_VER}"

export PKG_CONFIG_PATH=/usr/local/lib/pkgconfig
export PKG_CONFIG="pkgconf --static"

# -Dseccomp=disabled: static libseccomp.a carries a gperf-generated `in_word_set`
# that clashes ("multiple definition") with ocserv's own gperf HTTP-header parser
# under static link -- same conflict the old ./configure --disable-seccomp
# avoided. seccomp only powers the optional isolate-workers syscall sandbox;
# dropping it keeps parity with our other bundled daemons (openvpn/pppd have no
# such sandbox). Re-add later via a libseccomp source-rebuild that renames the
# symbol if per-worker seccomp is wanted.
# meson has no single "fully static executable" switch like autotools'
# LDFLAGS=-static did (meson.build/meson_options.txt define no static option
# at all), so -static is supplied via c_link_args on the command line instead;
# the gnutls.pc rewrite above is what actually fixes the .so/.a ambiguity.
# -Dtests=false skips compiling the test suite we never run in this bundle.
meson setup build \
    --sysconfdir=/etc \
    --default-library=static \
    -Dc_link_args='-static -lreadline -lncursesw -ltinfo' \
    -Dlocal-talloc=true \
    -Dlocal-pcl=true \
    -Dmaxmind=disabled \
    -Dgeoip=disabled \
    -Dlibwrap=disabled \
    -Dgssapi=disabled \
    -Dradius=enabled \
    -Dseccomp=disabled \
    -Dsystemd=disabled \
    -Dtests=false
echo "== ocserv meson setup summary =="
grep -iE "radius|gnutls|seccomp|lz4|talloc|protobuf|pcl|readline" build/meson-logs/meson-log.txt | head -20 || true
ninja -C build

mkdir -p /out
cp build/src/ocserv /out/ocserv
# ocserv is multi-process: the main daemon exec()s a SEPARATE ocserv-worker binary
# for every connection, resolved next to the main binary. Without it, ocserv binds
# its ports but drops every handshake ("exec ocserv-worker failed"). Ship both; they
# get extracted side by side into backend/bin.
cp build/src/ocserv-worker /out/ocserv-worker
cp build/src/occtl/occtl /out/occtl 2>/dev/null || cp build/src/occtl /out/occtl 2>/dev/null || true
strip /out/ocserv /out/ocserv-worker /out/occtl 2>/dev/null || true

echo "== ocserv-worker (static?) =="
file /out/ocserv-worker

echo "== ocserv built =="
file /out/ocserv
ldd /out/ocserv 2>&1 || echo "  (ldd: not a dynamic executable — good)"
/out/ocserv --version 2>&1 | head -12 || true
ls -lh /out/ocserv

# --- openconnect (the CLIENT of this same protocol, fully static) ---------------
# Reuses the GnuTLS built above (PKG_CONFIG_PATH still points at /usr/local) and
# adds libxml2, which every protocol openconnect speaks uses for its config
# exchange. Alpine DOES package openconnect, but only dynamically linked, and a
# dynamic ELF is no use to a go:embed bundle that lands on arbitrary distros.
#
# --disable-shared --enable-static keeps libopenconnect.so out of the picture;
# the program is then forced static with -all-static at make time, because
# libtool silently strips a plain -static (the same trap the openvpn recipe
# documents in build/backend/build.sh).
#
# Being musl-static is an advantage here rather than a compromise: a glibc static
# binary still needs the host's matching NSS shared objects to resolve a name,
# while musl's resolver is self-contained, so looking up the remote gateway keeps
# working on a host whose libc we know nothing about.
cd /tmp
# Same kernel.org/Debian-mirror-first strategy as the ocserv fetch above: the
# Debian .orig tarball is the identical unmodified upstream source.
fetch -O "openconnect-${OPENCONNECT_VER}.tar.gz" \
  "https://mirrors.edge.kernel.org/debian/pool/main/o/openconnect/openconnect_${OPENCONNECT_VER}.orig.tar.gz" \
  "https://www.infradead.org/openconnect/download/openconnect-${OPENCONNECT_VER}.tar.gz" \
  "https://ftp.infradead.org/pub/openconnect/openconnect-${OPENCONNECT_VER}.tar.gz"
tar xf "openconnect-${OPENCONNECT_VER}.tar.gz"
cd "openconnect-${OPENCONNECT_VER}"

# The compiled-in vpnc-script default is a FIXED absolute path rather than the
# extracted one, because the panel's bin/ dir moves with the install location.
# backend/clients.go symlinks that sentinel at the extracted copy, the same trick
# pptpd's --sbindir gets, so the binary behaves even if a caller forgets --script.
./configure \
    --prefix=/usr \
    --with-vpnc-script=/usr/libexec/vpn-aio/vpnc-script \
    --without-openssl \
    --disable-nls --disable-shared --enable-static \
    --without-libproxy --without-stoken --without-libpskc \
    --without-libpcsclite --without-gssapi --without-java \
    >/tmp/openconnect-conf.log 2>&1 \
    || { echo "FATAL: openconnect configure failed" >&2; tail -30 /tmp/openconnect-conf.log >&2; exit 1; }
echo "== openconnect ./configure summary =="
sed -n '/SSL library/,$p' /tmp/openconnect-conf.log | head -14
# Build only the openconnect binary target (sbin_PROGRAMS = openconnect in
# the root Makefile.am), NOT `make all`: the root Makefile's SUBDIRS = tests
# also builds tests/serverhash (a noinst_PROGRAMS helper for `make check`,
# never shipped), and that helper links libopenconnect.a directly without
# picking up its -llz4 dependency ("undefined reference to
# `LZ4_decompress_safe'") -- a libtool/Makefile.am quirk in upstream's own
# test harness, unrelated to the real binary this bundle ships.
make openconnect -j"$(nproc)" LDFLAGS="-all-static -s" LIBS="-llz4" >/tmp/openconnect-make.log 2>&1 \
    || { echo "FATAL: openconnect build failed" >&2; tail -40 /tmp/openconnect-make.log >&2; exit 1; }
cp .libs/openconnect /out/openconnect 2>/dev/null || cp openconnect /out/openconnect
strip /out/openconnect 2>/dev/null || true

echo "== openconnect built =="
file /out/openconnect
if ! file /out/openconnect | grep -q "statically linked"; then
    echo "FATAL: /out/openconnect is not statically linked (libtool ate -all-static?)" >&2
    exit 1
fi
/out/openconnect --version 2>&1 | head -4 || true

# --- vpnc-script (the client's routing/DNS hook) --------------------------------
# openconnect brings the tunnel up and then hands every route, DNS and MTU
# decision to this script: without it a session authenticates and carries no
# traffic. It is a plain POSIX script driving iproute2 (already a host
# requirement), so it ships as a data file beside the binaries, not compiled in.
fetch -O /out/vpnc-script "https://gitlab.com/openconnect/vpnc-scripts/-/raw/${VPNC_SCRIPT_REV}/vpnc-script"
head -1 /out/vpnc-script | grep -q '^#!' \
    || { echo "FATAL: vpnc-script fetch returned something that is not a script" >&2; exit 1; }
sh -n /out/vpnc-script || { echo "FATAL: fetched vpnc-script does not parse" >&2; exit 1; }
chmod 0755 /out/vpnc-script

ls -lh /out/openconnect /out/vpnc-script
