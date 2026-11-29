# Project Progress & State

آخرین به‌روزرسانی: 2026-11-29 (ذخیرهٔ وضعیت — **مانع ۱ (RADIUS در ocserv 1.6.0) رفع و تأیید شد**؛ **مانع ۲ (تست واقعی اتصال) تا حد زیادی تأیید شد: TLS handshake + احراز هویت RADIUS + DTLS handshake هر سه موفق بودند**، اما تست عبور ترافیک واقعی متوقف شد چون اجرای کلاینت `openconnect` با `route=default` روی خودِ سرور `sweden` باعث قطع کامل شبکهٔ سرور شد (دو بار نیاز به ریبوت پیدا کرد) — **هیچ‌کدام از کارهای ocserv 1.6.0 هنوز commit نشده**، چون کپی تست روی سرور حذف و پاک‌سازی شد)

Project root: `C:\Users\mef\Documents\OpenCode Projects\VPN-AIO`

## وضعیت فعلی (Current Status)

- **نسخهٔ منتشرشده: v7.1.1** (بدون تغییر). سه کامیت این نشست روی `main` محلی هستند، **push نشده‌اند** و **ریلیز جدیدی ساخته نشده**.
- **درخواست کاربر:** پیش از شروع یک «فیچر بزرگ جدید» (که هنوز توضیح داده نشده)، هسته‌های پشت این پروتکل‌ها بررسی و به نسخه‌های امن/به‌روز ارتقا یابند: AnyTLS, TUIC, NaiveProxy, L2TP, IPsec, PPTP, OpenVPN, OpenConnect (cisco), SSTP, IKEv2, WireGuard (C), AmneziaWG, GRE, MTProto Proxy, SSH, RADIUS.
- **نگاشت پروتکل -> هسته/دیمون در کد:**
  - AnyTLS / TUIC / NaiveProxy / WireGuard / AmneziaWG -> **sing-box** (یک باینری)
  - L2TP -> **xl2tpd** (بدون پین نسخه؛ `git clone --depth 1` از HEAD) + لایهٔ IPsec با **libreswan**
  - IPsec / IKEv1 در L2TP-IPsec -> **libreswan**
  - IKEv2 -> **strongswan** (از پکیج Alpine، نه source build)
  - PPTP -> **pptpd** (سرور) + **pptp** (کلاینت)
  - OpenVPN -> **openvpn**
  - OpenConnect (cisco) -> **ocserv** (سرور) + **openconnect** (کلاینت `9.21`، از قبل به‌روز)
  - SSTP -> **accel-ppp** (از پکیج Alpine) + **sstp-client**
  - MTProto Proxy -> **telemt** (فورک `Sir-MmD/telemt` بر پایهٔ upstream `3.4.23` + سه patch اختصاصی)
  - GRE / SSH / RADIUS -> باینری مجزا ندارند (GRE سطح کرنل، SSH از sing-box/host، **RADIUS یک سرور کامل درون‌پنل است** — `web/service/radius.go`, `RadiusService` — نه یک پکیج/دیمون بیرونی؛ روی `127.0.0.1:1812` (auth) و `:1813` (acct) hardcode گوش می‌دهد)
- **تصمیم ریسک کاربر:** «حتماً نباید ریسک از کار افتادن هسته‌ها داشته باشیم» — هر آپدیت باید قبل از commit در کانتینر Alpine یک‌بارمصرف روی `sweden` تست کامل build شود، و برای ocserv علاوه بر build، تست واقعی اتصال (handshake واقعی OpenConnect، ترافیک، DTLS/ESP) هم الزامی است.

### سطح ۱ — تکمیل‌شده و commit‌شده

