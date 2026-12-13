// Package identity defines the SmartDNS PKI and mTLS foundation. A node identity
// is exactly one URI SAN: spiffe://smartdns/<role>/<UUID>. CommonName never grants
// identity or authority. FromCertificate only extracts identity; Verify also
// validates trust, time, certificate profile and an explicit expected identity.
//
// ServerTLS authenticates a trusted peer and restricts its role. Applications
// must separately authorize each node UUID, target and operation; a trusted CA
// or matching role is not an inventory membership or scope grant.
//
// NewCA returns an unencrypted Ed25519 root key in memory. This package does not
// persist keys, enroll nodes, rotate certificates, revoke credentials, fetch
// intermediates or implement forwarding. Roots are explicit; there is no system
// trust fallback. Issued leaves have a 1s to 24h validity interval and both TLS
// EKUs. Times are truncated to X.509 whole-second precision without backdating.
//
// Issue adds the TLS DNS SAN <UUID>.smartdns.internal. ClientTLS uses that name
// for normal chain/name verification and additionally requires the expected
// SmartDNS role and UUID. Dial addresses may be configured separately; clients
// must never disable TLS verification. The helpers do not grant application
// permissions, and callers must not weaken their verification settings.
package identity
