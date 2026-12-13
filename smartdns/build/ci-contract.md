# Independent SmartDNS CI contract

## Authorized exact-source workflow — 2026-12-13

The owner authorizes `.github/workflows/smartdns-ci.yml` and the limited
`ci/smartdns-p0a-final` commit/push. This supersedes historical ownership/tool
restrictions below. All existing VPN-AIO workflows remain unchanged. Actual
acceptance is established by that workflow's results/artifacts for the exact
published SHA, not by this contract or an intermediate source snapshot.

- Workflow token: `contents: read`, persisted checkout credentials disabled,
  exact event commit, no submodules; valid SHA-pinned checkout/setup/upload actions.
- Independent source boundary: all `smartdns/**`, `docs/smartdns/**`, and this
  dedicated workflow. No parent package is built or tested by this workflow.
- Native: Linux/amd64, Go1.27.5 (module minimum1.26.2), CGO1, `GOWORK=off`, real
  SQLite; complete tests, vet and both CLI artifacts, with positive named
  migration/journal/recovery/process/host cases. Source/cache read-only in private
  mount/network/PID namespaces, loopback only, offline native execution. Inputs
  under `/tmp` or `/run` are rejected before private mounts hide them.
- Root ownership fixture is isolated and positively required, followed by the
  suite as the normal runner UID. Five documented inapplicable test skips remain
  visible; inventoried packages without tests are separate. Any other skip,
  missing required positive case, nonzero exit or absent report fails acceptance.
- Scanner versions and download/rule/binary hashes are pinned/recorded. Tools
  provision only in temporary locations. Semgrep enables Go/Python/Actions and
  generic configuration rules on every file, with full path coverage enforced.
  Gitleaks has no scan exclusions: only exact reviewed values/locations/whole-file
  hashes may be dispositioned. Original values are never written to reports.
  Govulncheck uses the actual nested module and official advisory snapshot.
- Every job preserves sanitized reports, exact source manifest, versions,
  command exits and output SHA256 sums, including failures. Final report checks
  fail closed when a scanner or native result is missing. No runtime keys/DBs or
  source snippets containing candidate secrets are uploaded.
- Source freezes before verification. The repository final manifest excludes
  itself; artifact `source.sha256` includes it and every other source byte, and
  must match after all checks. Each artifact names the exact GitHub SHA.
- ARM64 Native remains **NOT TESTED / DEFERRED**; Windows Native is out of scope.
  P0-B, panel integration, DNS data plane, production install/deploy and releases
  are excluded. Existing broad CodeQL push triggers are independent repository
  behavior and do not substitute for this SmartDNS workflow.

The original `verify.sh`/`verify.ps1` offline consumers below retain their own
contracts; they do not bootstrap tools. Current workflow helpers are under
`build/ci/`. Historical observations below are preserved as evidence of their
original checkpoints, not current execution results or authorization barriers.

## Current scoped P0-A disposition — 2026-12-13

P0-A is **PASS_SCOPED** for the current branch revision: its exact-SHA `native`
and `scanners` jobs succeeded, and the downloaded archives, report checksums and
complete source manifest verified against that SHA. The native job covers Linux/amd64,
CGO=1, GOWORK=off, real SQLite, the full test suite, vet and both CLI builds in
private namespaces. The scanner job runs govulncheck, Semgrep and Gitleaks over
the entire independent SmartDNS source boundary and fails on missing paths,
reports, data/config or unresolved findings. The latest exact-source workflow
run for `ci/smartdns-p0a-final` is authoritative; root `PROGRESS.md` records its
SHA, run ID and artifact hashes.

The result is limited to P0-A. P0-B/panel, P1 DNS/resolvers, production
installation, Windows Native and Linux/arm64 Native are outside this acceptance;
ARM64 remains **NOT TESTED / DEFERRED**. The pre-Wait PID case remains a
supplemental **NOT RUN** item.

## Historical blocker checkpoint before publication — 2026-12-13