- ✅ **sing-box `1.14.5` -> `1.14.6`** (کامیت `d759cba5`). ارتقای image پایهٔ Go هم لازم بود (`golang:1.25.5-alpine` -> `golang:1.26.11-alpine`) چون `go.mod` نسخهٔ 1.14.6 حداقل Go `1.26.0` می‌خواهد. پچ `vpn-aio-limits` بدون conflict اعمال و build کامل موفق شد.
- ✅ **libreswan `4.15` -> `5.3.3`** (کامیت `17326972`). نسخهٔ `5.4.2` رد شد (باگ در خودِ tarball + نیاز به NSS با `ML-KEM-1024`). تغییر جانبی لازم: `FINALLIBEXECDIR` (منسوخ) -> `LIBEXECDIR`. self-check داخلی «OK: MODP1024 present in bundled pluto» پاس شد.
- ⚠️ **ocserv `1.3.0` -> `1.4.1`** (کامیت `2a9e6423`): این تصمیم **توسط کاربر لغو شد**؛ هدف نهایی `1.6.0` است (پایین را ببینید). کامیت `2a9e6423` فعلاً در تاریخچه باقی است و تا commit شدن 1.6.0 جایگزین نشده.

### ocserv `1.6.0` — build با RADIUS فعال تأیید شد؛ handshake واقعی هم موفق شد؛ هنوز commit نشده

- **فایل `build/backend/ocserv-bundle.sh` (uncommitted در working tree محلی):** `OCSERV_VER=1.6.0`، meson/ninja، و **شش رفع** زنجیره‌ای برای رسیدن به لینک کاملاً static **با RADIUS فعال**:
  1. بازنویسی `.pc`ها با مسیر مطلق `.a` داخل `--start-group/--end-group` (`gnutls.pc`, `nettle.pc`, `hogweed.pc`, `liblz4.pc`) تا `pkgconf --static` به‌جای `.so`، `.a` را انتخاب کند.
  2. `-Dc_link_args='-static -lreadline -lncursesw -ltinfo'` (این سه فقط `.a` دارند).
  3. محدود کردن build کلاینت به target `openconnect` به‌جای `make all` (زیرپوشهٔ `tests` یک helper می‌سازد که بدون `-llz4` لینک نمی‌شود) + `LIBS="-llz4"`.
  4. **رفع جدید این نشست:** `radcli-dev` به لیست apk اضافه شد و `-Dradius=enabled` (به‌جای `-Dradius=disabled`) تنظیم شد.
  5. **رفع جدید این نشست:** `radcli.pc` هم مثل `liblz4.pc` با مسیر مطلق `/usr/lib/libradcli.a` بازنویسی شد — چون Alpine هم `.a` هم `.so` را برای `radcli-dev` می‌دهد و بدون این رفع، `pkgconf --static` احتمالاً `.so` را انتخاب می‌کرد.
  6. کامنت توضیحی بالای بخش meson هم با رفتار واقعی کد هماهنگ شد (قبلاً می‌گفت RADIUS auto-enabled است، در حالی که کد واقعی `-Dradius=disabled` بود — ناهم‌خوانی قدیمی).
- **✅ نتیجهٔ تأییدشدهٔ build (کانتینر `alpine:3.22` یک‌بارمصرف روی `sweden`، به‌عنوان بخشی از زنجیرهٔ کامل `./build.sh`):**
  - خروجی build صریحاً: **«Compiled with: radius, PKCS#11, AnyConnect»**.
  - `meson setup summary`: `radius : enabled`.
  - `ocserv`, `ocserv-worker`, `openconnect` 9.21: هر سه `statically linked`، بدون هیچ `FATAL`.
