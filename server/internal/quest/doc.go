// Package quest defines data-driven quest definitions, objective types,
// rewards, runtime quest state transitions, and the loader for
// data/quests/*.json.
//
// Invariants:
//   - Quest definitions are immutable once loaded at startup.
//   - Status validation uses IsValidStatus to keep state persisted in storage
//     and used in systems/npc consistent.
//
// Boundary: domain leaf package — must not import game, network, protocol,
// storage, or config.
package quest
