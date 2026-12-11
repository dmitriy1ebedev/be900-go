package be900

// The public module is deliberately small: it speaks the BE900 protocol and
// nothing else. Session locking for a shared host, credentials at rest,
// snapshots, plans, transactions and rollback belong to the embedding
// application (Lane), which supplies a Guard and stores secrets itself.
