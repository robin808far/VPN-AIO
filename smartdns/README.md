# SmartDNS Core — P0-A foundation

## Exact-source P0-A CI — authorized continuation 2026-12-13

This continuation supersedes the historical publication/tool-availability
restrictions below. The owner authorized a narrow commit and push of SmartDNS
P0-A to `ci/smartdns-p0a-final`, and the independent workflow
`.github/workflows/smartdns-ci.yml`. The verification result is bound to the
actual published commit and its retained CI artifacts; workflow existence or
an intermediate local result is never an acceptance PASS.

## P0-A scoped acceptance

**Result: PASS_SCOPED.** The exact-source `native` and `scanners` jobs passed and
both report artifacts were verified against their event SHA and source
manifest. The current branch's exact-source workflow is the acceptance record.
Native acceptance
requires CGO=1, GOWORK=off, real SQLite, the full module suite, vet and both CLI
builds in the private namespace. All three contract-required scanners must cover
the complete SmartDNS boundary; reviewed findings stay explicit and unresolved
findings fail the gate.

This scope does not accept P0-B/panel integration, P1 DNS or resolver behavior,
the complete product, or production installation. The pre-Wait PID race remains
supplemental **NOT RUN**. Windows Native remains **OUT OF SCOPE** and ARM64
Native remains **NOT TESTED / DEFERRED**.

The starting manifest `SHA256SUMS.finalization-20261213` retains SHA256
`8aaa96a54d61ac8446db41db906e61ae5a513004019bfa46905ba11164fe1eea`.
Its604-file byte backup remains intact. Every historical manifest and original
evidence file is preserved. The final source manifest is
`SHA256SUMS.p0a-final-20261213`; it covers the complete SmartDNS module, design
documents and dedicated workflow, excluding only itself to avoid self-reference.
CI's `source.sha256` includes that final manifest too, and is checked before and
after execution.

Native acceptance runs the complete module with actual Linux/amd64, CGO1,
`GOWORK=off`, a native C compiler and real SQLite, inside private mount/network/
PID namespaces. Source and dependency cache are read-only; only loopback is
enabled. One ownership subtest runs as root, then the suite/vet/build run as the
runner's normal user. Package-level no-test events are inventoried separately.
The root-only ownership case and every required migration/journal/recovery/
process/artifact/CLI case need positive results. Explicit non-CGO guards and
supplemental PID/systemd opt-ins remain recorded skips, never executed passes.

Scanners cover the complete independent boundary, including tests, build helpers,
design documents and historical evidence. Semgrep uses checksum-pinned local Go,
Python and GitHub Actions rules plus local generic rules, with an empty ignore
policy, inline suppressions disabled and a complete required/scanned path check.
Gitleaks scans every file; individual historical digest findings are reviewed in
`build/ci/leak-dispositions.json`. Exceptions require exact rule, path, line,
endLine, full-file SHA256 and matched-value SHA256. No generic hexadecimal,
directory or rule allowlist is applied. Original candidate secret values exist
only in process memory and are replaced before any report is written.
The two original Semgrep production findings and any additional reviewed hits
are documented by exact location/file hash in `build/ci/dispositions.json`.
Govulncheck inspects `./...` of the real nested module using a traceable official
Go vulnerability database snapshot for the actual module graph and standard
library. Missing tools, advisory data, paths or reports fail the gate.

Tools install only in temporary paths. Versions, binary/rule/download hashes,
commands, UTC times, exit codes, per-test outcomes, binary build information and
report SHA256 sums are retained outside the source tree in CI artifacts. The
source is frozen before final verification; CI checks its exact event SHA. No
artifact contains fixture private keys, runtime databases or unredacted scanner
matches. Workflow validation and independent static review complement the
executed gates; neither substitutes for them.

This is management-only P0-A. P0-B/panel integration, P1 DNS/resolver acceptance,
general production installation, merge, tag, Release and deployment are excluded.
Windows Native is OUT OF SCOPE; Linux/arm64 Native remains
**NOT TESTED / DEFERRED**. Post-reap/pre-Wait PID qualification remains supplemental
**NOT RUN**; historical post-Wait/systemd results are not newly executed by CI.
The parent alone maintains local root `PROGRESS.md`, which is excluded from the
SmartDNS commit. Existing VPN-AIO workflows and all panel/Tunnel source remain
unchanged. An existing repository-wide CodeQL push trigger may independently run
on the new branch; its results are separate from this SmartDNS workflow.

## P0-A finalization — 2026-12-13

Historical checkpoint; current authorization and exact-source CI contract above
take precedence over the old absent-tools/no-publication statements.

**Overall: PARTIAL. PASS_SCOPED is not proposed.** The only blocking criteria
are independent CI execution and the scanner evidence required by its approved
contract. This disposition takes precedence over historical blocker/next-input
lists below; historical execution results remain unchanged.

The existing worktree/branch and HEAD
`25de975e063b863f33630cfc13dec20d307d0106` are retained, with no staged changes.
Intake verified all580 SmartDNS/design files through the historical manifests
and their explicit delta precedence. All41 production Go files match the final
native host input; later PID/systemd executable inputs also match. Actual logs,
per-test outcomes, five source archives and32 historical command records were
reconciled. The old full-suite snapshot and later focused checks form an evidence
chain; no full-suite run on today's snapshot is invented and overlapping counts
are not added. See [exact evidence and hashes](tests/evidence/p0a-finalization-20261213/acceptance.json).

| Gate | Status | Disposition and evidence boundary |
| --- | --- | --- |
| Standalone module/build, GOWORK=off, API/config/schema and PKI | PASS | Required A1/A2/A4; retained module-only native inputs/logs and independent contracts |
| Native Linux/amd64 SQLite, migration/commit failure, Journal and Recovery | PASS | Required A2; retained CGO1 runs, unknown/no-replay fence and closed-snapshot restore; two non-CGO guards remain explicit SKIPs |
| Owned Executor/ProcessManager and Artifact lifecycle | PASS | Required A3/A4; private install/update/rollback/uninstall fixture, exact receipt/digest/version and retained data; no host installer/purge claim |
| Host CLI, cancellation/shutdown/cleanup and affected Race | PASS | Required owned-child behavior; native15 top-level/24 subtests and Race29/106, zero FAIL/SKIP; child-instrumentation limits retained |
| Temporary systemd, two owner receipts and independent cleanup | PASS | Supplemental: one successful outer run02, two owner invocations, success/exited/0 at log lines9/13; no production unit/boot claim |
| PID reuse after Wait | PASS | Supplemental retained1 top-level/3 subtests; fixture-owned replacement, no rerun |
| PID race after kernel reap, before Wait completion | NOT RUN | Supplemental qualification, not a separately specified A3/P0-LIFE exit test; no existing deterministic boundary fixture and no safety PASS |
| Independent Linux/amd64 CI | BLOCKED | Required A4/ADR§11; execution NOT RUN. Dedicated workflow absent locally/GitHub; exact branch returns404 and source is uncommitted |
| Independent static code/security review | PASS | Required P0-REVIEW, bounded retained source assessments; CLEAR_STATIC and reviewed Important findings resolved; no scanner/advisory approval inferred |
| Security gate as a whole | PARTIAL | Static evidence exists; required scanner evidence is absent |
| govulncheck, Semgrep, Gitleaks | BLOCKED | NOT RUN / NOT AVAILABLE in checked locations; approved local rules/advisories not supplied; contract keeps missing tools/data/config BLOCKED |
| Linux/arm64 Native | DEFERRED | NOT TESTED; excluded from current delivery, no runner/hardware/emulation/cross-build work |
| Windows Native Core/SQLite/Host Lifecycle | NOT RUN | OUT OF SCOPE; no new Windows test/build or acceptance blocker |
| DNS UDP/TCP, DoT/DoH and actual client resolvers | DEFERRED | P1, NOT RUN / NOT IMPLEMENTED; clients use DNS settings, no Core install |
| P0-B/panel, general boot/install, Release/Production | DEFERRED | Outside finalization; no execution or changes |

Required criteria are A1–A4 and P0-INDEP/DATA/LIFE/VERSION/REVIEW restricted to
A's responsibilities. UI/capability contracts are design deliverables; live
BFF/auth/CSRF/policy/browser/coexistence are P0-B. Real DNS and resolver journeys
belong to P1; later quota/ledger/recovery and remote installation belong to P2
or their separately approved stages.

The mandatory lifecycle invariant is to act only on owned children/targets.
`processStartOwned` retains the real `exec.Cmd/os.Process`; its waiter performs
`cmd.Wait()` then publishes `done`, and Stop/kill/Shutdown use the retained handle
without adopting a numerical PID. The reuse test receives `done` before creating
the replacement, so it proves only post-Wait behavior. A zombie retains its PID
until reap; no reliable existing gate selects post-reap/pre-Wait. No random
stress, forged handle, external reap, tracer/toolchain change or speculative
RED/GREEN is introduced. NOT RUN is a coverage limit, not a resolved race or
confirmed vulnerability; this particular fixture is not an explicit exit test.

Fresh CI inspection used authenticated `gh api --method GET` only. Repository
admin/push and enabled Actions were confirmed. No CODEOWNERS was found in the
three standard local/remote-main locations; absence alone is not a permission
denial or proof that the user cannot assign a new workflow. The inspected records
do not establish the named CI path/trigger and Linux/amd64 namespace/compiler/cache
handoff. No dedicated workflow, exact remote source snapshot or run exists;
obtaining a GitHub run for these untracked bytes requires publication beyond the
current no-commit/no-push boundary. Thus no workflow, setting or runner is changed
or dispatched. Local fixture success is not CI success.

Scanner absence is a blocking evidence gap under `build/ci-contract.md`, not an
exploitable finding. P0-REVIEW requires independent review but does not itself
name scanners; A4/exit-A require CI/security and the CI consumer contract
explicitly requires scanner results and keeps missing executables/data/config
BLOCKED. No approved exception was found, so the criterion is not silently
reduced to static review alone. Foundation/artifact, host IPC and temporary
systemd static records retain their source/access limits. No new audit of
unchanged code, installation, rules download or native-host connection ran.

Only blocking next inputs: an independently authorized CI owner/path, native
sandbox/cache and traceable run against the exact source; existing approved
scanners/local rules/advisories with recorded results, or an explicit acceptance
decision changing that scanner requirement. This report authorizes none of those
future actions. Windows/ARM execution and pre-Wait coverage are not blockers.

Parent owns the report/evidence. Skills: project-stack-router,
go-backend-development, writing-plans, reviewing-security and
verification-before-completion; architecture/acceptance review is read-only.
Product tests/builds/scanners/SSH are NOT RUN here: unchanged evidence is reused
and unavailable tools/execution remain explicit. Fresh checks cover evidence,
Git/hash/documents and read-only CI/tool inspection. Original evidence/manifests
stay immutable; the [delta manifest](SHA256SUMS.finalization-20261213) covers only
changed/added files and excludes itself. Only necessary SmartDNS documents and
evidence are updated. Root Tunnel `PROGRESS.md/HANDOFF.md` stay unchanged; no
substitute progress/handoff is created. No P0-B/panel/Tunnel/Release/Production,
commit/push/merge/tag/release/deploy action occurs. Work stops at this PARTIAL
delivery.

## Approved Server/Client architecture — SD-ADR-001 revision2, 2026-12-13

**Current acceptance: P0-A PARTIAL.** This approved clarification supersedes
platform requirements in every historical acceptance table/next-input list
below and in retained evidence JSON. It changes product scope, not past test
results. [The architecture](../docs/smartdns/architecture.md) and
[P0 plan](../docs/smartdns/p0-plan.md) now distinguish the server from DNS clients.