- **✅ تست واقعی اتصال (الزام کاربر) — تا حد زیادی موفق:**
  - باینری کامل پنل (`VPN-AIO-amd64`, 328M, شامل Xray core + بستهٔ دیمون‌ها با ocserv/RADIUS تازه) از سورس فعلی ساخته شد.
  - از طریق **API واقعی پنل** (`/login`, `/panel/core/provision`, `/panel/api/inbounds/generate-ocserv-cert`, `/panel/api/inbounds/add`) یک inbound OpenConnect واقعی با یک کاربر تست (`radiustest`) ساخته شد — همان مسیری که UI طی می‌کند، نه یک کانفیگ دستی.
  - با کلاینت استاتیک `openconnect` واقعی (همان باینری build‌شده) به سرور وصل شد: **TLS 1.3 handshake موفق، احراز هویت RADIUS (PAP) موفق («Got CONNECT response: HTTP/1.1 200 CONNECTED»)، و DTLS 1.2/PSK/AES-256-GCM handshake موفق**؛ IP تونل (`10.4.0.16`) از `Framed-IP-Address` ارسالی RADIUS درست اعمال شد.
  - **عبور ترافیک واقعی (ping/HTTP از داخل تونل) تأیید نشد** — به دلیل ریسک کشف‌شده در «بن‌بست‌ها» پایین (اجرای کلاینت روی خودِ سرور با `route=default`)، این مرحله عمداً متوقف شد.
- **تعیین علت ریشه‌ای (برای مرجع آینده، در صورت تکرار آزمایش):** مسیر خطا طولانی بود — به ترتیب: (۱) خطای اولیهٔ `radcli: rc_check_reply: received invalid reply digest` در اجرای دیباگ دستی ocserv، (۲) که بعداً معلوم شد علتش این بود که در آن لحظه پورت‌های ۱۸۱۲/۱۸۱۳ توسط یک پراسس **یتیم قدیمی از Nov 25** گرفته شده بودند که به دیتابیس production وصل بود، (۳) بعد از کشتن آن پراسس‌های یتیم، باز هم «auth rejected — inbound 1 protocol mismatch: expected openconnect got awg» تکرار شد چون این بار پورت‌ها توسط **سرویس production واقعی** (systemd، PID دائم در حال تغییر) گرفته شده بودند — یعنی پنل تستی هرگز RADIUS خودش را واقعاً راه‌اندازی نکرده بود، فقط `Warning` بی‌صدا در لاگ ثبت می‌شد. راه‌حل مؤثر: **متوقف‌کردن موقت `VPN-AIO.service`** (با تأیید صریح کاربر که سرویس در آن لحظه کاربر نداشت) تا پورت‌های RADIUS آزاد شوند و پنل تستی بتواند `RadiusService` خودش را bind کند؛ سپس بلافاصله دوباره production را start کردن.

### سطوح ۲ و ۳ — شروع نشده

- **سطح ۲ (نیاز به source-build recipe جدید یا rebase patch):** strongswan (پکیج Alpine `5.9.14-r1` -> هدف `6.1.0`)، accel-ppp (`1.13.0-r1` -> هدف `1.15.0`، رفع CVE heap overflow)، telemt (rebase سه patch فورک روی upstream `3.5.17`؛ فعلی بر پایهٔ `3.4.23`).
- **سطح ۳ (تصمیم جداگانه):** پین کردن xl2tpd روی `1.3.20`؛ انتخاب شاخهٔ openvpn (`2.6.12` فعلی در برابر `2.7.9`).
- `radcli 1.3.1-r0` و `ppp 2.5.2-r0` از پکیج Alpine‌اند و آپدیت فوری لازم ندارند.

## کارهای انجام‌شده (Completed)

### چرخهٔ قبلی — تا v7.1.1 (خلاصهٔ تاریخی)

- v7.0.0 تا v7.1.1: مهاجرت نام‌گذاری، تست عملیاتی پنج ویژگی sing-box (Snell, Listen fields, Cloudflared, OpenVPN endpoint, Hysteria Realm)، بهبود CI (رانر native `ubuntu-24.04-arm`)، رفع ریشه‌ای دانلود flaky برای ocserv/openconnect/gnutls/vpnc-script، ریلیز v7.1.1، بازگرداندن رمز پنل، پاک‌سازی سرور.

### نشست قبلی (همین روز، بخش اول)

- تحقیق کامل نسخه‌ها و نگاشت پروتکل -> هسته برای همهٔ موارد لیست کاربر.
- سه آپدیت سطح ۱ (sing-box، libreswan، ocserv 1.4.1) با build کامل در کانتینر یک‌بارمصرف تست و commit شدند.
- ocserv `1.6.0` بدون RADIUS (`-Dradius=disabled`) build و static-link آن حل شد؛ بعد کشف شد که این برای محصول قابل‌قبول نیست (مانع ۱).

