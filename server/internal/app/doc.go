// Package app coordinates server module startup, fatal-error handling, and
// ordered shutdown.
//
// Invariants:
//   - Starts Game before Network so world data is loaded before accepting clients.
//   - Stops Network first, verifies quiescence before choosing graceful Game.Stop
//     versus Game.EmergencyStop, and closes the shared events.Bus strictly last.
//   - Splits ShutdownTimeout between Network and Game so a stalled listener
//     cannot exhaust the Game shutdown budget.
//
// Boundary: coordinates internal/events, internal/network, and internal/game
// without importing internal/config.
package app
