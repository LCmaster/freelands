// Package progression defines character disciplines, knowledge, mastery curves,
// XP/award calculations, and the progression catalog loader.
//
// Invariants:
//   - Catalog definitions loaded from data/ are immutable after startup.
//   - Pure calculation helpers remain independent of ECS or SQL state.
//
// Boundary: domain leaf package — must not import game, network, protocol,
// storage, or config.
package progression