- **Server Platform:** Controller, Relay, Exit and their host lifecycle run and
  install only on **Linux/amd64 and Linux/arm64**. Native verification currently
  focuses on Linux/amd64. **Windows Server/native SmartDNS Core is not a product
  target.** Windows Native SQLite and Windows Host Lifecycle are removed from
  Server Core acceptance; no Windows compiler/backend/ACL port is required.
- **Client Platform:** Windows, Linux, macOS, Android, iOS, Smart TV and other
  devices that can configure DNS use the service through existing DNS settings.
  Clients do not install VPN-AIO, SmartDNS Core, a VPN client or an agent.
  Encrypted DNS, when supported by both sides, uses the appropriate DNS
  hostname/URL/trust settings. No supported-OS/version compatibility is claimed
  without the actual resolver journey.
- **Management and independence:** the product keeps the single integrated
  VPN-AIO panel and the independent Core/API/DB/config/process/build. No required
  VPN/Tunnel/FRP/GOST dependency is introduced. P0-B remains not started; existing
  shared-file ownership, handoff and integration authorization boundaries apply.

Linux/arm64 remains a server target, with Native **NOT TESTED / DEFERRED** and
excluded from the current delivery criterion. Do not procure/provision/configure
an ARM runner or hardware. Historical cross-builds remain compilation evidence
only. Missing Windows Native tools/backends no longer block this product's
acceptance and are **OUT OF SCOPE / NOT TARGETED**, not PASS. Portable Windows
development checks do not prove DNS client compatibility.

| Current area | Status | Scope and remaining work |
| --- | --- | --- |
| Linux/amd64 Native SQLite, Journal, Recovery, Executor, Artifact and ProcessManager | PASS, bounded retained | Prior private native fixture and exact source/evidence remain; no new run and no production installation claim |
| Linux Host Lifecycle, cancellation/shutdown/cleanup and CLI/Race | PASS, bounded retained | Actual foreground owner/child/IPC and journal cases; general install/boot or host-kernel/power-loss acceptance is not inferred |
| Temporary systemd, two owner receipts and independent cleanup | PASS, bounded retained | Prior run02 and positive success/exited/0 observations; production service templates not installed; no rerun |
| PID reuse after Wait | PASS, bounded retained | Previous one top-level/three subtests only; unchanged |
| PID race before Wait completes | NOT RUN / supplemental qualification | No deterministic post-reap/pre-Wait fixture; additional coverage, without a safety PASS |
| Independent CI | BLOCKED / NOT RUN execution | Dedicated workflow/exact remote SmartDNS source/run absent; enabled Actions/admin access are not execution evidence |
| Security | PARTIAL; prior CLEAR_STATIC retained | Required Scanner NOT RUN / NOT AVAILABLE; missing tools/rules remain blocking under CI contract |
| Windows Native SQLite / Host Lifecycle | OUT OF SCOPE / NOT TARGETED | Removed from Server Core gates; historical NOT RUN evidence preserved |
| Linux/arm64 Native | NOT TESTED / DEFERRED | Supported server target in the design, not verified; no runner/hardware acquisition and no current acceptance blocker |
| DNS Client compatibility on all listed families | NOT RUN / NOT IMPLEMENTED | P0-A is management-only; actual DNS/resolver/data-plane checks belong to P1/P2 and require no client Core install |

Client tests must record OS/version/firmware, resolver configuration, endpoint,
network and auth/policy. Real DNS UDP/TCP, framing/TC fallback, A/AAAA/CNAME,
TTL/cache and negative responses are separate from the management TLS API.
DoT/DoH are tested only when advertised/implemented and supported by the tested
device/configuration, including TLS identity/bootstrap/fallback and the protocol
contract. Device resolver behavior and wire-level tests are distinct evidence.
The OS/firmware table in the architecture documents adapter/network precedence,
Wi-Fi/mobile differences, DHCP/router, browser Secure DNS, split DNS/IPv6/cache,
fixed resolver/IP and DNSSEC limitations. These are test constraints, not passing
compatibility results or a guarantee for every application/game.

DNS consumption authorization is independent of management/peer mTLS. Ordinary
UDP/TCP DNS has no product username/password field; source binding/policy must
authorize the observed source. NAT/CGNAT does not establish individual-device
identity; a DoH token does not authenticate a later origin TCP connection.
Transport-specific credentials cannot become a hidden mandatory client install.
The archived optional UDP agent idea is not a requirement of the current
DNS-settings-only product. Unsupported transport is explicit; unexecuted tests
remain NOT RUN. No DNS listener or data-plane code is added in this correction.

Historical revision2 correction: the five changed documents were this README, the three current design documents
and `build/ci-contract.md`. Existing Go source, API/schema, tests, dependencies,
workflow and all historical evidence/archive/manifests remain unchanged. The
architecture and plan are updated in place; no replacement progress/handoff is
created. Root `PROGRESS.md` and `HANDOFF.md` remain prohibited and are not written.
Selected skills: writing-plans for the existing plan and
verification-before-completion for documentation/Git/hash evidence; prior stack
discovery still applies (`go.mod`: Go1.26.2, stdlib HTTP/SQL, sqlite3v1.14.42).
Parent owns all changes; architecture and acceptance review are read-only.

[The current scope/evidence](tests/evidence/p0a-server-client-20261213/acceptance.json)
records the gate dispositions, actual checks, prior-evidence references and
remaining owners. This documentation-only task does not rerun product tests,
builds, scanners, systemd or PID tests; unchanged inputs and prior successful
evidence are retained. The new
[delta manifest](SHA256SUMS.server-client-20261213) covers only changed/added
files of this correction, excludes itself, and is verified after final writes;
all previous manifests are preserved as historical checkpoints. Git branch/HEAD/
index/refs and998 tracked files are compared to intake before delivery. No P0-B,
Tunnel, Releasev7.4.2, Production or commit/push/merge/tag/publish/release action
is performed. Removing out-of-scope Windows gates does not close CI, security
or unresolved Linux lifecycle qualifications.

## Historical acceptance records — before the Server/Client clarification

All platform-blocker and required-next-input statements below describe their
original checkpoints. Revision2 above controls current scope: Windows Core is
out of scope, ARM Native is deferred, and no Windows port or ARM runner is
required for current P0-A delivery. Past results and failed/unexecuted checks
remain unchanged. The older statements that host CLI is unavailable are also
superseded by the retained Linux host lifecycle evidence.

## Windows Native continuation — 2026-12-13

**Overall P0-A remains PARTIAL.** This continuation closes the available-tool and
permission inspection; it does not claim native Windows acceptance. The existing
`design/smartdns-unified-panel-20261212` worktree/branch and HEAD
`25de975e063b863f33630cfc13dec20d307d0106` are retained. The previous final manifest
matched the requested SHA256
`ebab9c95067988ff3801c586811e8d366674dee5f8f94c17779e138821d4a8bb` and all531 entries
were verified before writing. Its532 files, including the manifest itself, and
998 inherited tracked files were snapshotted; there were zero staged or tracked
changes. Root `PROGRESS.md` and `HANDOFF.md` are explicitly prohibited and remain
unchanged. No substitute continuity document is created.

The independent module still declares Go1.26.2, standard-library HTTP/SQL and
`github.com/mattn/go-sqlite3 v1.14.42`. Inspection actually ran on the user's
Windows11/AMD64 machine, with `go1.27.4 windows/amd64`, matching host/target and
`CGO_ENABLED=0`, configured `CC=gcc`. No GCC, Clang, clang-cl, CL, Zig or MinGW
compiler was found in PATH, named MSYS2/MinGW/LLVM/Scoop/Chocolatey locations or
the checked existing tool bins. `vswhere` returned an empty native-C installation
list. This is a bounded installed-tool inventory, not an exhaustive disk search.
No compiler, scanner, dependency or toolchain was installed and no system setting
was changed; command-local offline Go settings prevented implicit downloads.

There is also an independent implementation blocker. `sqlite_nocgo.go` selects
the unavailable SQLite stub. Enabling CGO alone would not qualify this module:
private-directory/database checks currently require Unix0700/0600 semantics;
Windows ACL protection is unimplemented. Non-Linux journal locking/readback,
HostAdapter, ProcessManager and ArtifactManager explicitly return unsupported.
The native host/process integration tests require `linux && cgo`. SQLite itself
is not claimed inherently incompatible with Windows; this module's verified
Windows persistence/ownership/lifecycle port is absent. No new port is attempted.

| Requested area | Result | Evidence and boundary |
| --- | --- | --- |
| Windows Native SQLite | BLOCKED / NOT RUN | Actual Windows tool inventory; CGO0 and no native C compiler; private-file/ACL port also absent |
| Windows Host Lifecycle | BLOCKED / NOT RUN | Host/Process/Artifact and journal-ownership backends are unsupported on Windows; no actual start/stop/crash-cleanup acceptance |
| Related process, shutdown, cancellation, cleanup checks | NOT RUN | Native backend unavailable; unchanged portable/Linux passing checks provide no new Windows evidence and were not repeated |
| PID race before Wait completes | NOT RUN | Existing fixture has no deterministic gate after kernel reap and before userspace Wait completion; feasibility assessment only |
| systemd, two receipts and independent cleanup | PASS, bounded retained | Previous run02 and two owner invocations remain unchanged and hash-verified; no SSH, test or cleanup repeated |
| PID reuse after Wait | PASS, bounded retained | Previous one top-level/three-subtest execution and original log unchanged; no rerun |
| Independent CI | Inspection PASS; execution NOT RUN | Repository owner/admin/push, Actions enabled and OAuth `repo`/`workflow` scopes confirmed; dedicated workflow/CODEOWNERS assignment absent; scope permits inspection only |
| Security Scanner | NOT RUN / NOT AVAILABLE in checked locations | govulncheck, Semgrep, Gitleaks, gosec, osv-scanner, trufflehog and Trivy not found; Python Semgrep absent; no installation |
| ARM64 Native | NOT TESTED / DEFERRED | Explicitly excluded from the current delivery criteria; no ARM host, runner lookup, cross-build or emulation pursued |
| Manifest / Git integrity | Verified by the final seal | Previous manifests preserved; only this existing README and new dedicated evidence enter the delta manifest; HEAD/branch/index/refs/tracked bytes checked against intake |

The PID feasibility assessment is read-only (`ses_d938f3cf8ffeP3ng358O0WrZF6`). A
zombie still reserves its numerical PID. A credible future Linux-only fixture
would intercept the actual owned waiter TID at successful reaping syscall exit,
retain the original `os.Process`, establish whether pidfd or PID signalling was
actually selected, and create a fixture-owned replacement via existing
`clone3(set_tid)`. Go's internal invalidation/locking order must be established;
the proposed window is not assumed to exist for every backend. The current
locked-thread worker executes `cmd.Wait()` immediately followed by `close(done)`
without such a hook. Pausing after Wait, sleeping/stressing, external reaping or
forged process objects would not prove this boundary. No tracer, seam, signal or
test was executed. The architect's optional external Go-source read was denied;
that denial was respected and actual runtime backend selection remains unverified.

CI used authenticated `gh api --method GET` only. Successful repository and
Actions responses confirm access; standard remote-main CODEOWNERS locations
returned404 and the five existing workflow paths contain no SmartDNS workflow.
Declared OAuth workflow scope is capability evidence, not a write/dispatch test
or authorization. Nothing was enabled, edited, published or dispatched. Historical
runner inventory was not queried again or treated as current capacity.

Exact command exits, timestamps, source/log hashes, tool paths, feasibility limits
and separate gate results are in
[the acceptance evidence](tests/evidence/p0a-windows-native-20261213/acceptance.json).
Observed timestamps retain the machine's actual UTC date2026-12-12;20261213 is the
task label. Selected skills: project-stack-router, go-backend-development and
verification-before-completion. Parent owns this report, evidence and integration;
the architect had no writable paths. No product code, tests or dependencies changed.
No test/build/scanner was run because the required native tools/backends are
missing and unchanged historical passes must not be repeated.

