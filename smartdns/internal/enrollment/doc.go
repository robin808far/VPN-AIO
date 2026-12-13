// Package enrollment defines the SmartDNS enrollment core contract. A trusted
// operator grants an exact node UUID and role with a random, single-use token
// valid for at most 15 minutes. Only its lowercase hexadecimal SHA-256 digest is
// stored. Hashes cover the canonical token string; public-key hashes cover the
// canonical PKIX/SPKI DER. Tokens and private keys must never be logged.
//
// Enroll accepts a bounded, single signed CSR as proof of key possession. CSR
// CommonName, SANs and requested extensions never select identity or privileges;
// identity.Issue signs only the grant's node UUID and role. Leaf validity is
// 24 hours within the CA validity interval. Trusted time is supplied by the
// caller, without a local wall-clock fallback or expiry grace period.
//
// Signing happens before Registry.CommitEnrollment, but the leaf is returned
// only on durable commit success. Production requires a SQLite registry that
// atomically verifies the persisted token hash, unconsumed state, UUID, role and
// expiry, consumes the token and inserts the enrolled node with its key hash and
// certificate. It must roll back every write on failure, reject duplicate nodes
// and replays, honor cancellation, and report success only after durable commit.
// The in-memory fake in tests is not a production persistence substitute.
//
// This package implements no HTTP bootstrap or endpoint, token delivery, grant
// persistence, authorization policy, rate limiting, certificate renewal or
// revocation. Integration must authenticate and authorize grant creation, load
// grants and time from trusted sources, protect the CA key, and provide secure
// token delivery and a correct durable Registry before exposing enrollment.
package enrollment
