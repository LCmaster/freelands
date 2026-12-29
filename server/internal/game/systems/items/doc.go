// Package items implements item pickup, loot drops, and consumable usage
// systems operating on stage entities.
//
// Invariants:
//   - Systems operate strictly on *stage.Stage on the single simulation
//     goroutine and emit intra-stage outcomes onto s.Events.
//
// Boundary: must not import sibling systems (world, combat, npc),
// internal/network, internal/protocol, or internal/config.
package items
