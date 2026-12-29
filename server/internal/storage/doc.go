// Package storage implements embedded SQL migrations, pluggable SQL dialect
// support (SQLite), and persistent repositories for accounts, tokens,
// characters, items, quests, and progression.
//
// Invariants:
//   - SQLite runs in WAL mode with MaxOpenConns(1) to serialize writes safely.
//   - Embedded migrations under migrations/ run in order during database open.
//
// Boundary: implements store/repository interfaces defined by domain leaf
// packages; must not be imported by internal/game, internal/network, or domain
// leaf packages.
package storage