Both [starting](SHA256SUMS) and [previous final](SHA256SUMS.final) manifests remain
byte-preserved. They are immutable historical checkpoints. The new
[delta manifest](SHA256SUMS.windows-native-20261213) contains only files added or
changed during this continuation and excludes itself. It is generated after
the report/evidence writes; each entry is reopened and SHA256-verified. Its own
digest is delivered separately. Previous entries other than this explicitly
updated README remain unchanged; the README's old and new digests are recorded
in the final scope evidence. No P0-B, Tunnel, Releasev7.4.2, Production, commit,
push, merge, tag, publish or release action occurred.

## Remaining acceptance gaps — continuation 2026-12-13

**Final bounded delivery; overall P0-A remains PARTIAL.** Intake matched the previously
delivered manifest SHA256
`4ce9ab2e3751c10e6cfbe97abcfc3ad8bdd51a64c26904a2df654d22d0f505cf`:
all349 entries, no missing/unlisted files and no difference from the previous
delivery. Branch remains `design/smartdns-unified-panel-20261212`,
HEAD `25de975e063b863f33630cfc13dec20d307d0106`;998 inherited tracked files
are snapshotted, with zero tracked changes/staged entries. Index SHA256 is
`112c44382a74ccb058438194fed3de53b7fdc112b78b3743a722aeae3dd4d046`.
Parent alone owns this report; root Tunnel `PROGRESS.md`/`HANDOFF.md` are
explicitly prohibited and no replacement continuity file is created.

The unchanged module declares Go1.26.2, standard-library HTTP/SQL and
go-sqlite3v1.14.42. Windows actually has Go1.27.4/amd64, CGO0 and no detected
native C compiler; its platform backends remain unavailable. The previously
authorized `ubuntutest1` is Linux x86_64/kernel6.8.0-151/glibc2.39 with the
existing portable Go1.27.5/GCC toolchain. systemd255 and the existing root user
manager are running. Discovery timestamps retain the observed UTC date2026-12-12;
20261213 is the requested task label. Selected skills: stack routing, Go backend,
writing plans and security review; architect is read-only for the PID test method.

Parent implementation/acceptance plan for the current user specification:

- [x] Verify manifest/Git/evidence before edits; preserve old passing test inputs.
- [x] Inspect existing Windows tools, native host, scanners and CI permissions
  without installing anything or modifying infrastructure. Native ARM64 remains
  BLOCKED unless an existing authorized native host is actually established.
- [x] Add only a deterministic PID-number reuse test inside a verified private
  PID namespace, using fixture-owned helpers; no unrelated real PID may be signaled.
- [x] Exercise only a temporary systemd user unit with private network/mount
  isolation, then independently check unit/process/socket/lock cleanup. Do not
  install the supplied production units or infer boot/install acceptance.
- [x] Run only those new checks, review their safety/evidence, reconcile prior
  source/evidence hashes and publish separate platform/PID/systemd/CI/scanner
  statuses and the final manifest. No old suite/race/fuzz/build is selected.

PID checkpoint: `TestProcessManagerDeterministicPIDReuse` actually ran on the
private Linux/amd64 native runner with exit0, one top-level/three subtests PASS,
zero FAIL/SKIP. Real `clone3(set_tid_size=1)` reused reaped PID99/101/104 for
fixture-only children of different parents. The old manager's Stop, killAndWait
and Shutdown left each replacement alive with zero observed signals; normal IPC
quit/reap was confirmed. The test retains the actual `os.Process` and completed
Wait/done state. This verifies the post-Wait paths only; concurrent pre-Wait
signalling/pidfd behavior is NOT RUN and must not be inferred. No PID from a
host process was selected or signaled. Raw log SHA256:
`c521143cb8c33cfbdbfcfb1caafe50fa3670ef6effb0e2aa131f61270e1b037d`.
All41 pre-existing production Go files and232 prior evidence files still match
their intake hashes. No production code, dependency or previous test changed.

CI inspection is read-only. Existing repository credentials report admin/push
access, Actions enabled and zero registered self-hosted runners; main has no
branch protection/rules in the observed responses. These permissions do not
assign `.github/**` ownership. No dedicated SmartDNS workflow or local
CODEOWNERS assignment exists, so creating/modifying/dispatching CI is BLOCKED.
No workflow, secret, permission or repository setting will be changed.

Detailed intake/tool/permission records and byte backups are under the existing
approved temporary root `smartdns-p0a-gaps-20261213/`. Only this module and its
new acceptance evidence may change. P0-B, panel/Tunnel/Release/Production,
dependencies and Git publication remain excluded.

### Second systemd execution recovered and closed

The existing `systemd-native-02` process completed at the recorded UTC time
`2026-12-12T22:25:33Z`, exit0, no timeout, one top-level test PASS, zero FAIL/SKIP.
Its original execute/collect metadata, remote result and log agree. The compile02
source hash matches the delivered test; the retained test binary and both prior
production binaries match the recovered hashes. No third execution, old passing
test, product build, Race or fuzz was run during this closure.

The first outer attempt `systemd-native-01` remains **FAIL: fixture guard**,
exit1 before any fixture/unit creation. Its private network contained the
kernel-created inert `gre0/gretap0/erspan0` fallback devices. The corrected guard
requires UP loopback and permits only those exact fallback names, DOWN and
unaddressed. It never changes host networking or relaxes the namespace boundary.
Thus the two expected exit receipts below belong to two distinct owner
invocations inside successful run02; they are not two successful outer tests.

| Owner invocation in run02 | PID / starttime | Runtime-verified receipt |
| --- | --- | --- |
| First owner with explicitly started Relay | `251385 / 79363879` | `SERVICE_RESULT=success`, `EXIT_CODE=exited`, `EXIT_STATUS=0` |
| Reopened owner, stopped with no daemon autostart/replay | `251441 / 79364047` | `SERVICE_RESULT=success`, `EXIT_CODE=exited`, `EXIT_STATUS=0` |

Both receipts were67 bytes, SHA256
`709d8c793e810d2443c0c3e01d0dd730780942a5165a156e7cc0ff92c9400c2a`.
Equal body hashes are expected: each body has only those three exit fields.
Independence comes from a fresh absent path, exclusive no-follow creation,
runtime file/UID/mode/link/inode validation, and verified removal of the first
receipt before the second owner starts. The raw receipt files were then removed
with the private fixture. The delivered
[first](tests/evidence/p0a-gaps-20261213/systemd-native-02/receipt-owner-1.evidence.json)
and [second](tests/evidence/p0a-gaps-20261213/systemd-native-02/receipt-owner-2.evidence.json)
records are explicitly derived evidence from log lines9/13, not recreated or
retained originals. The original runtime log SHA256 is
`2a37341d1f6d5d82fe0684ad81f3f93f5a174686bb6de70643a650113c519573`.

The exact transient user unit was
`smartdns-p0a-9954cbfc-6602-41fb-af15-aaf66347bb8a.service`, with
`Type=exec`, `Restart=no`, `KillMode=mixed`,90s lifetime,10s stop bound,
`PrivateNetwork=yes`, `ProtectSystem=strict`, `NoNewPrivileges=yes`, private
working/write directory and pinned existing binaries. Runtime observations
bound owner/daemon inode, argv, parent, starttime, namespaces and cgroup to this
fixture. Neither supplied production unit templates nor real SmartDNS services
were installed, restarted or changed. This qualifies temporary management
runtime only; installation, boot policy and DNS/data-plane acceptance are NOT RUN.

Independent readback at `2026-12-12T22:32:18Z`, through a separate read-only SSH
observer, confirms the exact unit `not-found/inactive/MainPID0`, empty temporary
unit listings/runtime files, absent short fixture root and empty runtime-temp
directory. All three recorded process generations are absent, with zero
matching SmartDNS fixture processes. Only the host network namespace remained;
both fixture network namespaces and named netns were absent. Host listeners were
only baseline SSH/DNS/DHCP; the private Unix endpoint was absent. No actual
SmartDNS system/user unit or unit file was found. This observer performed no
start, stop, signal or delete; successful fixture cleanup was not repeated.
Source, binaries, build cache and evidence remain deliberately retained outside
the removed per-test runtime directory. See
[independent readback](tests/evidence/p0a-gaps-20261213/independent-final-readback.stdout).

`SD-01` (Important: collection could erase failed exit status) is VALID/RESOLVED,
repair_round1, parent owner: the fixed bounded `ExecStopPost` recorder and exact
positive assertions now prove both normal exits before collection can hide them.
The reviewer confirmed resolution and the auditor returned CLEAR_STATIC for the
corrected guard/recorder/teardown. Neither executed commands or scanners; review
scope and limits are in
[reviews-final.json](tests/evidence/p0a-gaps-20261213/reviews-final.json).

The pre-Wait PID race remains **NOT RUN**. A zombie retains its numerical PID
until kernel reap; the meaningful gap is after successful kernel reap and before
`os.Process` release / `cmd.Wait` return / publication of `done`. The current
locked-thread waiter has no deterministic gate there. A separate fixture could
intercept syscall exit on its own waiter TID, or use a disposable test-only
toolchain seam, then create the fixture-owned replacement with `clone3(set_tid)`
while retaining the original process handle. It must establish the actual wait
and pidfd/PID backend, ordering, attempted Signal/Kill, replacement identity,
liveness and bounded cleanup. Sleep/stress, external reaping, forged process
objects or pausing after Wait do not prove this gap. The architect reviewed
feasibility only; no tracing/seam/toolchain change or extra PID test was executed.
The read-only native Go1.27.5 wait/signal source is preserved as supporting design
evidence, not proof that the executed process selected pidfd.

| Final acceptance area | Status | Boundary / exact continuation |
| --- | --- | --- |
| PID reuse after Wait | PASS, bounded retained | Previous exact PID reuse,1 top-level/3 subtests; no rerun |
| PID race before Wait completes | NOT RUN | Deterministic boundary control is designed only; reviewed instrumentation/trace fixture required before separate execution |
| systemd and receipt1 | PASS, bounded | run02 first owner, positive `success/exited/0` |
| systemd and receipt2 | PASS, bounded | run02 reopened owner, positive `success/exited/0`; no autostart |
| Independent cleanup | PASS, bounded | Separate readback confirms no fixture unit/process/runtime file/listener |
| Windows Native | BLOCKED / NOT RUN | No native compiler and missing Windows lock/ACL/process/artifact backend; portable history is not native acceptance |
| Linux ARM64 Native | BLOCKED / NOT RUN | No existing authorized native ARM64 runner/toolchain; cross-build history is compilation only |
| Independent CI | BLOCKED / NOT RUN | Assigned workflow owner/native runners and separate dispatch/publication authority still required |
| Security Scanner | BLOCKED / NOT PERFORMED | Approved installed scanner binaries and local rules/advisory data unavailable; static CLEAR is separate |
| Manifest / Git integrity | PASS only after final verification | New final manifest below;998 tracked file hashes, two gitlinks, branch/HEAD/index and zero staged checked against intake |

The three new test inputs remain unchanged from their recorded corrected
checkpoint:

| File relative to this module | SHA256 |
| --- | --- |
| `internal/lifecycle/process_pid_reuse_linux_test.go` | `597329d466c6a0ea63fb03dce59da0f3600c2284bac5ebdd106f03e0d5623dc7` |
| `tests/helpers/pid_reuse.py` | `f6821a9fb013baebc3e765901e43f2b7f9bd80be89f50bc3eb04cf757368fb59` |
| `tests/integration/systemd_user_linux_cgo_test.go` | `a6911794d708f457c20b05d4566f409b84199d6ed4be70ec5589a254bdd40473` |

