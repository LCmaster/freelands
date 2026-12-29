// Package dialogue defines data-driven NPC dialogue trees, conditions,
// entry rules, and the loader for data/dialogues/*.json.
//
// Invariants:
//   - Dialogue catalogs are immutable once loaded at startup.
//   - Quest state evaluation is injected through the QuestEvaluator interface to
//     avoid coupling dialogue definitions to runtime quest storage.
//
// Boundary: domain leaf package — must not import game, network, protocol,
// storage, or config.
package dialogue
