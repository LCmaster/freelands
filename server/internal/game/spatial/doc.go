// Package spatial provides 3D math primitives, stage bounds, static collision
// geometry, multi-tier traversal surfaces, and navigation-grid pathfinding.
//
// Invariants:
//   - Coordinates use right-handed Y-up meters matching exported GLB assets.
//   - Collision and traversal representations stay separate and are loaded from
//     their respective GLB files (collision.glb, traversal.glb).
//   - NavGrid derives walkable paths from explicit traversal seams and static
//     colliders.
//
// Boundary: depends only on internal/game/ecs among internal packages.
package spatial
