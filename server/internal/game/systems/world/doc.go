// Package world implements core spatial world systems: path-following
// movement, door/portal interactions, and entity respawn scheduling.
//
// Invariants:
//   - Systems operate strictly on *stage.Stage on the single simulation
//     goroutine and emit intra-stage outcomes (such as StageTransitionEvent)
//     onto s.Events for end-of-tick flushing.
//   - Movement respects Stage bounds, static colliders, and traversal seams.
//
// Boundary: must not import sibling systems (combat, npc, items),
// internal/network, internal/protocol, or internal/config.
package world