Independent Linux/amd64 CI remains a **required P0-A gate: BLOCKED**, execution
**NOT RUN**. Fresh authenticated GET inspection confirms repository admin/push
and enabled Actions, but no SmartDNS workflow among the five registered
workflows; the dedicated local path is absent and the exact SmartDNS branch
returns404 remotely. Current source is untracked/uncommitted. No traceable CI
run against these bytes exists. Obtaining one requires a published source
snapshot beyond the user's current no-commit/no-push boundary.

No standard local/remote-main CODEOWNERS was found. Absence alone does not deny
the user's authority or prevent explicit assignment; credential capability is
also not task ownership. The inspected records do not establish a named
integrator/path/trigger assignment and the Linux/amd64 private namespace,
native compiler and pinned offline-cache handoff. No runner lookup/provisioning,
workflow creation/dispatch or existing VPN-AIO workflow change is selected at
this stop. A successful private fixture is not a CI run. Required future output
remains module-only Linux/amd64 build/test, GOWORK=off, native CGO/SQLite and
retained source/argv/env/log/binary hashes with nonzero/skip results preserved.

The Security row below explicitly requires existing approved govulncheck,
Semgrep and Gitleaks plus local data/config. It therefore remains **BLOCKED**,
scanner execution **NOT RUN / NOT AVAILABLE** in the inspected locations; static
CLEAR evidence is retained separately. P0-REVIEW itself names independent review,
but A4/exit-A also require CI/security and no approved exception to this explicit
scanner contract was found. Missing scanners are a blocking evidence gap, not a
confirmed vulnerability; nothing is installed or downloaded. Pre-Wait PID
qualification is **supplemental NOT RUN**, not an extra CI exit gate: its exact
boundary is untested, while the mandatory owned-target invariant and previous
post-Wait observations retain their bounded evidence. No safety PASS is inferred.

