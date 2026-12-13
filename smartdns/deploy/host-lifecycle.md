# Independent host lifecycle adapter v1

This adapter is an additive management-only interface inside the standalone Go
module. It owns the existing ProcessManager and canonical Broker; it does not
adopt PIDs or systemd processes. There is no automatic boot installation,
detached start, effect replay, DNS health, panel wiring or privileged host setup.

Start the owner explicitly in the foreground, using an existing native Linux
CGO build and a preprovisioned private inventory:

```text
smartdnsctl host serve --file /absolute/private-scope/host.json
smartdnsctl host start --file /absolute/private-scope/host.json --target UUID --request-id REQUEST_UUID
smartdnsctl host status --file /absolute/private-scope/host.json --target UUID
smartdnsctl host health --file /absolute/private-scope/host.json --target UUID
smartdnsctl host restart --file /absolute/private-scope/host.json --target UUID --request-id REQUEST_UUID
smartdnsctl host stop --file /absolute/private-scope/host.json --target UUID --request-id REQUEST_UUID
```

These are contract examples, not installation commands. UUIDs must be actual
v1-v5 UUIDs from the immutable inventory. Generate a new request UUID for a new
intent; reuse the exact UUID only to query/repeat the same intent without replay.
There is no automatic retry. Requests contain no PID, argv, environment, unit,
arbitrary URL or executable path.

## Inventory

The exact exported JSON contract is `lifecycle.HostInventory`. Format1 contains
`format`, `scopeRoot`, `journalDir`, `executable`, `executableSHA256`,
`credentials` (`certFile`, `keyFile`, `caFile`) and `targets`, an array of exactly
one object with `id`, `role`, `bootstrapFile`. `role` is controller/relay/exit.
Optional `artifact` is the exact existing active ArtifactReceipt, required for a
staged artifact; its previous validation/pin/version checks are preserved.
Optional `startTimeoutMS`, `stopTimeoutMS`, `killTimeoutMS` use the existing
ProcessManager defaults5s/5s/2s and maximum30s/10s/5s. Zero means default.

All paths are absolute and clean. Inventory must be a0600 regular file owned by
the effective UID within `scopeRoot`, which must be private0700 and contain no
symlink components. Inventory is bounded at64KiB, strict JSON, without duplicate,
unknown or case-aliased fields. No key contents belong in it. Readiness files,
bootstrap and runtime state follow existing ProcessManager private-path checks.
Executable bytes require the explicit trusted SHA256; no downloads occur.

`journalDir` must be exactly `scopeRoot/journal`, independent from the runtime
state. Socket is exactly `scopeRoot/.smartdns-host.sock`; the full Unix path must
fit107 bytes. Changing inventory requires shutting down the previous owner;
requests/responses bind its canonical digest. CLI status and stop can still
contact that owner after readiness files or executable are removed.

## Ownership, errors and shutdown

Only the effective UID can connect, verified with Linux `SO_PEERCRED` at both
ends and private directory/socket modes. That OS account is the trust boundary;
this does not defend against hostile code already running with the same UID.
No credential/token is sent over IPC. Only eight connections are admitted at
once; headers, body and lifetime are bounded. Redirects/proxy fallback are off.

The manager holds its existing lifetime scope lock even when stopped. Only its
retained child handles can receive signals. Persisted or forged PID files are
never read; stale PID metadata/PID reuse therefore cannot select a new victim.
Forced real PID-number reuse qualification is a separate test and must not be
inferred from observing different PIDs. A stale socket can be reclaimed only by
an exclusive scope owner after same-owned socket/inode checks and ECONNREFUSED;
a live unrelated socket is retained. Cleanup removes only the same socket inode.

Every mutation goes through the existing journal before effects. JSON includes
the actual operation ID/state and current observed child state. Only `succeeded`
can produce mutation exit0; timeout/error/ambiguous execution remains `unknown`
and exit1, even if cleanup stopped the child. Errors are fixed codes, never raw
paths, credentials, process output or SQL. The journal keeps the existing target
fence; a later mutation cannot silently clear it or select a different journal.
Manual reconciliation/clear-fence tooling remains unavailable. Status/health
cannot mutate the journal, reconcile, recover, replay, spawn, or guess stopped
when the owner is unavailable. Explicit `serve` alone bootstraps/recover-pending
to unknown under the existing exclusive journal ownership.

`host status` exit0 means a valid observation, including stopped. `host health`
exit0 requires running/management ready; data health remains `not_available`.
Invalid invocation exits2; unsupported platform/native mode exits3; unavailable
owner or unconfirmed mutation exits1. The original remote `smartdnsctl status`
and local `smartdnsctl health` retain their existing contracts.

SIGTERM/interrupt closes admission, cancels active work, waits for finalization,
then drains/kills/Waits only owned children and closes the broker journal.
SIGKILL relies on the unchanged Linux ProcessManager `Pdeathsig=SIGKILL`; the
next explicit owner starts with no adopted or automatically started child.
It never converts crash ambiguity to successful execution. A deadline cannot
grant early release of live ownership. systemd unit installation, service users,
artifact installation/update/uninstall, boot restart policy and panel/installer
composition require their separate owners and qualification; P0-B is excluded.
