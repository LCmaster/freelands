// Package logger wraps Go's log/slog with typed structured fields, module
// tagging, and explicit Options injection.
//
// Invariants:
//   - Loggers are constructed explicitly via Options and passed via DI rather
//     than mutating package-global state.
//
// Boundary: domain leaf package — must not import game, network, protocol,
// storage, or config.
package logger