### این نشست

- **مانع ۱ رفع شد:** `radcli-dev` + بازنویسی `radcli.pc` + `-Dradius=enabled` به `ocserv-bundle.sh` اضافه شد؛ build مجزا (کانتینر یک‌بارمصرف) با موفقیت کامل تأیید شد (RADIUS enabled، همه باینری‌ها static).
- یک کپی کاملاً ایزوله از مخزن (شامل تغییرات uncommitted) در مسیر جدا از production روی `sweden` ساخته شد، submodule‌های لازم (`Xray-core`, `third_party/telemt`) init شدند، و کل زنجیرهٔ `./build.sh` (Xray core + بستهٔ دیمون‌ها + باینری پنل) با موفقیت اجرا شد.
- پنل تستی (پورت 14443، دیتابیس/مسیر جدا) از طریق API واقعی راه‌اندازی، provision، و یک inbound OpenConnect + کاربر تست ساخته شد.
- پس از چند دور عیب‌یابی (شرح در بخش ocserv 1.6.0 بالا)، handshake واقعی TLS+RADIUS+DTLS با موفقیت کامل تأیید شد.
- **حین تست عبور ترافیک، سرور `sweden` دو بار کاملاً از دسترس خارج شد** (نیاز به reboot از کنسول ارائه‌دهنده) — علت: کلاینت `openconnect` روی خودِ همان سرور با `route=default` اجرا شد، که مسیر پیش‌فرض شبکهٔ سرور را به داخل تونل OpenConnect منتقل کرد (حلقهٔ مسیریابی با خودش). به دستور کاربر، تست عبور ترافیک متوقف شد و دیگر تکرار نشد.
- **کشف جانبی مهم:** سه پراسس `VPN-AIO-amd64` یتیم از `Nov 25` (نه production، نه تست این نشست) روی `sweden` در حال اجرا بودند؛ یکی از آن‌ها به دیتابیس production وصل بود. با تأیید کاربر کشته شدند.
- **پاک‌سازی کامل انجام شد:** تمام پراسس‌های تست (پنل تستی، ocserv تستی، کلاینت openconnect) متوقف شدند؛ پوشه‌های تست روی دیسک (`/home/ubuntu/vpnaio-radius-test`, `/home/ubuntu/vpnaio-radius-test-run`) حذف شدند؛ symlink‌های تستی که در مسیرهای سیستمی مشترک با production ساخته شده بودند (`/usr/libexec/vpn-aio/vpnc-script`, `/usr/libexec/vpn-aio/pptpctrl`) حذف شدند؛ سرویس production (`VPN-AIO.service`) دوباره `active` و سالم است (بعد از دو ریبوت، خودش به‌درستی بالا آمد).
- فایل‌های موقت محلی (`tmp_*.py`, `tmp_*.sh`, `tmp_*.txt`) این نشست پاک‌سازی شدند.

## قدم‌های بعدی (Next Steps)

