// Package game owns the authoritative fixed-rate simulation loop, bounded
// FIFO gameInbox, player session registry, action routing, and snapshot
// publishing.
//
// Invariants:
//   - All stage, ECS, and session mutations happen on the single Game.Run
//     goroutine (or shutdown finalizer after Run exits).
//   - Game fields are grouped into catalogs, stores, sys, and rt sub-structs.
//   - On unrecoverable lifecycle overflow, Game enters faulted mode without
//     closing gameInbox so App can drain Network before finalizing shutdown.
//
// Boundary: consumes transport lifecycle strictly via internal/network/events;
// must not import internal/network, internal/protocol, internal/auth,
// internal/storage, or internal/config.
package game
