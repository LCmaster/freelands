package game

import "github.com/google/uuid"

type EntityID = uuid.UUID
type EntityKind string

const (
	EntityPlayer   EntityKind = "player"
	EntityNPC      EntityKind = "npc"
	EntityCreature EntityKind = "creature"
	EntityObject   EntityKind = "object"
	EntityLocation EntityKind = "location"
)

type MovementComponent struct {
	Speed        float64
	Destination  Vec3
	Path         []Vec3
	NextWaypoint int
}

type HealthComponent struct {
	Current int
	Maximum int
}

type EntityComponents struct {
	Movement *MovementComponent
	Health   *HealthComponent
}

type Entity struct {
	ID          EntityID
	Kind        EntityKind
	ArchetypeID string

	Transform Transform

	Parent   EntityID
	Children []EntityID

	Components EntityComponents
}
