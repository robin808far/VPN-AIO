# SmartDNS P0-A final scanners and CI Implementation Plan

> **For agentic workers:** Use `executing-plans` for these coupled source, scanner and exact-commit gates. Parent owns integration and root `PROGRESS.md`; reviews are read-only.

**Goal:** Execute all three required scanners and independent GitHub CI against the final SmartDNS commit, retaining redacted reports and verified hashes.

**Architecture:** Keep the nested `smartdns/` module independent. Fetch pinned tools/dependencies into temporary paths, run native acceptance offline inside private Linux mount/network/PID namespaces, and scan the complete SmartDNS boundary with local pinned rules. Bind reports to a complete source manifest and the checked-out commit.

**Tech Stack:** Go minimum1.26.2, qualified compiler1.27.5, stdlib HTTP/SQL, sqlite3v1.14.42, Python3.12, GitHub Actions ubuntu-latest/amd64.

**Spec:** User authorization2026-12-13; `docs/smartdns/architecture.md`, `docs/smartdns/p0-plan.md`, `smartdns/build/ci-contract.md`.

## Global Constraints

- `GOWORK=off`, `CGO_ENABLED=1`, real SQLite; no Windows Native or ARM64 execution.
- Only new workflow `.github/workflows/smartdns-ci.yml`; all existing workflows unchanged.
- Commit/push only `ci/smartdns-p0a-final`; no force, merge, tag, release or deploy.
- No P0-B, DNS P1, Tunnel, panel or Production changes; pre-Wait PID remains supplemental NOT RUN.
- Preserve historical manifests/evidence and all pre-existing files; no real secret in logs/artifacts/commit.

## Review Focus

- A green job with a missing scanner report must fail the report validation gate.
- Empty test selection or a skipped native SQLite case must fail acceptance.
- Checkout SHA and every included source byte must match retained provenance before and after checks.
- Dependency/network preparation stays outside the private native execution namespaces.
- Scan failures and redacted findings survive job failure; unresolved findings never become PASS.

### Task1: Protect and scan the complete source

**Files:** Existing `smartdns/**`, `docs/smartdns/**`; temporary backup/tools/reports outside Git.

- [x] Verify expected design branch/HEAD, empty index, source manifest and byte backup.
- [ ] Fetch pinned govulncheck, Semgrep and Gitleaks with checksums or module sum validation; record versions/argv.
- [ ] Scan complete source/config/dependencies. Triage each hit; fix only confirmed issues with relevant regression tests, then rerun all scanners on final source.

### Task2: Independent workflow and native evidence

**Files:** New `.github/workflows/smartdns-ci.yml`, `smartdns/build/ci/`; update `smartdns/build/ci-contract.md`.

**Interfaces:** Pinned temporary tool bootstrap; native wrapper consumes only nested module and cached dependencies; reports contain commands/exits, source manifest, versions, native environment and test outcomes.

- [ ] Add pinned tools/rules provenance, isolated native runner and strict result verification.
- [ ] Add independent push/dispatch/PR workflow with read-only token, SHA-pinned actions and artifact retention on failure.
- [ ] Run the actual helpers on Linux/amd64 before publication; review security and correctness of final workflow/source scope.

### Task3: Publish authorized branch and verify exact SHA

**Files:** Exact SmartDNS source/design/test/config and workflow allowlist only; local root progress is not staged.

- [ ] Check branch absence/head again, source hashes, exact staged file list/diff and secret scanner before commit/push.
- [ ] Commit and push `ci/smartdns-p0a-final` without force.
- [ ] Inspect every job/step for that SHA, download reports, verify scanner/native results and artifact hashes.
- [ ] Report actual gates and source/manifest/commit/run hashes; propose PASS_SCOPED only when all mandatory gates pass.