See [the current acceptance report](../README.md#p0-a-finalization--2026-12-13)
and [inspection/evidence hashes](../tests/evidence/p0a-finalization-20261213/acceptance.json).
Historical ownership/authorization statements below describe their original
tasks; current user scope and the concrete publication/execution barrier above
control this finalization. Only necessary SmartDNS documents/evidence change.

## Approved Server/Client scope — SD-ADR-001 revision2, 2026-12-13

The Server Core targets **Linux/amd64 and Linux/arm64 only**. Current native
acceptance focuses on Linux/amd64. Linux/arm64 Native is **NOT TESTED / DEFERRED**,
excluded from the current delivery gate; do not provision, acquire or configure
an ARM runner/hardware to close it. Windows Server/native Core, Native Windows
SQLite and Windows Host Lifecycle are **OUT OF SCOPE / NOT TARGETED**, never
blockers for Server Core acceptance. Existing portable Windows checks are
development evidence only, not DNS client compatibility or supported server
artifacts. No Windows backend/compiler port is required by this contract.

The integrated VPN-AIO panel remains the management surface and the Core remains
independent, with no required VPN/Tunnel/FRP/GOST dependency. DNS clients use
their existing DNS settings; they do not install VPN-AIO/SmartDNS Core or an
agent. Windows/Linux/macOS/Android/iOS/Smart TV compatibility belongs to actual
DNS UDP/TCP, conditionally supported DoT/DoH, client authorization/source binding
and real system-resolver journeys in the data-plane stage. OS/version/firmware,
network and browser/router resolver limits must be recorded as in
[the approved architecture](../../docs/smartdns/architecture.md). These client
checks are currently **NOT RUN / NOT IMPLEMENTED**, not P0-A management tests.

Retained Linux/amd64 foundation, host CLI/Race, temporary systemd/two receipts
and cleanup passes keep their bounded scope. The pre-Wait PID race remains
NOT RUN, dedicated CI execution remains NOT RUN/BLOCKED, and missing scanners
remain NOT RUN/NOT AVAILABLE. Confirmed repository admin/Actions access and
OAuth `repo`/`workflow` scopes are inspection evidence only; a dedicated workflow
and its assignment/execution still do not exist. Removing Windows and deferring
ARM does not turn any of these checks into PASS. No P0-B integration, shared
workflow write/dispatch, tool installation or external service action is
authorized by this documentation correction.

## Host adapter delta — 2026-12-13

Ownership was rechecked in the existing SmartDNS worktree: no tracked
CODEOWNERS/OWNERS rule assigns a dedicated SmartDNS workflow, and
`.github/workflows/smartdns-check.yml` is absent. The current request permits
independent SmartDNS files, but does not assign ownership of `.github/**`.
Therefore no workflow is created, copied, enabled or dispatched; integration and
remote execution remain **BLOCKED**. Existing VPN-AIO/Release workflows are
unchanged. This module's private fixture result cannot be called a CI result.

An independent job consumer must include the additive `host` CLI and owner tests:

```sh
go test -mod=readonly -count=1 -timeout=180s -json ./internal/cli ./internal/lifecycle ./tests/integration -run '^TestHost'
go test -mod=readonly -race -count=1 -timeout=180s -json ./internal/cli ./internal/lifecycle ./tests/integration -run '^Test(Host|CLIStatus|CLICommandsAndInvalidConfig$|CLILifecycleCannotMutateAHost$|JournalReadback)'
go vet -mod=readonly ./internal/cli ./internal/lifecycle ./tests/integration
go build -mod=readonly -buildvcs=false -o RUNNER_TEMP/bin/ ./cmd/smartdnsctl ./cmd/smartdnsd
```

These commands require the isolation/native admission described below and must
be invoked with actual runner-temp paths. The unchanged14 top-level/81 subtest
status evidence is retained; a new Race run is separately identified. Genuine
Core children in the three-role journey are not race-instrumented; its test
binary, in-process CLI and adapter are. The owner-signal/cancellation helper
mirrors the test binary's race build setting into both real child CLIs and
records whether instrumentation was enabled. No systemd unit or host installation is involved. Preserve
all command JSON/logs/source hashes on failure; zero matched tests cannot pass.

The future integrator must assign the new path, native runners and sandbox
owner, freeze checkout/action SHAs and `contents: read`, set SmartDNS-only path
filters (`smartdns/**`, `docs/smartdns/**`, the dedicated workflow), disable
submodule recursion and parent build/release jobs, and retain evidence on
failure. Git publication/dispatch requires separate authorization. No tool,
dependency, scanner or runner installation is allowed by this contract.

## Native acceptance entry points

An already provisioned, authorized runner needs Go compatible with `go.mod`, its
cached pinned `go-sqlite3` dependency, a working native C compiler and loopback.
No script installs a tool, downloads a toolchain/dependency or calls the panel.
With `--require-native` / `-RequireNative`, admission requires all of:

- `GOOS=GOHOSTOS=linux`;
- `GOARCH=GOHOSTARCH`, either `amd64` or `arm64`;
- `CGO_ENABLED=1`; the actual test/build then checks the C toolchain.

From an authorized disposable module copy:

```sh
sh build/verify.sh --require-native
```

Or, with an existing PowerShell installation:

```powershell
pwsh -NoProfile -File build/verify.ps1 -RequireNative
```

Both select module-only test/vet/build with `-mod=readonly`, `GOWORK=off`,
`GOTOOLCHAIN=local`, `GOPROXY=off`, `GOSUMDB=off`, `GOVCS=*:off`. A missing
cache/compiler blocks a selected Linux native check, never authorizes installing
one. The Linux admission guard is intentional; it must not be relaxed to admit
Windows or a cross-target. Windows Native is not a Server Core target and does
not require a platform port. Cross-build and QEMU execution do not satisfy
Native ARM64 acceptance; that acceptance is deferred, not selected now.

The Python stdlib check `python -B build/test_verify.py` uses synthetic Go
executables to check admission before any test/vet/build. It admits matching
Linux/amd64 and Linux/arm64 and rejects CGO0, cross-OS, cross-architecture,
Windows and unsupported architectures. Its result proves the admission logic;
it is not native SQLite, process, artifact, race or CI execution evidence.

## Independent job contract within the approved platform scope

| Job | Required environment | Acceptance and evidence |
| --- | --- | --- |
| Linux/amd64 | Actual Linux amd64, CGO1/native compiler; private disposable mount/network/PID namespace, loopback only | Native verifier; SQLite/mTLS, journal/recovery, owned processes and artifact cycle; exact argv/env, per-test results, source hashes, versions and binary hashes |
| Linux/arm64 — future target | Actual Linux arm64, CGO1/native compiler; same isolation, only after resumption is authorized | NOT TESTED / DEFERRED; not a current required job; no runner/hardware procurement or amd64/QEMU substitute |
| Windows portable checks — optional development only | Existing Windows environment if a changed portable component needs it | Not a Server Core native job, supported server artifact or DNS client compatibility test; absence does not block Server Core |
| Race | Existing supported native Linux/CGO toolchain in the same disposable isolation | Scoped changed packages/cases with `-race`; explicitly identify uninstrumented child binaries |
| Security | Existing approved `govulncheck`, Semgrep and Gitleaks plus their approved local data/config | Record versions, argv, exit/results, severity/path/evidence for confirmed findings; missing executable/data/config stays BLOCKED; no auto-install or implicit `--config=auto` network fetch |

Tests exercise only private temporary SmartDNS roots. A workflow must preserve
the existing namespace wrapper contract; running those tests directly on a
shared or production runner is not this acceptance. An unavailable sandbox is
a blocker. No privileged host install, systemd manipulation, firewall, routing,
kernel modules, public listener or remote target belongs in these jobs.

Future jobs must collect JSON test output, nonzero exits and explicit SKIPs;
the two non-CGO guard tests skipped by a CGO1 build are recorded as inapplicable
guards, not executed passes. An empty selector or zero executed acceptance
tests cannot pass a native gate. Test/vet/build output and manifests must survive
a failed job. `go build` in the verifier checks compilation; a packaging job must
separately materialize both binaries in runner-temp output and record size,
SHA256 and `go version -m`. Neither job publishes a package or Release.

## Workflow dependency and ownership

| Path / resource | Required owner and handoff | Current disposition |
| --- | --- | --- |
| `.github/workflows/smartdns-check.yml` (absent) | Repository CI integrator: explicit path ownership, trigger/path-filter review, pinned action SHAs, `contents: read`, runner/isolation assignment and artifact retention | **BLOCKED**; outside this task's writable paths; not created |
| Native ARM64 runner and private namespace capability | Future CI/runtime owner only after explicit resumption; matching native compiler/cache/isolation evidence | **NOT TESTED / DEFERRED**; not a current handoff requirement; do not acquire/provision hardware or runner |
| Windows Native C toolchain and runtime port | No Server Core owner or handoff required | **OUT OF SCOPE / NOT TARGETED**; native SQLite/lifecycle Windows gaps do not block Server Core |
| Dependency/scanner cache provisioning | Runner owner: approved pre-provisioned tools, pinned cache/data and network policy | **BLOCKED** where absent; scripts never bootstrap it |
| `.github/workflows/vpn-aio-check.yml` | Existing panel/Tunnel CI owner | Read-only; root `go test ./...` does not cover this nested module; not a substitute job |
| `.github/workflows/vpn-aio-release.yml`, `vpn-aio-cache.yml`, `codeql.yml` and release/tag rules | Existing repository/release/security owners | Outside scope; unchanged; no trigger/release/tag operation |

The Release workflow's `ubuntu-24.04-arm` label is source configuration for
panel releases; it neither proves an available authorized SmartDNS runner nor
grants permission to dispatch that workflow. No existing workflow is executed.

A later CI handoff needs the exact workflow baseline/hash, a named integrator,
runner access and permission to create/enable the independent workflow. Publishing
source or triggering a remote job remains a separate action. This contract does
not authorize P0-B or changes to shared panel/Tunnel/Release files.
