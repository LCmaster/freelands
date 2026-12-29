// Package npc implements NPC dialogue sessions, quest acceptance and turn-in,
// merchant trading, and scheduled NPC movement routines.
//
// Invariants:
//   - Systems operate strictly on *stage.Stage on the single simulation
//     goroutine and emit intra-stage outcomes onto s.Events.
//   - Active dialogues pause NPC patrol/routine movement until closed.
//
// Boundary: may import internal/game/systems/world only among sibling systems;
// must not import combat, items, internal/network, internal/protocol, or
// internal/config.
package npc
