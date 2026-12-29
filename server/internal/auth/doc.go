// Package auth provides transport-free account registration, password hashing,
// and Bearer session token management.
//
// Invariants:
//   - Accounts and tokens are accessed through Store interfaces so storage
//     backends (SQLite, in-memory) remain swappable.
//   - Plaintext passwords and raw session tokens are never stored; callers
//     receive opaque tokens only at issue time.
//
// Boundary: domain leaf package — must not import game, network, protocol,
// storage, or config.
package auth
