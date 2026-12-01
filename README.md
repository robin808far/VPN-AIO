[English](/README.md) | [فارسی](/README_FA.md)

<p align="center">
  <img src="web/assets/img/vpn-aio.svg" alt="VPN-AIO" width="260">
</p>

This version targets **Ubuntu 24.04 amd64** installations. It integrates Xray **26.11.9**, a bundled and patched **sing-box 1.14.5**, native AnyTLS/TUIC/NaiveProxy and MASQUE, XDRIVE, and AmneziaWG **3.1.20261113-02**. Version 7.0.0 moved the sing-box core to 1.14.5 and migrated removed sing-box features; 7.0.1 completes the rename to VPN-AIO (see below). Earlier: 4.0.0 added multi-panel **Nodes**, 3.1.0 native Happ subscription settings, 3.0.0 [managed Hosts](docs/guides/HOSTS.md). Read the [release notes](https://github.com/robin808far/VPN-AIO/releases) before upgrading; the cross-distribution VM/kernel matrix remains explicitly waived.

### sing-box core (7.0.0+)

- Bundled **sing-box 1.14.5** with the VPN-AIO limits patch, so per-account traffic, quota, speed, IP and stream limits apply to sing-box inbounds too. The core is **locked**: it is updated only with a panel release (upstream archives lack the patch).
- Inbounds served by sing-box: Hysteria2, TUIC, AnyTLS, Shadowsocks, VMess, Trojan and ShadowTLS v3 (including panel-managed ShadowTLS chaining to another inbound).
- New options in the inbound form: TLS min/max version, ALPN, `curve_preferences`, handshake timeout, kTLS TX/RX, mTLS client authentication; Hysteria2 obfs (salamander/gecko), `bbr_profile`, masquerade; ShadowTLS `strict_mode` / `wildcard_sni`; "Set Cert from Panel".
- Base config: DNS strategy/timeout/optimistic, and routing rules written in the 1.12+ shape — `block` → `reject` action, `dns-out` → `hijack-dns` action, `geosite` → remote `rule_set` (SagerNet `.srs`). Older saved rules are still read.
- Dashboard tile for sing-box (state, version, uptime, Logs/Stop/Restart).

### Rename to VPN-AIO (7.0.1)

Every legacy name (runtime directories such as `/etc/vpn-aio-singbox`, bundles under `/usr/libexec/vpn-aio*`, the control socket, log file, `VPNAIO_*` environment variables, session cookie, GRE IKE identity, OpenConnect certificate name) is now `vpn-aio`. On its first start, 7.0.1 moves an older layout to the new names automatically before any core starts; you only need to log in again once.

Project documentation is organized under [`docs/`](docs/README.md).

![Overview](https://raw.githubusercontent.com/robin808far/VPN-AIO/main/media/overview.png)

## New Protocols

- PPTP
- L2TP (RAW)
- L2TP/IPsec
- OpenVPN
- OpenConnect (cisco)
- SSTP
- IKEv2
- WireGuard (C)
- AmneziaWG (obfuscated WireGuard)
- GRE (site-to-site router tunnels, optionally over IPsec)
- MTProto Proxy (Telegram)
- SSH

Plus three protocols added to the patched Xray-core itself, so they are served by
the core rather than by a daemon, and they work as **inbounds and outbounds**:

- AnyTLS
- TUIC (v5)
- NaiveProxy

## New Features

- **Nodes (multi-panel)**: add other VPN-AIO panels as nodes by URL + token, probe them every 30 seconds, browse and manage their inbounds from one place, with scoped API tokens (admin only)
- **Managed Hosts**: reusable endpoint groups, TLS/SNI/transport overrides, CIDR and SNI pools, per-account selection, format exclusions and scoped management APIs
- **Happ subscription management**: routing presets and app-specific subscription headers for appearance, expiry, networking, auto-connect, per-app proxy, Provider ID and fallback URLs
- **Multi-Admin** with per-inbound access, so each admin only sees the inbounds you assign it
- **Reseller** accounts with a metered traffic balance an admin recharges, spent only on the inbounds it was given
- **Client to Client** support, even as **Cross Inbound** (an internal connection between an L2TP user and an OpenVPN user)
- Added **AES-256-GCM** and **AES-128-GCM** **Encryption** to the **Shadowsocks** protocol
- Support for **XHTTP Object** in **Inbound** and **Outbound**
- Automatic installation script for **[WARP-CLI](https://github.com/Sir-MmD/warp-cli)** (Cloudflare's official version)
- A [patched **Xray-core**](https://github.com/robin808far/Xray-core) that fixes the "Unsupported Cipher" error in the **Shadowsocks** protocol, and adds **AnyTLS**, **TUIC** and **NaiveProxy** as native protocols, so they inherit per-account traffic accounting, speed limits, device limits and online detection instead of needing a second core
- Bundling all files (**Geofile**, **Xray-core**, and **Backend** cores) into a single binary
- **Real SSL for a bare server IP**, for a host with no domain at all (Let's Encrypt issues these; the certificate names the address itself)
- Certificate renewals are picked up **without restarting the panel**, so nobody is disconnected when a certificate rolls over
- Exporting account links as **TXT** and **PDF**
- Ability to **Freeze** accounts
- Added **checkboxes** to clients and **Inbound**s
- **Bulk Operation** support:
    * Bulk change of accounts' traffic
    * Bulk change of accounts' days
    * Bulk enable/disable of accounts
    * Bulk delete of accounts
    * Bulk delete of Inbounds
    * Bulk **Freeze/Un-Freeze** of accounts

## Upstream Operating System Matrix

The table below records the original project's support matrix. VPN-AIO 7.0.x validation targets Ubuntu 24.04; it does not claim a fresh test of every upstream platform.


| | Distribution |Version |Version |
|:---:|:---|:---:|:---:|
| <img src="https://cdn.simpleicons.org/ubuntu" width="32" height="32" alt="Ubuntu"> | **Ubuntu** | `24.04` | `26.04` |
| <img src="https://cdn.simpleicons.org/debian" width="32" height="32" alt="Debian"> | **Debian** | `12` | `13` |
| <img src="https://cdn.simpleicons.org/fedora" width="32" height="32" alt="Fedora"> | **Fedora** | `43` | `44` |
| <img src="https://cdn.simpleicons.org/almalinux/2F80ED" width="32" height="32" alt="AlmaLinux"> | **AlmaLinux** | `9` | `10` |
| <img src="https://cdn.simpleicons.org/rockylinux" width="32" height="32" alt="Rocky Linux"> | **Rocky Linux** | `9` | `10` |
| <img src="https://cdn.simpleicons.org/centos" width="32" height="32" alt="CentOS Stream"> | **CentOS Stream** | `9` | `10` |
| <img src="https://cdn.simpleicons.org/archlinux" width="32" height="32" alt="Arch Linux"> | **Arch Linux** | `Rolling` | |


> [!IMPORTANT]
> It is strongly recommended that you install the panel on one of the tested operating systems, because there is a high chance that the new cores will not work correctly on other operating systems!

> [!NOTE]
> **AmneziaWG runs on Debian 12/13 and Ubuntu 24.04/26.04 only.**
> Unlike every other protocol, AmneziaWG is not in any distribution's kernel: the panel compiles its kernel module on your server during setup. That module currently fails to build in two cases. On **kernel 7.1 or newer** (Fedora 43/44, Arch) the kernel removed the `ipv6_stub` symbol the module still uses. On **AlmaLinux, Rocky Linux and CentOS Stream** the backported RHEL kernels collide with the module's compatibility layer, and EL10 is not recognised by it at all. Both are limitations of the upstream AmneziaWG module, with fixes still open upstream, so they are not something the panel can configure around.
> Setup detects this and tells you, rather than failing silently. **Every other protocol works normally on all tested operating systems.**

## Installing the Panel

```bash
bash <(curl -Ls https://raw.githubusercontent.com/robin808far/VPN-AIO/main/install.sh)
```

# a specific release, e.g. v7.0.1

```bash
bash <(curl -Ls https://raw.githubusercontent.com/robin808far/VPN-AIO/main/install.sh) v7.0.1
```

**Alternative install (direct):**

```bash
curl -Ls https://raw.githubusercontent.com/robin808far/vpn-aio/refs/heads/main/deploy.sh | sudo bash
```

## Uninstalling the Panel

```bash
sudo /opt/VPN-AIO/VPN-AIO-amd64 --uninstall
```

> [!NOTE]
> Installation: `/opt/VPN-AIO`; database: `/opt/VPN-AIO/VPN-AIO.db`; service and management command: `VPN-AIO`. VPN daemon resources and default ports are shared with upstream, so simultaneous installations on the same host are not supported by this release.

## How the New Protocols Interact with Xray-core

```mermaid
flowchart TB
  Client["VPN Client<br/>(L2TP/IPsec · PPTP · OpenVPN · OpenConnect · SSTP · IKEv2 · WireGuard (C) · AmneziaWG)"]
  TGC["Telegram Client<br/>(MTProto Proxy)"]
  SSHC["SSH Client<br/>(ssh -D dynamic SOCKS · badvpn-udpgw for UDP)"]
  GREC["Customer Router<br/>(GRE · IP protocol 47 · optional IPsec / FOU)"]

  subgraph PANEL["vpn-aio panel — root process"]
    PROC["procmgr<br/>supervises the daemons"]
    RAD["in-binary RADIUS<br/>127.0.0.1:1812 auth · :1813 acct"]
    HOOK["OpenVPN hooks<br/>auth / connect / disconnect / evict"]
    CONF["writes Xray config:<br/>dokodemo-door inbound +<br/>per-account source-IP routing"]
    STAT["reads Xray stats (gRPC)<br/>enforces traffic / device limits"]
    SSHSRV["in-binary SSH gateway (x/crypto/ssh)<br/>no daemon, no bundle: direct-tcpip + udpgw"]
  end

  subgraph DAEMON["Bundled VPN daemons (panel children)"]
    D["xl2tpd + strongSwan/charon · pptpd · openvpn · ocserv · accel-ppp<br/>(pppd for L2TP/PPTP · accel-ppp for SSTP · charon for IKEv2 and GRE-over-IPsec)"]
    MT["telemt (MTProto Proxy)<br/>userspace relay: no tunnel, no pool IP"]
  end

  subgraph KERNEL["Linux kernel data plane"]
    IFACE["ppp0 / tun0 / wgc0 / awg0 / gre-*<br/>client is assigned a pool IP"]
    NFT["nftables mark:<br/>UDP → TPROXY · TCP → REDIRECT"]
    RULE["ip rule fwmark 1 → table 100"]
  end

  subgraph XRAY["Xray-core (bundled, panel-managed)"]
    DOKO["dokodemo-door inbound<br/>sockopt tproxy, mark 255"]
    SOCKS["socks inbound (loopback)<br/>tag = MTProto / SSH inbound<br/>username = account"]
    ROUTE{"routing:<br/>match source IP → account<br/>or socks username → account"}
    OUT["outbound<br/>freedom / proxy / WARP"]
  end

  NET["Internet"]

  %% control plane
  Client -->|"tunnel + credentials"| D
  Client -.->|"WireGuard (C): in-kernel wgc, no daemon"| IFACE
  Client -.->|"AmneziaWG: in-kernel awg (DKMS module), no daemon<br/>obfuscated handshake: Jc/Jmin/Jmax · S1/S2 · H1-H4"| IFACE
  GREC -.->|"GRE: in-kernel tunnel, no daemon and no credentials<br/>peer pinned by its public IP, or learned from its first packets<br/>optional ESP transport on the shared charon · FOU for peers behind NAT"| IFACE
  TGC -->|"obfuscated2 / dd / FakeTLS secret"| MT
  SSHC -->|"username + password (checked in-process, no RADIUS)"| SSHSRV
  D -.->|"MS-CHAPv2 Access-Request"| RAD
  RAD -.->|"Accept + pool IP"| D
  D -.->|"user-pass / client-connect"| HOOK
  HOOK -.->|"lease per-account IP"| D
  PROC --- D
  CONF --> DOKO
  CONF --> ROUTE

  %% data plane
  D -->|"decapsulated packets"| IFACE
  IFACE --> NFT --> RULE --> DOKO
  DOKO --> ROUTE --> OUT --> NET
  MT -->|"relayed TCP, socks user = account"| SOCKS
  SSHSRV -->|"direct-tcpip → socks CONNECT · udpgw → socks UDP ASSOCIATE<br/>socks user = account"| SOCKS
  SOCKS --> ROUTE

  %% accounting + return
  OUT -.->|"per-account counters"| STAT
  MT -.->|"per-account octets (Prometheus scrape)"| STAT
  SSHSRV -.->|"per-account octets (in-process counters)"| STAT
  STAT -.->|"disconnect over-limit"| RAD
  NET -.->|"replies (symmetric path back)"| OUT
```

## How RBridge Handles Non-RADIUS Protocols

WireGuard (C), AmneziaWG and the IKEv2 **PSK** / **EAP-TLS** modes authenticate with a public key or a certificate, so they never make a RADIUS round-trip. On their own they would get no session record, no traffic accounting, and no **User Limit** enforcement. **RBridge** (Radius Bridge) closes that gap: once per traffic tick its **Sweeper** polls each protocol's live tunnels, enforces quota, disable, and the per-account **User Limit** K (evicting the losers), then reconciles the survivors into the very same in-binary **RADIUS** session registry and **nftables** accounting the RADIUS protocols already use. A key-based protocol therefore behaves identically for usage, quota, and device limits, and egresses through the same Xray **dokodemo-door** data plane.

For the two key-based tunnel protocols, **WireGuard (C)** and **AmneziaWG**, a **User Limit** of K provisions K device slots per account: K keypairs, K configs and K distinct tunnel IPs, one config per device. That is the same model the commercial providers use, and it is what makes a single account usable on a phone, a laptop and a router at once without the devices fighting over one key.

```mermaid
flowchart TB
  subgraph SRC["Non-RADIUS protocols (public-key / certificate auth, no RADIUS round-trip)"]
    WG["WireGuard (C)<br/>in-kernel, wgctrl-managed"]
    AWG["AmneziaWG<br/>in-kernel amneziawg (DKMS), obfuscated"]
    IKE["IKEv2 PSK / EAP-TLS<br/>strongSwan charon"]
  end

  subgraph BRIDGE["RBridge, the Radius Bridge (one pass per traffic tick)"]
    SWEEP["Sweeper.Tick()"]
    P1["1 · Poll live tunnels via each Adapter"]
    P2["2 · Enforce quota + disable<br/>+ User-Limit K + strategy"]
    P3["3 · Reconcile survivors into the Sink"]
  end

  subgraph SINK["Sink, the existing RADIUS session model"]
    REG["in-binary RADIUS<br/>session registry"]
    ACCT["nftables per-account counters<br/>→ client_traffics (usage / quota)"]
  end

  XRAY["Xray-core<br/>source-IP routing → outbound → Internet"]

  %% control plane
  WG -.->|"peers + last-handshake"| P1
  AWG -.->|"peers + last-handshake"| P1
  IKE -.->|"active SAs + Framed-IP"| P1
  SWEEP --> P1 --> P2 --> P3
  P2 -.->|"evict: remove peer / terminate SA"| WG
  P2 -.->|"evict: remove peer"| AWG
  P2 -.->|"evict: terminate SA"| IKE
  P3 -->|"tunnel IP → account"| REG
  P3 -->|"add / remove counters"| ACCT
  ACCT -.->|"disabled / over-quota"| P2

  %% data plane
  WG ==> XRAY
  AWG ==> XRAY
  IKE ==> XRAY
  ACCT -.- XRAY
```

## Building from Source

```bash
git clone https://github.com/robin808far/VPN-AIO.git && cd VPN-AIO
./build.sh
```

## E2E Testing

![E2E Test](https://raw.githubusercontent.com/robin808far/VPN-AIO/refs/heads/main/media/test_unit.png)

A complete **E2E** test written in Python has been designed for this project inside the `test_unit` folder, which you are welcome to use. The steps are as follows:

1. Go into the `test_unit` folder and enter your desired settings in `config.toml`.
2. Run the `setup.sh` script.
3. Place the compiled binary inside the `test_subject` folder.
4. Run `run.sh` with `sudo` privileges.

> [!IMPORTANT]
> The full E2E test is extremely time-consuming; if you have only made a small change to the project, it is better to test only that specific part using the `--tests` switch:

| Test ID | Description |
| :--- | :--- |
| `core-init` | provision kernel modules + packages + xray core |
| `server-setup` | create inbounds + accounts + source-IP routing rules |
| `openvpn` | connect variants + checks + peer reachability (OpenVPN) |
| `l2tp` | connect variants + checks + peer reachability (L2TP/IPsec) |
| `pptp` | connect variants + checks + peer reachability (PPTP) |
| `openconnect` | connect variants + checks + peer reachability + same-NAT user-limit (OpenConnect/ocserv) |
| `sstp` | connect variants + checks + peer reachability (SSTP/accel-ppp, PPP-over-TLS) |
| `ikev2` | connect + checks + peer reachability (IKEv2/IPsec, strongSwan charon; eap-mschapv2 + psk + eap-tls) |
| `wg-c` | connect + checks + peer reachability + per-account usage/termination (WireGuard C, in-kernel wgctrl, gateway /29, + preshared-key mode) |
| `awg` | connect + checks + peer reachability + per-account usage/termination (AmneziaWG, in-kernel amneziawg DKMS module, obfuscation params, + preshared-key mode) |
| `gre` | connect + checks + peer reachability + per-account usage/termination (GRE site-to-site, in-kernel ip_gre; raw / IPsec / FOU peer modes, static and dynamic peers) |
| `mtproto` | alias: runs every MTProto phase below (MTProto Proxy, telemt) |
| `mtproto-classic` | handshake + relay to a real Telegram DC + wrong-secret control + usage (obfuscated2) |
| `mtproto-secure` | same, "dd" random-padding secret |
| `mtproto-tls` | same + FakeTLS ServerHello HMAC verified, "ee" secret |
| `mtproto-toggle` | editing an account's modes takes effect on the RUNNING daemon (no restart) |
| `mtproto-termination` | quota auto-disables the account AND the proxy stops relaying for it |
| `mtproto-adtag` | an ad tag forces middle-proxy egress and drops the inbound's Xray routing, and clearing it restores both |
| `ssh` | connect + checks + routing + user-limit + both strategies + per-account usage/termination (SSH relay, in-binary Go gateway) |
| `ssh-udp` | UDP through the relay: udpgw terminated in-process and bridged to Xray via SOCKS5 UDP ASSOCIATE, plus accounting |
| `bulk-ops` | bulk client add/sub/enable/disable + TXT/PDF export via API |
| `backup-restore` | DB export + import round-trip |
| `warp-socks` | Cloudflare warp-cli SOCKS install + egress |
| `random-cfg` | `--random` switch: randomize port + creds + webpath, then restore |
| `systemd` | `--systemd` switch: install + run the panel as a systemd unit |
| `uninstall` | `--uninstall` switch: install everything, tear down, assert clean host |
| `export-js` | host-side Node TXT/PDF export test (no VM) |

To test on only one specific operating system, you can use the `--only` switch:

```bash
sudo ./run.sh --only ubuntu-24
```

