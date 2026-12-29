// Package ecs provides a pure, single-threaded, generic Entity Component
// System store and query builder.
//
// Invariants:
//   - Zero internal locks: each Stage owns an isolated Store mutated only by the
//     simulation goroutine.
//   - Components are stored in typed componentPool[T] maps keyed by EntityID.
//
// Boundary: zero-dependency foundation package — must not import any other
// internal package.
package ecs