[Acceptance evidence](tests/evidence/p0a-gaps-20261213/acceptance-final.json) records
each gate and the remaining prerequisites. The starting [SHA256SUMS](SHA256SUMS)
is preserved byte-for-byte at its original digest above; it is historical and
is not the final manifest. The separate [SHA256SUMS.final](SHA256SUMS.final)
covers all current SmartDNS/design files, including original manifests, final
logs, derived receipts, report and
[scope verification](tests/evidence/p0a-gaps-20261213/scope-final.json), except
itself. Every entry is reopened and checked after final writes; its digest is
reported separately. All41 production Go files and232 prior evidence files still
match intake. Only this existing report and new dedicated SmartDNS evidence/final
manifest change in this closure; the three test files are preserved.

**P0-A remains PARTIAL and this closure stops here.** Remaining native-platform,
CI and scanner gates need the specific existing tools/implementations/ownership
listed above. No P0-B, shared workflow, Tunnel, Releasev7.4.2, Production,
commit/push/merge/tag/publish/release or prohibited root-document write occurred.

Independent Go module for Controller, Relay and Exit **management only**. This
does not implement DNS resolution, TCP forwarding, public Relay/Exit listeners,
the VPN-AIO panel adapter or SmartDNS-only panel mode. See the approved parent
`docs/smartdns/architecture.md` (`SD-ADR-001`) and `p0-plan.md` for product design.
This module also builds when copied without those parent documents.

## Host lifecycle acceptance — 2026-12-13

**Overall P0-A: PARTIAL.** The independent host adapter and its new CLI/Race
gates passed in the private native Linux/amd64 fixture. Independent CI, native
ARM64, Windows runtime and absent security scanners remain blocked. This section
supersedes the older host/CLI/CI status below; all historical evidence is retained.

Starting manifest `d15970ba9cb2e303340e01b58125136e9c87825e92dd1e7ee1c6942bb2a24a94`
and all250 entries matched on intake;998 inherited tracked files, Git index/refs
and all previous SmartDNS bytes are snapshotted. The existing branch/worktree is
retained. Source evidence is Go1.26.2, net/http/database/sql and the unchanged
sqlite3v1.14.42 pin; Windows has Go1.27.4/CGO0. Selected skills are stack routing,
Go backend, writing/executing plans, test-first development and security review.
Parent owns integration and this report. Root Tunnel documents/shared files are
outside scope and are not written; no alternate progress/handoff is created.

Practical implementation plan (the current user request is the specification):

- [x] Add a bounded independent host adapter with an explicit persistent owner
  for the existing ProcessManager and canonical Broker. No detached implicit
  startup, process adoption, PID-based signalling or automatic effect replay.
  Keep `status --file ... --client-cert ... --client-key ...` unchanged.
- [x] Add CLI and genuine ProcessManager journey tests for start/stop/restart,
  duplicate admission, unrelated-process protection, cancellation, deadlines,
  stale owner metadata and shutdown. Preserve the14/81 status tests and evidence.
- [x] Execute only new/affected native checks, new CLI/adapter Race, scoped vet
  and builds using existing offline tools and the private native fixture.
- [x] Check independent CI ownership and prepare module-owned inputs only;
  absent ownership keeps integration/execution BLOCKED and `.github/**` unchanged.
- [x] Obtain independent code/security review; reconcile retained evidence and
  final manifests; report separate platform, CLI, adapter, Race and CI gates.

Review focus: status must never construct a manager/recover the journal; socket
identity must exclude unrelated services and stale sockets; cancellation must
not release ownership before child Wait/final journal persistence; duplicate
restart must not replay; timeout must remain unknown even after cleanup succeeds.
No installation, new dependency/tool, P0-B/UI, Tunnel/Release/Production action or
Git publication is authorized. Existing native SQLite/Journal/Executor/Artifact/
ProcessManager/Recovery and old Race evidence is retained without repetition.

Architecture decision: `smartdnsctl host serve --file INVENTORY` runs in the
foreground as the explicit owner of one ProcessManager/Broker and exactly one
target. Clients use same-UID Unix IPC; no systemd/boot integration, implicit
detachment or PID adoption is introduced. The inventory pins executable bytes,
optional exact artifact receipt, target bootstrap and readiness paths; journal
is canonically `ScopeRoot/journal`. Every mutation requires a UUID request ID.
The current remote status/local diagnostic commands and existing top-level
lifecycle guards remain compatible. Architect: `ses_d93e0d611ffeYhiBU2TTq46ir3`.

Intermediate executed evidence (not the final acceptance gate): initial native
host journey21 PASS outcomes/zero FAIL/SKIP, including real three-role CLI
start/concurrent duplicate/restart/stop and durable unknown on stop timeout.
Windows portable host tests passed. A new FIFO bootstrap regression was RED;
finding `HOST-INPUT-01`, parent owner, repair_round1: adapter `config.Load` before
manager construction could block on a FIFO. It now consumes the existing
ProcessManager's private validated immutable launch instead. Targeted GREEN has
eight PASS outcomes/zero FAIL/SKIP; no ProcessManager source changed.
The first native RED also exposed an overlong test socket path; only fixture
roots were shortened beneath runner temp, retaining the107-byte production
bound. Original build-missing/RED and fixture failures are retained separately.
Review finding `HOST-R1`, Minor/VALID, parent owner/repair_round1, reproduced an
idempotency-key conflict carrying the earlier operation's success into another
action's response. The adapter now returns rejected without that operation ID.
Targeted GREEN4 PASS; independent re-review confirmed RESOLVED. Security review
returned CLEAR_STATIC; no actionable Important/Critical finding remains in the
reviewed delta. [Review records and limits](tests/evidence/p0a-host-20261213/reviews.json).

### Executed final gates

All six final native commands returned exit0 against the final integrated Go
inputs, with zero test FAIL/SKIP. No Go source changed after these checks. The
existing Go1.27.5/GCC13.3/cache were read-only inputs; source was mounted read-only
inside private mount/network/PID namespaces with loopback only, CGO1, GOWORK=off,
GOTOOLCHAIN=local, GOPROXY=off, GOSUMDB=off and GOVCS=*:off. No tool was installed.
Actual timestamps retain the observed UTC date2026-12-12;20261213 is the task label.

| Final command record | Executed result |
| --- | --- |
| `host-final-native` | PASS:15 top-level +24 subtests; new CLI, ownership, input/IPC, journal-observation and genuine ProcessManager journeys |
| `host-cli-race-new` | PASS:29 top-level +106 subtests; new host cases plus affected CLI/status consumers; separate from every historical Race result |
| `host-final-vet` | PASS: scoped CLI/lifecycle/integration vet, no diagnostics |
| `host-final-build` | PASS: actual standalone Linux/amd64 CGO1 `smartdnsctl` and `smartdnsd` |
| `host-final-ctl-version`, `host-final-daemon-version` | PASS: actual `go version -m` build information for both final binaries |

Exact argv/environment, input/log/source hashes and per-test outcomes are in
[the command index](tests/evidence/p0a-host-20261213/commands.json) and its
`host-final-20261213/` raw records. Eight rounds preserve build-missing, behavioral
RED, fixture setup failure, correction GREEN and final verification separately;
earlier failures were not overwritten. Temp backups remain in the operator's
`smartdns-host-p0a-20261213/` directory.

The final native journey executes real start/stop/restart for Controller/Relay/
Exit, duplicate and concurrent starts, duplicate restart without replay, durable
unknown on stop timeout, unrelated same-binary witness protection, changed
inventory/foreign target rejection, exact UID authentication and stale/live
socket behavior. Actual foreground CLI SIGTERM drains/reaps its daemon and
releases locks/listeners; SIGKILL triggers existing Pdeathsig and leaves no
executing child, though a nonexecuting orphan zombie may await namespace PID1.
Ownerless status/health preserve a seeded queued journal and every fixture file;
only explicit serve later recovers it to unknown without replay or autostart.
Forged PID metadata cannot select a victim. Pre-effect cancellation leaves state
unchanged; cancellation during a real SIGSTOP-blocked stop kills/Waits only the
owned child and durably records unknown. Forced numerical PID reuse was
**NOT RUN**; safety derives from retained handles/no PID adoption, with forged
metadata and unaffected witness actually exercised. No host-kernel/power-loss
or systemd/boot-service acceptance is inferred.

In the new Race command, the parent test binary, in-process CLI and adapter are
instrumented. Logs additionally confirm `actual host/daemon build race
instrumentation: true` for both signal/cancellation helper builds, exercising
real instrumented owner/daemon CLIs. The three-role journey's child binaries
remain uninstrumented. Existing14 top-level/81 subtest portable CLI evidence and
source tests are byte-preserved; the native Race run also executes the previously
Windows-skipped Unix-mode subcase (16 CLI top-level/82 subtests including two new
host tests). Previous native SQLite/Journal/Executor/Artifact/ProcessManager/
Recovery and historical Race inputs were reconciled rather than rerun.

| Final binary | Bytes | SHA256 |
| --- | --- | --- |
| Linux/amd64 `smartdnsctl` | 15627896 | `3f5c003a835f49819d63bdc67b7f62193dc0fc1ad8c1ca4a08e4c3b00c02682b` |
| Linux/amd64 `smartdnsd` | 14806208 | `11fe8f0b01c1fcdaa7691ade1bb44589a389e78d37c90d14f979632f65016741` |
| Windows/amd64 CGO0 `smartdnsctl.exe` | 10888704 | `575837110adb8b15a48acc3588a2c61be95eb1d7f70bda631a66f11490270c53` |
| Windows/amd64 CGO0 `smartdnsd.exe` | 7229952 | `57bacccd33ded6c6688a9223abd13c23d034468bbfa62222422e9672629727b1` |

Windows build/help/version and three real native/legacy guards returned their
expected exits (0/3). This is portable compilation/CLI evidence; native Windows
SQLite/owner/ACL/artifact/process acceptance remains unavailable. Relevant
Windows compile inputs are unchanged by Linux-only corrections. ARM64 evidence
is historical compilation only; no rebuild or native execution is claimed.

### Consolidated acceptance and boundaries

| Acceptance area | Status | Exact scope / blocker |
| --- | --- | --- |
| Host CLI status | PASS | Existing remote mTLS status preserved; affected consumers covered by the new native Race; no local recovery or fallback |
| Host Lifecycle Adapter | PASS, bounded independent owner | Actual ProcessManager/Broker through explicit foreground host serve; private Linux fixture; systemd installation/boot policy and panel adapter remain outside acceptance |
| New CLI/adapter Race | PASS |29 top-level/106 subtests; zero FAIL/SKIP; distinct from retained historical Race |
| Independent CI | BLOCKED | Dedicated workflow absent, no assigned `.github/**` owner/runner handoff; module contract updated; no workflow created/changed/dispatched |
| Linux/amd64 | PASS, private fixture | Previous native foundation retained; new host native/Race/vet/build passed; no production installation claim |
| Windows/amd64 | PARTIAL | Portable tests/build/guards pass; no Windows native process/Store/artifact/ACL backend or C compiler |
| Linux/arm64 | BLOCKED | No authorized available native ARM64 runner/compiler; old cross-build is not native acceptance |
| SQLite / Journal / Executor | PASS retained | Previous native source/evidence unchanged; no broad repetition |
| Artifact lifecycle / ProcessManager | PASS retained | Existing source/receipt/pin/version and private lifecycle evidence unchanged |
| Recovery | PASS retained | Existing unknown fence/no replay retained; new ownerless-status snapshot and explicit-serve behavior verified |
| Security static review | CLEAR_STATIC | Read-only independent review of the new trust boundary; limits in review record |
| Security scanners | BLOCKED | govulncheck/Semgrep/Gitleaks absent, NOT PERFORMED; no installation |

