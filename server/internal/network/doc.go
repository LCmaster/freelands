// Package network hosts the HTTP REST endpoints, WebSocket upgrade and
// authentication handshake gate, active client hub, stage asset serving, and
// the protocol-to-domain adapter layer.
//
// Invariants:
//   - internal/protocol wire JSON is isolated inside adapter.go and
//     adapter_*.go; Game never imports protocol.
//   - Synchronous calls to auth and character services use narrow consumer
//     interfaces; runtime gameplay messages flow across events.Bus.
//   - Stop tracks HTTP shutdown, WebSocket handler quiescence, and bus
//     unsubscription before reporting IsQuiescent() == true to App.
//   - Never hold wsHandler.mu while waiting on its WaitGroup.
//
// Boundary: communicates with internal/game strictly via internal/game/events;
// must not import internal/game, stage, systems, ecs, spatial, storage, or
// config.
package network
