package game

import "github.com/LCmaster/freelands/server/internal/ecs"

type IdentityComponent struct {
	Kind        EntityKind
	ArchetypeID string
}

func (IdentityComponent) ComponentName() string { return "identity" }

type HierarchyComponent struct {
	Parent   ecs.EntityID
	Children []ecs.EntityID
}

func (HierarchyComponent) ComponentName() string { return "hierarchy" }

type MovementComponent struct {
	Speed        float64
	Path         []Vec3
	NextWaypoint int
}

func (MovementComponent) ComponentName() string { return "movement" }

type HealthComponent struct {
	Current int
	Maximum int
}

func (HealthComponent) ComponentName() string { return "health" }

type InteractableComponent struct {
	Action string
	Label  string
	Range  float64
}

func (InteractableComponent) ComponentName() string { return "interactable" }

type DoorComponent struct {
	IsOpen     bool
	OpenLabel  string
	CloseLabel string
}

func (DoorComponent) ComponentName() string { return "door" }

func (d *DoorComponent) ResolveOpenLabel() string {
	if d.OpenLabel != "" {
		return d.OpenLabel
	}
	return "Open Door"
}

func (d *DoorComponent) ResolveCloseLabel() string {
	if d.CloseLabel != "" {
		return d.CloseLabel
	}
	return "Close Door"
}

type LockComponent struct {
	Locked        bool
	KeyID         string
	LockedMessage string
}

func (LockComponent) ComponentName() string { return "lock" }

type PortalComponent struct {
	TargetStageID StageID
	TargetSpawn   SpawnPointID
}

func (PortalComponent) ComponentName() string { return "portal" }

type DialogueComponent struct {
	Greeting string
}

func (DialogueComponent) ComponentName() string { return "dialogue" }