See [host contract/usage](deploy/host-lifecycle.md) and
[independent CI ownership contract](build/ci-contract.md). The existing target
fence after unknown is deliberately not cleared: no automatic reconciliation or
journal replacement exists. Optional artifact handoff requires an exact active
receipt and a fresh owner after shutdown; install/update/uninstall, systemd users/
units, boot restart policy, panel BFF, installer and shared startup wiring require
their separate owners and qualification. P0-B was not started.

Changed existing application file: `internal/cli/cli.go` only. New application
files are `internal/cli/host.go` and `internal/lifecycle/host{,_linux,_unsupported}.go`;
new tests are `internal/cli/host_test.go`, the three lifecycle `host*_test.go`
files and two integration host tests. README, module CI/host contracts, dedicated
evidence and manifest complete the allowed changes. Existing status code/tests,
ProcessManager/Broker/store/API/schema/dependencies/service templates stay intact.

[Scope reconciliation](tests/evidence/p0a-host-20261213/scope.json) matches998
protected tracked files and144 previous evidence files, unchanged branch/HEAD/
index/refs, and the original root-document hashes. Final SHA256SUMS covers all
SmartDNS files and preserved design docs except itself; every listed hash is
reopened and checked after the final report writes. Its final digest is delivered
separately to avoid a self-reference. No new branch/worktree, destructive Git,
commit/push/merge/tag/release, installation, Tunnel/Release/Production operation,
shared workflow or root PROGRESS.md/HANDOFF.md write occurred. No substitute
progress/handoff file was created. Work stops after this partial delivery.

## Portability and remaining P0-A gates — 2026-12-13

This continuation supersedes only the remaining-gate status below. The existing
`design/smartdns-unified-panel-20261212` worktree/branch and starting manifest
`993223d190a5372243b4584ec6fb6ef23e335aedc9765b38d0ba882878932500`
were checked: all182 entries match; all998 inherited tracked files, Git refs and
index were snapshotted. Previous passing Linux/amd64 SQLite, Journal, Recovery,
Executor, ProcessManager, Artifact and Race inputs/evidence are retained.
No unchanged passing test is selected for repetition.

Detected stack: this module declares Go1.26.2, standard-library HTTP/SQL and
go-sqlite3 v1.14.42. Local execution is Go1.27.4 on Windows/amd64; CGO is disabled
and no C compiler was found in PATH or the checked common toolchain locations.
Windows also lacks implementations of the Store owner lock, ProcessManager and
ArtifactManager; enabling CGO alone would not complete that port. Native Windows
acceptance is therefore PARTIAL/BLOCKED, not a SQLite/lifecycle PASS.

Parent-owned implementation plan, using writing-plans/executing-plans, the Go
skill, test-driven-development and reviewing-security:

- [x] Preserve and verify the starting manifest; inspect Windows native tools and
  unsupported source boundaries without installing anything.
- [x] Implement `smartdnsctl status --file TARGET --client-cert CERT --client-key KEY`
  in `internal/cli/{cli,status}.go`, with test-first coverage in
  `status_test.go`: one bounded mTLS GET, exact target identity, no proxy/redirect,
  strict response, no DB/manager mutation. Existing host lifecycle stays exit3.
- [x] Prepare independent CI components under `smartdns/build/`; document exact
  workflow ownership/dependencies while leaving `.github/**` unchanged.
- [x] Record ARM64/scanner availability, verify only the new inputs, obtain
  independent reviews, reconcile manifests and publish the final acceptance table.

Only `smartdns/` and its dedicated evidence are writable in this continuation.
Root `PROGRESS.md`/`HANDOFF.md` are explicitly prohibited Tunnel documents; no
replacement progress/handoff file is created. P0-B, shared panel files, other
worktrees, Release/Production and Git publication remain outside authorization.
Final overall acceptance: **P0-A PARTIAL**. The authorized continuation stops at
this delivery; blocked gates below remain open. Actual command timestamps keep
the observed UTC date2026-12-12;20261213 is the continuation's label, not a clock
correction.

Architecture review `ses_d93fdf0a5ffen5APktkDDBUTgV` confirmed that a one-shot
CLI cannot retain the existing ProcessManager's child handles: Linux children
use `Pdeathsig=SIGKILL`, and a new manager never adopts them. A typed systemd
host adapter can be implemented within `smartdns/`; its inventory-to-unit/UID,
install receipt, artifact handoff and crash reconciliation are not implemented
or qualified. This is an independent implementation/runtime gap, not a claim
that shared panel files are necessary for the host CLI. No new supervisor was
introduced. Panel BFF, startup and installer wiring remain separate P0-B work.

Finding `CI-NATIVE-01`, Important, parent owner, repair_round=1: both native
verifiers formerly checked CGO alone. Synthetic RED had eight failures:
cross-OS, cross-architecture, Windows and unsupported Linux architecture were
admitted by each script. GREEN passed both runners/all14 scenarios after
requiring matching Linux host/target (`amd64` or `arm64`) and CGO1. Actual
Windows/CGO0 admission stopped before project checks (PowerShell exit1, shell
exit3); shell syntax exit0. Evidence: `tests/evidence/p0a-portability-20261213/`.
These checks ran synthetic commands or preflight only, not prior product tests.
The [independent CI contract](build/ci-contract.md) assigns required workflow and
runner owners; `.github/workflows/smartdns-check.yml` is absent/outside scope.

### New CLI evidence and capability boundary

`smartdnsctl status --file TARGET --client-cert CERT --client-key KEY` now makes
one real TLS1.3 GET to `/api/v1/status` at the bootstrap's loopback listener.
The explicit client must be an allowlisted Controller; CA, DNS and signed
UUID/role are checked. Proxy environment variables and redirects are ignored;
headers/body and the five-second request lifetime are bounded. Every v1 field
must be present, nonnull, strictly decoded and compatible before JSON reaches
stdout. Success preserves the remote version and management-only status; it
does not certify a host installation or DNS service. No state DB, journal,
process manager, host executor or local fallback is accessed.

Exit0 means a valid management observation, exit2 invalid invocation, exit1
unavailable/invalid status. `health` remains a local non-probing diagnostic.
Install/Start/Stop/Restart/Update/Uninstall still return exit3. Local credential
paths are trusted operator inputs; regular-key and Unix0600 checks are applied
where meaningful, but Windows ACL protection and hostile local path-race safety
are not newly implemented. No intermediate CA discovery or downloads occur.

The [status verification](tests/evidence/p0a-portability-20261213/status/verification.json)
preserves RED, first failed GREEN and final GREEN. Final targeted CLI evidence:
**14 top-level and81 subtest PASS, zero FAIL, one SKIP** (Unix mode/Windows ACL
cannot be verified on Windows). The key-symlink rejection actually ran and passed.
The first implementation wrongly required Controller inventory capability even
without a repository; the second correction preserves its advertised true/false
value. Both cases passed. Scoped vet and formatting passed on the same hashes.
All other successful prior product checks are reused without rerunning.

An independent module-only Windows/amd64 CGO0 build completed, followed by actual
version/help/usage/lifecycle-guard execution; eight commands have recorded exits
and logs in [integrated build evidence](tests/evidence/p0a-portability-20261213/integrated-qa/result.json).
Native Windows SQLite/lifecycle/crash-cleanup and the new CLI against a native
daemon are **NOT RUN/BLOCKED**, not included in this portable fixture PASS.
The prior Linux/ARM64 binaries remain hash-verified historical artifacts;
they were not rebuilt or executed for this CLI delta.

| New Windows/amd64 CGO0 binary | Bytes | SHA256 |
| --- | --- | --- |
| `smartdnsctl.exe` | 10846208 | `4d047333cbbc8c0f0903767c3275844cef6afd2e903ad10e5985f0e65bf10731` |
| `smartdnsd.exe` | 7232000 | `7f88eb97634e33a9b20c77f0ea01e6d6c9412f1daa087e04663f120227b33e52` |

### Consolidated acceptance for this continuation

| Area | Status | Exact acceptance boundary / remaining blocker |
| --- | --- | --- |
| Linux/amd64 | PASS retained | Prior private native SQLite/Core/artifact fixture;77 underlying source/test inputs and80 prior evidence files unchanged. New CLI has Windows portable evidence only; no new Linux runtime claim |
| Windows/amd64 | PARTIAL | Real portable TLS CLI tests/build/guards PASS; native SQLite, Journal ownership, ProcessManager, Artifact lifecycle and crash cleanup NOT RUN. No C compiler; Linux-only backends and Windows ACL/durability port absent |
| Linux/arm64 | BLOCKED | No authorized available native ARM64 runner; old CGO0 cross-build retained as historical compilation only |
| Artifact lifecycle | PASS retained | Private Linux install/update/explicit schema1 rollback/uninstall retaining data; unchanged receipts/pins and prior logs; no host installer acceptance |
| ProcessManager | PASS retained | Private Linux owned children, lifetime lock, receipt/digest/version and cleanup; host process adoption/supervision unavailable |
| Host CLI | PARTIAL; lifecycle BLOCKED | New mTLS `status` verified; version/config/local-health/journal exist. Independent typed host adapter/inventory/install receipt/reconcile NOT IMPLEMENTED; disposable systemd acceptance unavailable |
| Independent CI | BLOCKED | Module admission scripts and consumer contract prepared/verified; dedicated `.github/workflows/smartdns-check.yml` absent, outside scope and without assigned owner; no CI job executed |
| Security Scanners | BLOCKED | govulncheck, Semgrep, Gitleaks absent; NOT PERFORMED. Manual security review is separate |
| Race | PASS retained | Prior native journal/lifecycle/artifact/process race results unchanged; new CLI race NOT RUN on local CGO0/no-C-compiler environment |
| Recovery | PASS retained | Prior queued/running->unknown, no replay, target fence, closed-snapshot restore and artifact interruption evidence unchanged |

SQLite, Journal and Executor remain the same bounded native PASS evidence from
the historical matrix below. Native Windows power/process-crash and host-kernel
failure tests were not attempted; this task makes no new cleanup guarantee for
an unavailable platform. No security scanner result is inferred from static
review. The [blocker record](tests/evidence/p0a-portability-20261213/blockers.json)
separates missing implementation, runtime and ownership.

Required next inputs before full P0-A acceptance: an approved existing Windows
CGO toolchain plus a verified platform backend/ACL/lock/process/activation port;
an authorized native Linux/arm64 sandbox; the independent host adapter and its
disposable systemd fixture; explicit independent-workflow ownership and runner
assignment; existing approved scanners/config/advisory data. Shared panel BFF,
startup, installer and policy paths require the P0-B integrator's separate
handoff, as listed in `host-contract.json`; they were not changed here.

Changed application files: `internal/cli/cli.go`, new `status.go` and
`status_test.go`. Changed build components: `build/verify.ps1`, `verify.sh`, new
`test_verify.py` and `ci-contract.md`. This existing README, dedicated evidence
and `SHA256SUMS` are the only other write targets. Parent Go module/API/schema,
dependencies, shared docs, service templates and all prior evidence remain
unchanged. Publication, installation and full P0-A acceptance are not claimed.

Independent specification and quality reviews passed with no new actionable
finding; security returned **CLEAR_STATIC**, and the final gate returned
**PASS_FOR_PARTIAL_DELIVERY**, explicitly retaining every blocked gate. Session
IDs, supplied source/diff package and assessment limits are in
[reviews.json](tests/evidence/p0a-portability-20261213/reviews.json). Independent
[QA reconciliation](tests/evidence/p0a-portability-20261213/qa-reconciliation.json)
matched77 foundation files,80 prior evidence files,13 historical Go log counts,
four prior binaries, final CLI source/test/vet inputs and both new binaries.
It executed no product test/build. `CI-NATIVE-01` is VALID/RESOLVED after its
targeted RED/GREEN and independent confirmation; no open Important/Critical
finding exists in the reviewed delta. Scanners remain BLOCKED.

