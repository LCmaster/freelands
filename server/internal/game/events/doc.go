// Package events defines pure gameplay domain request and outcome event
// contracts shared between internal/game and internal/network.
//
// Invariants:
//   - Requests carry an opaque CorrelationID string decoupled from wire JSON.
//   - Broadcast facts carry explicit Recipients slices computed by game.
//   - Contains no wire DTOs, ECS pointers, or transport concerns.
//
// Boundary: zero-dependency contract package — must not import any other
// internal package.
package events
