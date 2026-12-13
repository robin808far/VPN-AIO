# SmartDNS peer identity v1 — P0-A

P0-A has no public peer enrollment listener, DNS resolver, HTTP/2 CONNECT carrier,
lease issuer, origin dialer or packet forwarding. These capabilities are disabled.

Each process owns an independent UUID and role (`controller`, `relay`, `exit`).
Its leaf certificate contains exactly one URI SAN:
`spiffe://smartdns/<role>/<UUID>`. The issuer uses Ed25519, random serials,
client/server EKU, and a maximum 24-hour leaf lifetime. The TLS server identity
DNS SAN is `<UUID>.smartdns.internal`. TLS 1.3, a valid chain, server name,
expected peer UUID and role are mandatory; CommonName is not authority.

P0-A management listeners bind only explicit loopback addresses on unprivileged
ports. Clients are pre-enrolled offline. The local enrollment service has durable
single-use grants; it has no public enrollment endpoint. Every daemon management
request rechecks chain validity, controller role/UUID allowlist and its current
SQLite credential row. A retained row must be unrevoked and match the complete
leaf certificate and public-key digest. An exact confirmed absent-row result
permits an offline bootstrap peer after the chain and allowlist checks. Database
errors deny admission; they never select bootstrap fallback.

Local rotation uses a compare-and-swap on the current key digest, requires a new
key and preserves role/UUID and revoked tombstones. The explicitly authorized
local caller must verify the replacement issuer and key possession; this is not
a remote enrollment/rotation API. Admission linearizes at the credential read:
an already admitted request may finish during concurrent revoke/rotation, but
requests admitted after commit reject the old certificate, even over keep-alive.
Updating the UUID allowlist or root CA takes a process restart; hot root rotation,
root revocation and externally anchored epoch fencing remain unavailable.
Certificates from the right CA with an unlisted UUID do not gain API access.

Future `/peer/v1/enroll`, `/snapshots`, `/leases`, `/receipts`, `/usage`, `/resolve`
and CONNECT require their own versioned protocol, replay/fencing tests and secure
authorization. The current management API must not forward these paths.