The final publication check generates [SHA256SUMS](SHA256SUMS) after these last
report/evidence writes, then reopens and matches every listed file. The manifest
excludes itself; its digest and executed final check are reported separately in
the delivery response and preserved in the dedicated SmartDNS temporary evidence
root. [scope-final.json](tests/evidence/p0a-portability-20261213/scope-final.json)
records the exact branch/HEAD,998 protected tracked-file hashes, unchanged
refs/index and prohibited root-document hashes. The final gate is not a full
P0-A acceptance or production approval.

No Tunnel/Release/Production operation, external connection, existing workflow
change, new tool/dependency installation, new branch/worktree, commit, push,
merge, tag or release was performed. Root `PROGRESS.md` and `HANDOFF.md` were
not written, and no substitute continuity document was created. Other working
sessions are not claimed to have stopped. **P0-B was not started. Work stops
after this report; any outside-scope change needs separate authorization.**

## Final P0-A acceptance continuation — 2026-12-12

The existing branch/worktree and the starting manifest SHA256
`560699f04d1215319cb1aacd85bf3ba61f2427345f8dbf8021c5421522448808`
were verified. All998 inherited tracked files match that baseline;100 current
SmartDNS files were backed up before editing. Evidence for this continuation is
`smartdns-p0a-acceptance-20261212/p0a-final-acceptance-20261212/` in the
operator's temporary directory. There were no matching local/native SmartDNS
test processes at intake; the existing Linux/amd64 toolchain is still present.
No tools or dependencies are installed.

The parent owns changes and this acceptance report. The read-only tester
reconciled the delegated logs and source hashes; the architect checked the
artifact/process boundary. Unchanged SQLite/journal/fuzz evidence is reused.
The two previously unexecuted artifact crash/persistence tests now have four
native PASS outcomes, zero FAIL/SKIP (`p0a-missing-artifact-20261212`).
The authorized fixture work is complete:

- [x] Execute those missing native checks; preserve every failure and command log.
- [x] Verify and, with test-first corrections where needed, bind receipt, pin and
  actual Core version to each artifact-backed start. Exercise explicit update,
  rollback, crash interruption and retained-data uninstall in the private fixture.
- [x] Run only affected native/race/vet/build checks, then independent code/security
  review. Publish the16-area matrix, platform limits and final SHA256 manifest.

Status: **PASS for the private native Linux/amd64 artifact/process fixture;
overall P0-A PARTIAL**. Host CLI, standalone CI, native ARM64 and absent security
scanners remain separate BLOCKED gates. Windows portable execution is PARTIAL.
P0-B and panel integration are not started. Work stops at this delivery.
Root `PROGRESS.md`/`HANDOFF.md` are prohibited Tunnel documents and remain unchanged.

Finding `AP-01`, Important, VALID, RESOLVED, parent owner, repair_round=1: the old manager
validated executable bytes but could start retained artifacts with inactive,
missing or changed receipts, or a mismatching runtime version. A first RED
harness used a200ms start deadline and produced no valid negative evidence;
it remains preserved. The corrected healthy control passed and all five
negative cases failed with the old code (`p0a-start-guard-red2-20261212`).
The correction copies the receipt into ProcessOptions, requires binding for
staged paths, verifies the exact active receipt before Start/Restart and checks
the actual Core status version. ArtifactManager and ProcessManager now share a
lifetime scope lock, including while stopped, until explicit Shutdown.
Production code and all earlier evidence remain backed up.

The `p0a-guard-green-20261212` native run completed: artifact/process cycle and
guards eight PASS outcomes (two top-level/six subtests); lifecycle105 PASS;
zero FAIL/SKIP. The cycle executes genuine distinct-version Core binaries using
one canonical journal for Install/Start/Stop/Update/rollback/Uninstall. It checks
v1 -> v2 -> v1 readiness, refusal of a corrupt update before intent, live and
stopped generation exclusion, inactive-receipt refusal, PID/listener release and
retained DB/key/certificate/artifact bytes. Specification, code quality and final
readiness review by `ses_d940f75beffebPbBWTJNjaXwyC` passed for this bounded
fixture. Security auditor `ses_d940a052dffesGv3Tduenl7J8V` returned static CLEAR,
without an actionable finding. Temp access was denied to the reviewer; the
parent supplied exact inline code and execution evidence without changing
permissions. Reviews do not claim independent log execution or scanner coverage.

### Final execution evidence and acceptance matrix

The delivered [verification.json](tests/evidence/p0a-20261212/verification.json)
contains exact argv, environment, source/archive/log hashes, per-test results,
previous-evidence references and binary hashes. Its SHA256 is
`f55060901a11221fbce1552c044619ab103f30fac61d7c5675c12fd54dbd0a22`.
Raw logs include both RED attempts and all reported GREEN commands; no earlier
failure or evidence was overwritten. Unchanged SQLite, journal, credential and
JSON checks were reconciled with their source hashes instead of repeated.

| # | Acceptance area | Status | Evidence and scope |
| --- | --- | --- | --- |
| 1 | SQLite/CGO | PASS | `verification.json: reused.native-foundation`; native106 top-level/350 subtests, two non-CGO guards skipped; unchanged store/controller inputs reused |
| 2 | Journal | PASS | `final/lifecycle-race-final.log`,35+ prior journal cases and actual SQL final-write failure; idle reader `reused.journal-reader` |
| 3 | Recovery | PASS | `final/artifact-interruption.log`, `reused.journal-reader`; queued/running become unknown, no replay, closed snapshot starts fenced |
| 4 | Executor | PASS | `final/native-process-regression.log`; explicitly owned private children only; no host/systemd executor |
| 5 | ProcessManager | PASS | `green/artifact-process-green.log`, `final/artifact-process-race-final.log`; active receipt/digest/version, shutdown and ownership verified |
| 6 | Artifact Install | PASS | `green/artifact-lifecycle-green.log`, `final/artifact-process-race-final.log`; actual staged binary then canonical receipt and real management readiness |
| 7 | Artifact Update/Rollback | PASS | `final/artifact-interruption.log`, `final/artifact-process-race-final.log`; v1 -> v2 -> v1, explicit stopped handoff and schema1 rollback |
| 8 | Artifact Uninstall | PASS | Same logs; running/stopped process-generation exclusion, active/inactive deactivation, retained data/bytes and refusal to start inactive artifact |
| 9 | Crash/Persistence | PASS | `missing-tests/artifact-crash-persistence.log`, `final/artifact-interruption.log`; SIGKILL before receipt commit and after activation, SQLite abort and EFBIG |
| 10 | Race | PASS | `final/lifecycle-race-final.log`38 top-level/72 subtests; artifact/process2/6; no FAIL/SKIP; children built without race instrumentation |
| 11 | Security Scanners | BLOCKED | `runtime-inventory.stdout`: govulncheck/Semgrep/Gitleaks absent, NOT PERFORMED; no installation; static review is separate |
| 12 | Native Linux/amd64 | PASS | Final seven commands, CGO1 Go1.27.5/GCC13.3, kernel6.8.0-151/glibc2.39; private mount/network/PID namespace |
| 13 | Native Windows/amd64 | PARTIAL | `windows/result.json`: portable tests, both CGO0 builds and real CLI version exit0; native SQLite and Linux-only managers unavailable |
| 14 | Native Linux/arm64 | BLOCKED | `windows/result.json`: CGO0 cross-build only; no native ARM64 runner/C compiler, no ARM64 acceptance |
| 15 | Host CLI | BLOCKED | `smartdnsctl` lifecycle remains exit3/lifecycle_unavailable; version/config/health/journal diagnostics are not a host lifecycle implementation |
| 16 | Independent CI | BLOCKED | No assigned `.github/**` ownership or publication permission; no CI execution claimed |

The final frozen native source completed these seven commands with exit0,
zero test FAIL/SKIP. Counts include separate top-level/subtest outcomes:

| Command record under `tests/evidence/p0a-20261212/final/` | Result |
| --- | --- |
| `artifact-interruption` | 3 top-level +2 subtests PASS |
| `native-process-regression` | 2 top-level +11 subtests PASS |
| `lifecycle-race-final` | 38 top-level +72 subtests PASS |
| `artifact-process-race-final` | 2 top-level +6 subtests PASS |
| `cli-consumers-final` | 5 top-level PASS |
| `vet-final` | exit0, no diagnostics |
| `build-final` | exit0, both CLI binaries, GOWORK=off, CGO1 |

Build/test inputs use GOTOOLCHAIN=local, GOPROXY=off, GOSUMDB=off, GOWORK=off.
The portable toolchain, dependency cache and copied source were mounted read-only.
Only loopback was enabled in the private network namespace. Post-run inventory
found no matching SmartDNS test processes. Binaries remain in the exact dedicated
SmartDNS fixture directory; no service or host install was performed.

| Native Linux/amd64 artifact | Bytes | SHA256 |
| --- | --- | --- |
| final `smartdnsd` | 14808664 | `97b4ebbd25e5fcb9ca8c72d94cb8a8ef6ca214b0acfae3b5ecf80251f6ae9e20` |
| final `smartdnsctl` | 9965544 | `d03bebe0ada2fd88db540408cd7afd70772c21852588e251fc4bc1df647220b0` |
| exercised `fixture-v1`, final race cycle | 14808888 | `76e678071ec794940bd7d1c8572fc27cec3ebb30212572a1da8bc65d9aea53c6` |
| exercised `fixture-v2`, final race cycle | 14808888 | `038ecf42efe6ad91ebe0c5dbafecff50226a5d2260adae69c51411c369396fa2` |

Both final native CLI version commands actually ran with exit0. Linux binaries
use glibc dynamic linking; no musl compatibility claim is made. Windows/ARM64
portable binary hashes are recorded in `windows/result.json`.

Artifact activation commits by atomic receipt rename after staged-byte and
receipt fsync. Before commit, an interrupted Update retains the previous receipt;
after commit, a killed owner may leave the new active receipt and an unknown
journal intent. Reopening the journal fences that target and never replays it.
The precommit test SIGKILLs the actual owner at a deterministic context boundary;
its partial `.stage-*` residue is explicitly planted, not a claim of a mid-copy
crash. Power loss and host-kernel crash were NOT RUN. Nonempty runtime WAL/journal
requires explicit recovery and is refused by artifact management.

The runtime journey requires explicit Stop/Shutdown before changing the artifact,
then constructing a new ProcessManager with the exact returned receipt using
the same canonical broker journal. Artifact metadata is a trusted operator pin;
the actual Core version is confirmed during mTLS readiness after spawn. This is
a tested library composition; no single host CLI or automatic updater is enabled.
Rollback is explicit Update to a retained trusted pin with the same schema1;
there is no automatic health-driven rollback or schema downgrade. Uninstall
deactivates its receipt and deliberately retains binaries, DB, keys and config;
physical purge/garbage collection is not implemented.

Changed production files in this continuation: `internal/cli/cli.go`,
`internal/lifecycle/process.go`, `process_linux.go`, `artifact_linux.go`.
Updated native cycle test: `tests/integration/artifact_lifecycle_linux_cgo_test.go`.
New tests: `tests/integration/artifact_start_guard_linux_cgo_test.go` and
`internal/lifecycle/artifact_interruption_linux_cgo_test.go`. This README,
dedicated SmartDNS docs, evidence and SHA256 manifests complete the delivery.
The root [SHA256SUMS](SHA256SUMS) covers every delivered SmartDNS source/doc/evidence
file except itself; its own digest is announced in the final handoff. Historical
manifests and byte backups remain preserved in the temporary evidence directory.
No commit, push, merge, tag, release, new worktree, dependency/system-tool install,
Tunnel/Release/Production change or root progress/handoff write was performed.