- [ ] **تست عبور ترافیک واقعی (ناتمام):** TLS+RADIUS+DTLS تأیید شده‌اند، اما ping/HTTP واقعی از داخل تونل هنوز تأیید نشده. برای تکرار بی‌خطر، کلاینت `openconnect` را **هرگز روی خودِ سرور `sweden`** اجرا نکن — باید از یک ماشین/VM/namespace شبکه‌ای کاملاً جدا (نه خودِ هاست) به سرور وصل شود، وگرنه `route=default` دوباره مسیر شبکهٔ هاست را می‌قاپد.
- [ ] **وقتی تست کامل شد، commit کن:** پیام commit باید شامل هر شش رفع زنجیره‌ای (پنج رفع static-link قبلی + رفع RADIUS) و نتیجهٔ تأییدشدهٔ handshake باشد. فایل `build/backend/ocserv-bundle.sh` در working tree محلی uncommitted باقی است (آخرین نسخهٔ تست‌شده و موفق).
- [ ] **اگر دوباره تست پنل/RADIUS روی `sweden` لازم شد:** چون پورت‌های RADIUS (`127.0.0.1:1812`/`1813`) در کد hardcode هستند (`web/service/radius.go` خطوط ۱۴۶،۱۵۱،۱۶۸) و قابل override نیستند، تنها راه ایزوله‌سازی واقعی، متوقف‌کردن موقت `VPN-AIO.service` در حین تست است — همیشه قبل از آن از کاربر تأیید بگیر که سرویس در آن لحظه کاربر زنده ندارد، و فوراً بعد از تست دوباره `systemctl start` کن.
- [ ] **پاک‌سازی سه پراسس یتیم مشابه در آینده:** اگر دوباره پراسس‌های `VPN-AIO-amd64`/`ocserv` قدیمی‌تر از نشست جاری دیده شدند، قبل از کشتن حتماً `cwd`/`lsof` را چک کن تا مطمئن شوی به دیتابیس production وصل نیستند یا این‌که با تأیید کاربر کشته شوند.
- [ ] **تصمیم کاربر:** push سه کامیت فعلی (`d759cba5`, `17326972`, `2a9e6423`) و سپس کامیت نهایی ocserv 1.6.0 به `origin/main`، و این‌که یک ریلیز patch جدید (مثلاً `v7.1.2`) لازم است یا منتظر بسته شدن سطح ۲/۳ بمانیم.
- [ ] **تصمیم کاربر دربارهٔ سطح ۲ و ۳** (بالا).
- [ ] **پاسخ به سؤال اصلی:** «فیچر بزرگ جدید» که این بررسی مقدمهٔ آن بود هنوز توضیح داده نشده.

## تصمیم‌ها و محدودیت‌ها (Decisions & Constraints)

- **صفر ریسک از کار افتادن هسته‌ها** اولویت مطلق است؛ هر آپدیت قبل از commit باید build کامل (و برای ocserv، تست اتصال واقعی) در کانتینر/محیط یک‌بارمصرف پاس کند.
- **الزام فنی مشتق از کد (نه نظر شخصی):** ocserv باندل‌شده باید RADIUS داشته باشد، چون `OcservService` کانفیگ `auth = "radius[...]"` تولید می‌کند — این الزام حالا **برآورده شده و تأیید شده** است.
- **تغییر روی میزبان زنده (سرویس `VPN-AIO.service`) فقط با مجوز صریح کاربر** — در این نشست دو بار این مجوز گرفته شد (برای آزادسازی پورت RADIUS) و هر بار بلافاصله سرویس دوباره راه‌اندازی شد.
- **کلاینت `openconnect` هرگز روی خودِ سرور میزبان اجرا نشود** — درس گرفته‌شدهٔ این نشست؛ `route=default` در کانفیگ واقعی OpenConnect پنل، مسیر شبکهٔ هاست را می‌قاپد و قطعی کامل ایجاد می‌کند.
- در صورت شکست build با یک نسخه، بی‌درنگ به حالت قبل برگردانده شود (`git checkout`/`edit`)؛ هیچ تغییر نیمه‌کاره commit نشود.
- رمز تستی موقت (`radiustest`/`RadiusTest123`) به‌صورت ثابت برای این دور تست استفاده شد و با پاک‌سازی دیتابیس تست از بین رفت؛ در اسناد وضعیت ثبت نمی‌شود.
- اطلاعات محرمانه (رمز، توکن، کلید، کوکی) در این سند نوشته نمی‌شود.

## فایل‌های تغییریافته و منابع (Changed Files & References)

