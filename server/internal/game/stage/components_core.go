package stage

import (
	"time"

	"github.com/LCmaster/freelands/server/internal/game/ecs"
	"github.com/LCmaster/freelands/server/internal/game/spatial"
)

type EntityKind string

const (
	EntityPlayer   EntityKind = "player"
	EntityNPC      EntityKind = "npc"
	EntityCreature EntityKind = "creature"
	EntityObject   EntityKind = "object"
	EntityLocation EntityKind = "location"
	EntityItem     EntityKind = "item"
)

type IdentityComponent struct {
	Kind        EntityKind
	ArchetypeID string
	Name        string `json:"name,omitempty"`
}

func (IdentityComponent) ComponentName() string { return "identity" }

type HierarchyComponent struct {
	Parent   ecs.EntityID
	Children []ecs.EntityID
}

func (HierarchyComponent) ComponentName() string { return "hierarchy" }

type TraversalSurfaceComponent struct {
	SurfaceID int
}

func (TraversalSurfaceComponent) ComponentName() string { return "traversal_surface" }

type MovementComponent struct {
	Speed        float64            `json:"speed"`
	Path         []spatial.Vec3     `json:"path,omitempty"`
	Waypoints    []spatial.Waypoint `json:"-"`
	NextWaypoint int                `json:"next_waypoint,omitempty"`
}

func (MovementComponent) ComponentName() string { return "movement" }

type SpawnOriginComponent struct {
	Position        spatial.Vec3 `json:"position"`
	Radius          int32        `json:"radius"`
	FromSpawnSource bool         `json:"-"`
	SourceIndex     int          `json:"-"`
}

func (SpawnOriginComponent) ComponentName() string { return "spawn_origin" }

type RespawnComponent struct {
	ArchetypeID string
	SourceIndex int
	RespawnAt   time.Time
}

func (RespawnComponent) ComponentName() string { return "respawn" }
