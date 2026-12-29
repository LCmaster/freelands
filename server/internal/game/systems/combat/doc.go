// Package combat implements melee/weapon attacks, damage resolution,
// techniques, resource regeneration, and hostile creature AI.
//
// Invariants:
//   - Systems operate strictly on *stage.Stage on the single simulation
//     goroutine and emit intra-stage outcomes onto s.Events.
//
// Boundary: must not import sibling systems (world, npc, items),
// internal/network, internal/protocol, or internal/config.
package combat