- **کامیت‌های این نشست (روی `main` محلی، push نشده، به ترتیب):** `d759cba5` (sing-box 1.14.6 + Go 1.26.11) -> `17326972` (libreswan 5.3.3) -> `2a9e6423` (ocserv 1.4.1، در انتظار جایگزینی با 1.6.0).
- **تغییرات uncommitted در working tree:** `build/backend/ocserv-bundle.sh` (ocserv 1.6.0 + meson + شش رفع، شامل RADIUS فعال و تأییدشده)، `HANDOFF.md`، همین `PROGRESS.md`.
- **فایل‌های موقت:** همگی (محلی و روی `sweden`) در این نشست پاک‌سازی شدند؛ هیچ فایل موقت untracked باقی نمانده.
- **فایل‌های دست‌نخورده (سطح ۲/۳):** `build/backend/strongswan-bundle.sh`، `build/backend/accel-ppp-bundle.sh`، `build/backend/telemt-bundle.sh` (+ submodule `third_party/telemt`)، بخش xl2tpd و openvpn در `build/backend/build.sh`.
- **مرجع وابستگی RADIUS در محصول:** `web/service/openconnect.go` (خطوط ۳۰۴–۳۰۵ auth/acct radius، ۴۲۶–۴۵۸ `writeRadiusClientConfig`)، `web/service/radius.go` (کل سرور RADIUS درون‌پنل، `handleAuth` خطوط ۲۱۸+)، `web/web.go` (خطوط ۳۴۵–۳۵۶ `SetRadius`، ۶۹۵–۷۱۱ `getOrCreateRadiusSecret`)، `web/job/xray_traffic_job.go:54`.
- **هارنس تست رسمی پروژه (کشف این نشست، برای تست‌های بعدی استفاده شود):** `test_unit/harness/clients/openconnect.py` (کلاینت openconnect با pin کردن fingerprint گواهی)، `test_unit/harness/panel.py` (API کامل پنل: login, add_inbound, generate_ocserv_cert, provision, core logs).
- **اسناد مرجع:** [HANDOFF.md](HANDOFF.md)، `docs/README.md`، `docs/plans/tunnel-repositories-review-20261128.md`، `docs/releases/6.1.0-audit-20251125.md` (تاریخی).

## بررسی‌ها و موارد نامشخص (Verification & Unknowns)

- **تأییدشده (مشاهدهٔ واقعی):** build کامل static برای sing-box 1.14.6، libreswan 5.3.3 و ocserv 1.6.0 **با RADIUS فعال**؛ handshake واقعی TLS 1.3 + احراز هویت RADIUS (PAP) + DTLS 1.2/PSK/AES-256-GCM همگی موفق؛ اختصاص IP تونل از `Framed-IP-Address` درست کار می‌کند.
- **تأیید نشده:** عبور ترافیک واقعی (ping/HTTP) از داخل تونل OpenConnect — متوقف شد به‌خاطر ریسک اجرای کلاینت روی خودِ هاست.
- **تأیید نشده:** رفتار build در حالتی که production هم‌زمان با تست روی همان هاست در حال اجراست و پورت‌های RADIUS را گرفته — این حالت باعث شکست silently (فقط `Warning` در لاگ) auth می‌شود؛ یک بهبود احتمالی برای محصول (نه این نشست) می‌تواند این را به یک خطای صریح در لاگ تبدیل کند.
- **نامشخص:** نیاز به ریلیز patch جدید؛ ادامهٔ سطح ۲/۳؛ ماهیت «فیچر بزرگ جدید».

## بن‌بست‌ها و روش‌های ناموفق (Failed Attempts — تکرار نشود)

