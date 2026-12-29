// Package stage owns per-stage world state, ECS component definitions, the
// tick-deferred stage.EventBus, player/entity lifecycle helpers, and JSON/GLB
// data loaders.
//
// Invariants:
//   - Each Stage owns an isolated ecs.Store, spatial collision/traversal/navgrid
//     state, and player/entity maps mutated only on the Game simulation loop.
//   - stage.EventBus registrations are sealed before ticks begin and emitted
//     events flush deterministically in waves at the end of each tick.
//   - JSON loaders use strict unknown-field rejection and validate references,
//     spawn points, POIs, patrol routes, and parent hierarchies.
//
// Boundary: must not import internal/game/systems, internal/game/events,
// internal/network, internal/protocol, or internal/config.
package stage