Historical checkpoints below retain their original observations; open/pending
statements there are superseded only by the evidence matrix above.

## Recovered continuation — 2026-12-12 (historical checkpoint)

The existing worktree is `smartdns-unified-design-20261212`, branch
`design/smartdns-unified-panel-20261212`, base commit
`25de975e063b863f33630cfc13dec20d307d0106`. Implementation remains confined to
`smartdns/`; the parent progress/handoff are historical Tunnel documents and
must not be changed. The architecture and P0 plan's `DESIGN ONLY` labels record
the earlier design delivery; subsequent user authorization started P0-A.

The previous session stopped after independent portable QA and review, before
fixing the review findings. All 49 module files matched that tested snapshot on
recovery. Reused evidence from `smartdns-p0a-20261212T171122Z/qa` under the
operator's temporary evidence directory: Go1.27.4 Windows/amd64, `GOWORK=off`,
`CGO_ENABLED=0`; 45 top-level tests plus 161 subtests, zero test failures/skips,
vet and module verification passed. Both CLIs built for Windows/amd64 and
Linux/amd64/arm64; Linux builds were not executed. Seven tests behind CGO build
tags were **NOT RUN**, rather than passing or runtime skips.

| Finding | Current state | Owner and acceptance |
| --- | --- | --- |
| SDR-01: daemon returned while requests still drained | RESOLVED, independent re-review passed, repair round1 | Parent: bounded Shutdown completes before store close/process exit; two behavioral RED tests, then four daemon tests PASS |
| SDR-02: credential expired on an existing TLS connection | RESOLVED, independent re-review passed, repair round1 | Backend: every certificate in a verified chain is checked per request before repository access |
| SDR-03: case aliases of JSON fields bypassed exact schema | RESOLVED, independent re-review passed, Minor, repair round1 | Backend: exact DTO field names are checked before decoding, including nested objects; map keys remain distinct |

Current continuation evidence is `smartdns-p0a-resume-20261212T181225Z` under the
operator's temporary evidence directory. It contains byte backups, before/after
SHA256 manifests and actual command outputs. SDR-01's first RED harness exposed
an additional virtual-clock cleanup issue; the corrected harness produced two
behavioral failures and one passing control, then all four daemon tests passed.
The production fix has one repair round; the earlier harness failures remain
preserved. SDR-02/03 produced six failing top-level regressions, then 11 top-level
tests plus31 subtests PASS with zero FAIL/SKIP. The TLS test uses a historical
handshake clock and the same real keep-alive connection: an expired POST changes
from201/one repository call to401/zero calls. Its first request is health, so it
does not prove a real-time transition between two management requests.
Independent reviews inspected source and the parent's execution summaries;
their direct access to temporary logs was denied and was not bypassed.

Independent security assessment of the integrated foundation found no new
actionable Important/Critical issue. It was a static source review: scanners
`govulncheck`, Semgrep and Gitleaks are unavailable/not performed; dependency
advisory and native runtime safety are not claimed. Final targeted consumer
regression, scoped vet and all three independent build targets passed. Native
SQLite/race and independent CI remain
blocked by the available toolchain and write scope. P0-B is not started; no
shared-file ownership or integration permission has been granted. The proposed
journal recovery wiring is also blocked: there is no exclusive broker bootstrap
yet. Calling `MarkPendingUnknown` from `Broker.Run` could misclassify a live operation, so no
new recovery caller or test-only public API was introduced.

| Acceptance area | State at this checkpoint | Next concrete step |
| --- | --- | --- |
| A1: standalone module, API/config/CLI contracts | Implemented; previous portable evidence reused, final six consumer tests PASS in a module-only copy | Native management acceptance remains separate |
| A2: SQLite migration, PKI and enrollment registry | Implemented with portable crypto/validation evidence; native persistence NOT RUN | Run the seven existing CGO tests in a separately authorized native environment |
| A3: lifecycle journal and safe effects | Typed fixture contracts tested; real executor and exclusive broker recovery bootstrap incomplete | Establish journal ownership before wiring recovery; no host action is enabled now |
| A4: module build and distribution | Final three-target non-CGO build and scoped vet PASS; standalone CI blocked | Keep CI/shared files unchanged until ownership and authorization exist |
| P0-B: existing panel/adapter/SmartDNS-only | BLOCKED, not started | Approved shared-file handoff with the current panel owner is required |

Final QA ran on a copied `smartdns/` only, with `GOWORK=off`,
`GOTOOLCHAIN=local`, `GOPROXY=off`, `GOSUMDB=off`, `CGO_ENABLED=0` and dedicated
SmartDNS build/cache/tmp directories. All52 non-README files matched before and
after; the copied53 files stayed unchanged. The allowed concurrent README update
was recorded separately. Frozen source/copy manifest SHA256:
`aa09eae3c673587ea280e081a6989c18c5db6f72a095554bb30e1c469dd2cdaf`.

| Executed final check | Observed result |
| --- | --- |
| `go test -mod=readonly -count=1 -timeout=45s -json ./internal/config ./internal/cli ./tests/integration` | PASS, exit0, six tests/three packages, zero FAIL/SKIP |
| `go vet -mod=readonly ./internal/daemon ./internal/controller ./internal/contract` | PASS, exit0, no diagnostics |
| `go build -mod=readonly -o OUTPUT ./cmd/smartdnsd ./cmd/smartdnsctl` | PASS, exit0 for Windows/amd64, Linux/amd64 and Linux/arm64; six binaries, compilation only |

Exact argv, environment, output hashes and binary hashes are in
`qa-final/verification.json` inside the continuation evidence directory. The
prior full suite/modverify and completed correction tests were not repeated;
their relevant input hashes and logs were checked. No native SQL, race, systemd,
server, Tunnel or production tests ran. No dependency was installed.

| Changed production file, relative to this module | SHA256 |
| --- | --- |
| `internal/daemon/daemon.go` | `1c89893dbca26dedc21def53cb1518d49545364d9950c602031637b2f606e725` |
| `internal/controller/controller.go` | `1f50006bb2943d6212782227e4efa52f1ef207ff9fe83fa5ce65e48271721f11` |
| `internal/contract/json.go` | `83e576cbad8e5f9c7f4e4a900363955150a7f01ed54ab466ab738974a184a39b` |

This continuation changed those three production files and this existing README,
and added four regression test files. No file was deleted. The49 original module
files, prior design documents and older test evidence were preserved with byte
backups; new changes remain uncommitted. Parent `PROGRESS.md/HANDOFF.md` were not
updated because the user explicitly reserved them for Tunnel. No substitute
progress/handoff file was created. The inherited998 tracked files in this
SmartDNS worktree were hash-checked unchanged; development in other sessions is
not claimed to have stopped.

## Scope and dependencies

### Earlier acceptance checkpoints — 2026-12-12

The current user authorized completion of the remaining P0-A checks in this
same worktree/branch. P0-B, Tunnel/shared files, other worktrees, dependencies,
system installation, release/production and Git publication remain excluded.
The inherited parent progress/handoff contain Tunnel history and remain byte
preserved. This existing module README is the acceptance report.

Execution plan (parent integration owner):

- [x] Run the seven previously excluded native SQLite tests on a module-only
  copy with `GOWORK=off`, CGO and existing offline tools; record actual failures.
- [x] Test then implement lifetime-exclusive journal bootstrap, no-replay crash
  recovery, target fencing and bounded broker shutdown.
- [x] Exercise actual daemon processes in a private SmartDNS mount/network/PID
  namespace: start, stop, restart, abrupt death and resource release. Keep host
  lifecycle/install/update/uninstall unavailable until separately qualified.
- [x] Validate every management request against current validity and durable
  revocation/rotation, including keep-alive/concurrent requests; test bounded JSON.
- [x] Close the remaining fixture artifact gate: pinned stage/verify/activation,
  schema fence, update/readback and uninstall retaining all runtime data; execute
  the activated artifact with the existing owned ProcessManager in a namespace.
- [x] Add existing-only local broker journal readback without implicit recovery,
  and exercise a closed database snapshot restored behind the recovery fence.
- [x] Integrate, run relevant native/race/vet/build checks, obtain independent
  code/security reviews, then publish the evidence matrix and final hashes here.

Discovery: `smartdns/go.mod` declares Go1.26.2 and go-sqlite3v1.14.42;
the component uses net/http/database/sql and no panel imports. Windows has
Go1.27.4 and no detected C compiler/WSL distribution. An existing portable
Go1.27.5/GCC13.3 toolchain and cached SQLite pin were located on `ubuntutest1`;
mount/network namespace creation succeeded. The tools and original module cache
are read-only inputs; all new source/state/cache belongs to the SmartDNS test
root `/tmp/smartdns-p0a-acceptance-20261212-1855`. No installation is required.
`sweden` has no detected toolchain/container runtime; `ubuntu-test` was not used
after strict SSH host verification failed. No SSH trust policy was changed.

Selected available skills: project-stack-router, go-backend-development,
writing-plans/executing-plans for the coupled existing plan,
test-driven-development, systematic-debugging and reviewing-security.
The architect is read-only. In this finalization the backend owns the new
artifact manager and its broker request validation; the tester owns evidence
reconciliation and targeted owner-crash QA. The parent owns journal readback,
CLI/restore fixture tests, integration and this report. Evidence/backups are under the operator's
temporary `smartdns-p0a-acceptance-20261212/` directory. Baseline:998 inherited
tracked files, unchanged HEAD25de975e, zero staged, untracked SmartDNS files only.

The historical continuation was **IN PROGRESS** here; the final limited fixture
acceptance and separate remaining gates are recorded at the top of this file.

Recovery after the session limit, `2026-12-12T19:33Z`: the original worktree,
branch and HEAD above are confirmed; all998 inherited tracked files and79
SmartDNS files were snapshotted before any new edit. Byte backups and hashes are
in `smartdns-p0a-acceptance-20261212/finalization-20261212/before.json`
(SHA256 `560699f04d1215319cb1aacd85bf3ba61f2427345f8dbf8021c5421522448808`).
The previous continuation advanced beyond the historical seven-test blocker:
native SQLite, exclusive journal, process lifecycle, race and JSON fuzz evidence
are on disk. Their log/source hashes are being independently reconciled, rather
than rerunning unchanged passing checks. The latest unverified delta is
`tests/integration/process_owner_crash_linux_cgo_test.go`; its targeted native
and race checks and final independent code/security reviews are pending.
No scanner was detected in the local/native PATH or known portable tool bins;
`govulncheck`, Semgrep and Gitleaks are **NOT PERFORMED / BLOCKED**, and none was
installed. The native artifact inventory recorded no matching SmartDNS test
processes at that observation. Root `PROGRESS.md/HANDOFF.md` remain prohibited
Tunnel documents; this existing report is updated without creating a substitute
progress/handoff file. P0-B remains not started.

Finalization checkpoint, `2026-12-12T19:48Z`: QA reconciled the previous
seven-test, integrated-native, integrated-race, state-role and restart evidence
against their archive/source/log hashes. The unchanged native suite has106
top-level and350 subtest PASS outcomes, with two non-CGO guards skipped; race
has65 top-level and130 subtest PASS outcomes with the same two skips. JSON
mutation fuzz passed25848 executions. Fresh owner-crash native and scoped race
checks passed (one top-level native test; two top-level/four subtests under race).
Race instruments the manager/test binary; its daemon child is built without
`-race`. An owner-crash child can remain a nonexecuting zombie until namespace
PID1 exits; its listener/runtime/scope locks are released and an independent
witness stays healthy. QA details are in `finalization-20261212/qa/qa-results.json`
(SHA256 `909b735762e493b46b2b7b4254271fb6c923fa1f324020693ebae415b20a9f92`).