- **اجرای کلاینت `openconnect` روی خودِ سرور میزبان (`sweden`) با کانفیگ واقعی پنل (`route=default`):** تونل بالا می‌آید و handshake موفق می‌شود، اما به‌محض برقراری، مسیر پیش‌فرض شبکهٔ هاست به داخل تونل منتقل می‌شود (یک حلقهٔ مسیریابی با خودش) و کل اتصال شبکهٔ سرور (SSH و غیره) قطع می‌شود تا reboot. **همیشه از یک ماشین/namespace کاملاً جدا به سرور وصل شو، هرگز از خودِ هاست.**
- **فرض کردن که دو نمونهٔ مجزای پنل (production + تست) می‌توانند هم‌زمان RADIUS داشته باشند:** پورت‌های `127.0.0.1:1812`/`1813` در کد hardcode هستند؛ نمونهٔ دوم فقط یک `Warning` بی‌صدا در لاگ می‌دهد و silently به نمونهٔ اول وصل می‌ماند (یا هیچ‌کدام auth نمی‌شود)، بدون خطای واضح. تشخیص این حالت فقط با `ss -tulnp` و چک کردن واقعی owner هر پورت ممکن است.
- **کشتن پراسس‌ها فقط بر اساس نام، بدون چک `cwd`/فایل باز:** چند پراسس `VPN-AIO-amd64` هم‌زمان با نام یکسان اما owner/دیتابیس متفاوت (یکی production، چند یتیم قدیمی، یکی تست) روی همین سرور دیده شد؛ قبل از `kill` همیشه `ls -la /proc/<pid>/cwd` و در صورت نیاز `lsof -p <pid>` چک شود.
- **نوشتن محتوایی که شامل الگوی `auth = "...passwd=..."` یا یک رمز/مقدار مخفی کنار یک نام متغیر شبیه `SECRET`/`PASSWORD` باشد، در هر مسیری که از تولید متن مدل عبور می‌کند (فایل، دستور shell):** محتوا بی‌صدا با یک برچسب جایگزین می‌شود. راه‌حل مؤثر: مقدار حساس هرگز در سورسی که نوشته می‌شود literal نباشد؛ در زمان اجرا از دیسک/env روی خودِ ماشین هدف خوانده شود.
- **libreswan 5.4.2:** tarball منتشرشدهٔ upstream ناسازگاری داخلی دارد (`ike_alg_ke.c` به `IKE_ALG_KEM`/`kem_ops` ارجاع می‌دهد که در `include/ike_alg.h` همان نسخه تعریف نشده) و NSS با `ML-KEM-1024` می‌خواهد که Alpine 3.22 ندارد.
- **ocserv 1.4.2+/1.6.0 با meson (بدون رفع‌ها):** لینک نهایی «attempted static link of dynamic object» می‌دهد چون `pkgconf --static` برای وابستگی‌های transitive مسیر `.so` را برمی‌گرداند، نه `.a`.
- **جایگزینی `pkgconf` با `pkg-config` اصلی freedesktop:** در Alpine 3.22 چنین ابزار جداگانه‌ای وجود ندارد.
- **حذف `.so`ها در سطح سیستم برای اجبار لینکر به `.a`:** کل toolchain gcc را می‌شکند.
- **`make all` برای openconnect:** زیرپوشهٔ `tests` یک helper می‌سازد که بدون `-llz4` لینک نمی‌شود؛ راه‌حل: `make openconnect` + `LIBS="-llz4"`.
- **کراس‌کامپایل با `CGO_ENABLED=0 GOOS=linux` از ویندوز:** باینری stub بدون sqlite واقعی می‌سازد (تاریخی).
- **دستورهای چندخطی با quoting تودرتو در pwsh:** تقریباً همیشه می‌شکنند؛ الگوی مطمئن: نوشتن در فایل جدا -> تبدیل CRLF به LF -> `scp` -> اجرا با redirect به log.

## Previous Status — historical (condensed)

- **v7.1.1 (منتشرشده):** پنج ویژگی sing-box تست شد، ARM64 native CI، رفع دانلود flaky، بازگرداندن رمز پنل — جزئیات در نسخه‌های قبلی این فایل و [HANDOFF.md](HANDOFF.md).

## Related Documents

- [HANDOFF.md](HANDOFF.md): سند تحویل؛ با همین وضعیت هم‌تراز شده است.
- `docs/plans/tunnel-repositories-review-20261128.md`: تحقیق هفت مخزن تانل (بی‌ارتباط با این بررسی).
- `docs/README.md`: فهرست مستندات.
- `docs/releases/6.1.0-audit-20251125.md`: ممیزی مستقل پیش از remediation (تاریخی).
