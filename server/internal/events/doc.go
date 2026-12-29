// Package events provides a lightweight, synchronous, type-keyed in-process
// publish/subscribe bus used to decouple top-level server modules.
//
// Invariants:
//   - Handlers are snapshotted under RLock and invoked outside any lock so
//     nested Publish and unsubscribe calls cannot deadlock.
//   - Returned unsubscribe closures are idempotent (guarded by sync.Once).
//   - Because handlers run outside the lock, consumers that own goroutines (such
//     as Game) must guard concurrent enqueue versus shutdown in their own mutex.
//
// Boundary: stdlib-only foundation package — must not import any other internal
// package.
package events