The local `smartdnsctl journal get --dir DIR --id UUID` now reads only an
existing idle broker journal, without migration or recovery; a live owner,
invalid purpose marker or symlink fails closed. Daemon `/api/v1/jobs` still
reads its own role DB and is not the broker readback route. A closed DB snapshot
fixture preserves inventory and explicitly sets the recovery fence before
daemon startup; listener admission is denied and runtime ownership released.
The native module-only `final-journal-read-green` run passed seven selected
tests, five selected race tests and scoped vet, all exit0 and zero FAIL/SKIP.
The first sidecar RED fixture failed because SQLite had created an empty WAL;
the corrected fixture preserved it and passed without a production fix. Its
wrapper intentionally expected failure and therefore exited1; that wrapper is
not a failed product check. Final artifact integration and review remain open.

The readback review identified two Important findings in the new reader. This
task is in **Review and Fix** mode under the user's existing P0-A authorization;
the parent owns both corrections. No root/Tunnel or schema change is involved.

| ID | Classification / resolution | Evidence and root cause | Correction / verification / stop condition |
| --- | --- | --- | --- |
| JR-01 | VALID, RESOLVED, Important; repair_round=1 | RED32MiB actor allocated67128448B in Go | SQL bounds every returned column before Scan; native13/race10 PASS outcomes and scoped vet exit0; independent re-review confirmed |
| JR-02 | VALID, RESOLVED, Important; repair_round=1 | Four FIFO subprocesses each blocked until5s test timeout | Lstat then O_NONBLOCK/O_NOFOLLOW and prior/open/current inode checks; four FIFO cases passed native/race; independent re-review confirmed |
| JR-03 | VALID, RESOLVED, Minor; repair_round=1 | SQLite mode=ro created empty WAL/SHM, reproduced by file-count/hash regression | Immutable readback after owned sidecar validation; nonempty WAL/journal rejected; file/hash regression passed and independent re-review confirmed |

The `final-jr-green` correction run has zero FAIL/SKIP: native13 PASS outcomes
(nine top-level/four subtests), race10 (six top-level/four subtests), scoped vet
exit0. Reviewer `ses_d944172a0ffeG36ZxBnhWhjaap` and security auditor
`ses_d94409339ffeGn4GVGjDmR9L17` read the corrected source and found no remaining
actionable issue in this delta. They did not execute tests or access Temp logs;
the parent supplied executed evidence. Scanner gates remain blocked.

Checkpoint: `baseline-native/native-seven` completed with exit0, seven top-level
PASS/zero FAIL/SKIP on the native module-only copy. The journal regression first
produced seven failing outcomes (five top-level/two subtests): concurrent owner,
queued/running recovery, corrupt document, restore fence and symlink lock. Round1
implements lifetime ownership/recovery without migration or dependency changes.
All journal cases including owner SIGKILL and recovery write rollback passed in
the next native run. That snapshot also captured unfinished process-manager
tests and two unrelated certificate fixture setup failures, so its aggregate
result is **FAIL**, never a full-suite PASS. The fixture CA time range was
corrected in round1; the subsequent frozen integrated native suite passed.

Additional behavioral regressions captured then corrected in round1:
unbootstrapped Broker execution, returning `queued` after persistence failed
following an effect, and daemon resource release before a cancelled handler
finished. Portable broker tests (five at that checkpoint) and daemon tests
(five) passed. Broker shutdown now closes admission and keeps its journal lock
until the effect/final persistence completes; a shutdown deadline is not early
ownership release. Daemon handler tracking keeps SQLite open until handlers
actually exit; an uncooperative handler needs process termination by its owner.
The target operation remains bounded and ambiguity is never converted to success.

The native integrated module suite completed with exit0:456 PASS outcomes,
zero FAIL and two SKIPs (`TestNoNativeSQLiteNeverStartsListener` and
`TestUnavailableSQLiteFailsClosed`, guards for a non-CGO build). The11 real
process subcases passed, including all three roles, owned PID reaping/listener
release, an unaffected independent witness, concurrent starts, shared-state
exclusion, readiness denial cleanup and durable unknown after stop timeout.
`go vet ./...`, both native CLI builds and `go mod verify` passed. The native
Store/Controller tests include migration rollback, cancelled transactions,
two-handle CAS, credential CAS and commit-error rollback. The real-time expiry
test performs two management requests on the same TLS connection, waits for
the signed expiry and observes401 with no second repository call.

An additional state-purpose regression first reproduced shared/reused broker
and daemon DB directories. Round1 uses a common `owner.lock` with an immutable,
fsynced `journal-v1`/`runtime-v1` marker. Four ownership cases plus the journal
regressions passed:14 outcomes/zero FAIL/SKIP. No migration changed.

New JSON boundary/corpus checks passed; mutation fuzz and final native/race are
pending. No scanner was found locally or on the native runner; none was
installed. Independent reviewer and security auditor found no actionable
Important/Critical issue in the reviewed journal/credential paths; process
review and remaining runtime evidence are tracked separately below.

- Go module: `github.com/robin808far/VPN-AIO/smartdns`, Go directive `1.26.2`.
- Standard library HTTP/JSON, validation, TLS and Ed25519/X.509.
- One explicit existing project pin: `github.com/mattn/go-sqlite3 v1.14.42`.
  No imports, replacements, shared SQLite files or mandatory services from VPN,
  Tunnel, FRP, GOST or the parent module. No `go.work` is needed.
- Native SQLite requires CGO and a C compiler. Without CGO, daemon startup fails
  with `native_sqlite_required`; no memory/JSON persistence fallback is used.

## Implemented foundation

- Strict bounded bootstrap JSON with schema v1, explicit loopback management
  listener, absolute state/key paths and an allowlist of controller UUIDs.
- A single daemon entry point selects `controller`, `relay` or `exit`; state is
  bound to UUID and role. All three remain management-only.
- API1 status/capabilities, Controller node inventory, CAS revisions and a small
  maintenance configuration. Unknown/duplicate fields, oversized JSON and stale
  ETags fail closed. Responses are private `no-store`.
- Independent embedded SQL migration with checksum, identity scope, node/config
  state, recovery-disabled marker, enrollment grants/identities and operation
  journal. Transaction commit errors propagate. Native Linux/amd64 transaction,
  rollback, persistence and concurrent CAS execution has passed.
- Role/UUID-bound certificates and TLS1.3 mTLS. A trusted CA alone grants no API
  access; the controller UUID must also be in the configured allowlist.
- Bounded one-use enrollment service contract with CSR proof of key possession
  and a durable registry interface. There is no public enrollment endpoint.
- Lifecycle broker: mandatory exclusive bootstrap, copied owned inventory,
  journal intent before effects, observation after effects, durable unknown
  fencing and no replay. Shutdown retains ownership until effects/finalization
  finish. Use one canonical broker directory, separate from every daemon DB.
- Linux owned-process manager: pinned open executable inode, fixed `--config`
  arguments, private immutable launch inventory, TLS readiness, child handles,
  SIGTERM/kill/Wait bounds and a lifetime scope lock. It controls only children
  launched by that manager; it does not adopt systemd or preexisting processes.
  The actual daemon process fixture is verified; host CLI remains unavailable.
- Per-request native credential registry: current chain/time and allowlist plus
  retained revocation/full-certificate pin; local CAS rotation never revives a
  revoked identity. Admission linearizes at the DB read: admitted requests can
  finish, while requests after commit fail with the old credential, including
  keep-alive. Only an exact absent-row result permits offline bootstrap trust.
- `smartdnsctl version`, `config validate --file FILE`, and local diagnostic
  `health --file FILE`. Health diagnostics do not create/migrate SQLite or claim
  the daemon is running. Host lifecycle commands return exit3
  `lifecycle_unavailable`.
- `smartdnsctl status --file FILE --client-cert CERT --client-key KEY` probes the
  exact loopback management peer with explicit allowlisted Controller credentials;
  the new evidence and security/platform limits are recorded above.
- Isolated service templates in `deploy/systemd/`; not installed or qualified.

## Build and checks

Run from this directory, with the existing toolchain and cached dependency:

```sh
GOWORK=off GOTOOLCHAIN=local GOPROXY=off go test -mod=readonly -count=1 -timeout 2m ./...
GOWORK=off GOTOOLCHAIN=local GOPROXY=off go vet -mod=readonly ./...
GOWORK=off GOTOOLCHAIN=local GOPROXY=off go build -mod=readonly ./cmd/smartdnsd ./cmd/smartdnsctl
```

`build/verify.ps1` and `build/verify.sh` run these module-only checks. Add
`-RequireNative` (PowerShell) or `--require-native` (shell) to require CGO1 and
matching actual Linux host/target on amd64 or arm64. Cross-build, Windows and
unsupported architecture cannot pass this native-admission gate. A successful
non-CGO build does **not** verify SQLite, native
service lifecycle, restore or operational DNS. CGO-only tests are excluded by
the toolchain in that build; they are not passing tests.

There is no shared CI workflow in this delivery: writing `.github/**` is outside
the current authorization. Native Linux/amd64 tests and execution use CGO1;
ARM64 native execution/CGO build is blocked by missing ARM C compiler/runner.
The final CGO0 cross-build succeeded; it is compilation evidence only and cannot
provide native SQLite. No musl toolchain is installed. Final native race evidence
is recorded above.

## Bootstrap and secure management

`schema/bootstrap-v1.schema.json` documents the portable JSON shape. The Go
validator additionally enforces clean absolute paths and an explicit loopback IP
with port1024..65535. Provide UUID, role, stateDir, listen, certFile, keyFile,
caFile and allowedPeers. Secret material is referenced by path, never embedded
in returned JSON. Keep each role's state directory0700 and key/database0600.
Only the matching process identity may reuse a state directory.

Certificates are pre-enrolled offline for this foundation. URI SAN:
`spiffe://smartdns/<role>/<UUID>`; DNS SAN: `<UUID>.smartdns.internal`.
`identity.ClientTLS` validates that exact server name/identity using explicit
roots. The dial address may be loopback; disable neither chain nor name checks.
The server requires verified client certificates and a controller UUID allowlist.
There is no redirect-following management client or arbitrary URL/command proxy.

```text
smartdnsctl version
smartdnsctl config validate --file <absolute-bootstrap-path>
smartdnsctl health --file <absolute-bootstrap-path>
smartdnsctl status --file <target-bootstrap-path> --client-cert <controller-cert> --client-key <controller-key>
smartdnsd --config <absolute-bootstrap-path>
```

The last command requires native SQLite and provisioned private certificate
files. Do not run the service templates on existing VPN/Tunnel servers as part
of P0-A verification.

## Incomplete and blocked acceptance

**P0-A is not fully accepted.** Native Linux/amd64 SQLite, management process
lifecycle and persisted peer revocation/rotation have execution evidence.
ARM64/musl, complete Windows runtime, host lifecycle/install/update/uninstall,
security scanners and standalone CI remain open. Artifact receipts and the
private native lifecycle are verified above; closed-snapshot restore with an
explicit recovery fence is verified, while general restore reconciliation is
not enabled. Local rotation requires an explicitly authorized caller to verify
the replacement chain and key possession; there is no public rotation endpoint.
Lease renewal, data plane and remote SSH installation are unavailable. The
bootstrap allowlist remains immutable during the process; enrolled identities
are not automatically granted allowlist membership. Expiry applies to every
verified chain certificate; root-CA revocation/rotation is not hot-reloaded.

The supplied recovery marker is set by explicit restore tooling; it does not
detect an arbitrary manual rollback of the entire database without an external
trusted anchor. No HTTP API clears the fence or revives old trust/credits.

Parent files, parent progress/handoff, shared Go configuration, panel code, CI,
Tunnel worktrees and release7.4.2 are outside this implementation's write scope.
P0-B needs a separate approved shared-file handoff and is not started.
