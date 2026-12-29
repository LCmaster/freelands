// Package character owns persistent, account-owned Character domain records,
// validation rules, and repository/service abstractions.
//
// Invariants:
//   - Character identity (CharacterID) is distinct from ephemeral per-stage ECS
//     entity IDs; Game receives immutable Character value snapshots at connect.
//   - Storage backends implement Repository without leaking SQL into domain logic.
//
// Boundary: domain leaf package — must not import game, network, protocol,
// storage, or config.
package character
