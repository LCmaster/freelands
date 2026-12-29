// Package events defines transport-owned session lifecycle events
// (SessionConnected, SessionDisconnected) published by internal/network onto
// the shared app events.Bus.
//
// Invariants:
//   - SessionConnected carries AccountID and the validated character.Character
//     value snapshot selected during WebSocket handshake.
//
// Boundary: contract package — imports only internal/auth and internal/character
// among internal packages.
package events
