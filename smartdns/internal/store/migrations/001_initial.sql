CREATE TABLE schema_migrations (
    version INTEGER PRIMARY KEY,
    checksum TEXT NOT NULL
);
CREATE TABLE recovery_gate (
    singleton INTEGER PRIMARY KEY CHECK(singleton = 1),
    disabled INTEGER NOT NULL CHECK(disabled IN (0,1))
);
INSERT INTO recovery_gate VALUES(1,0);
CREATE TABLE identity_scope (
    singleton INTEGER PRIMARY KEY CHECK(singleton = 1),
    node_id TEXT NOT NULL,
    role TEXT NOT NULL CHECK(role IN ('controller','relay','exit'))
);
CREATE TABLE nodes (
    id TEXT PRIMARY KEY,
    role TEXT NOT NULL CHECK(role IN ('relay','exit')),
    name TEXT NOT NULL,
    endpoint TEXT NOT NULL,
    trust_ref TEXT NOT NULL,
    revision INTEGER NOT NULL CHECK(revision BETWEEN 1 AND 9007199254740991)
);
CREATE TABLE desired_config (
    singleton INTEGER PRIMARY KEY CHECK(singleton = 1),
    schema_version INTEGER NOT NULL CHECK(schema_version = 1),
    revision INTEGER NOT NULL CHECK(revision BETWEEN 1 AND 9007199254740991),
    maintenance INTEGER NOT NULL CHECK(maintenance IN (0,1))
);
INSERT INTO desired_config VALUES(1,1,1,1);
CREATE TABLE operations (
    id TEXT PRIMARY KEY,
    actor TEXT NOT NULL,
    idempotency_key TEXT NOT NULL,
    target_id TEXT NOT NULL,
    state TEXT NOT NULL CHECK(state IN ('queued','running','succeeded','failed','unknown')),
    document BLOB NOT NULL,
    UNIQUE(actor,idempotency_key)
);
CREATE UNIQUE INDEX one_active_target ON operations(target_id) WHERE state IN ('queued','running','unknown');
CREATE TABLE enrollment_grants (
    token_hash TEXT PRIMARY KEY,
    node_id TEXT NOT NULL,
    role TEXT NOT NULL CHECK(role IN ('controller','relay','exit')),
    expires_at INTEGER NOT NULL,
    consumed INTEGER NOT NULL CHECK(consumed IN (0,1))
);
CREATE TABLE enrolled_identities (
    node_id TEXT PRIMARY KEY,
    role TEXT NOT NULL CHECK(role IN ('controller','relay','exit')),
    public_key_hash TEXT NOT NULL,
    certificate BLOB NOT NULL,
    revoked INTEGER NOT NULL CHECK(revoked IN (0,1))
);
PRAGMA user_version=1;
