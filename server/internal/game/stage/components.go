package stage

import (
	"time"

	"github.com/LCmaster/freelands/server/internal/game/ecs"
	"github.com/LCmaster/freelands/server/internal/game/spatial"
	"github.com/LCmaster/freelands/server/internal/progression"
	"github.com/LCmaster/freelands/server/internal/quest"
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

type ItemComponent struct {
	Entry ItemEntry
}

func (ItemComponent) ComponentName() string { return "item" }

type LootContainerComponent struct {
	Name           string      `json:"name"`
	Items          []ItemEntry `json:"items"`
	DespawnOnEmpty bool        `json:"despawn_on_empty,omitempty"`
	ExpiresAt      time.Time   `json:"-"`
}

func (LootContainerComponent) ComponentName() string { return "loot_container" }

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

type HealthComponent struct {
	Current int32 `json:"current"`
	Maximum int32 `json:"maximum"`
}

func (HealthComponent) ComponentName() string { return "health" }
func (c HealthComponent) IsDead() bool        { return c.Current == 0 }

type StaminaComponent struct {
	Current       int32     `json:"current"`
	Maximum       int32     `json:"maximum"`
	Regen         float64   `json:"regen"`
	RegenResumeAt time.Time `json:"-"`
	RegenAccum    float64   `json:"-"`
}

func (StaminaComponent) ComponentName() string { return "stamina" }

type FocusComponent struct {
	Current    int32   `json:"current"`
	Maximum    int32   `json:"maximum"`
	Regen      float64 `json:"regen"`
	RegenAccum float64 `json:"-"`
}

func (FocusComponent) ComponentName() string { return "focus" }

type AttributesComponent struct {
	Vigor     int32 `json:"vigor"`
	Might     int32 `json:"might"`
	Quickness int32 `json:"quickness"`
	Acuity    int32 `json:"acuity"`
	Resolve   int32 `json:"resolve"`
}

func (AttributesComponent) ComponentName() string { return "attributes" }

type DisciplinesComponent struct {
	Disciplines progression.Disciplines `json:"disciplines"`
}

func (DisciplinesComponent) ComponentName() string { return "disciplines" }

type ProgressionComponent struct {
	State progression.CharacterState
}

func (ProgressionComponent) ComponentName() string { return "progression" }

type QuestComponent struct {
	State quest.CharacterState
}

func (QuestComponent) ComponentName() string { return "quests" }

type ContemplationComponent struct {
	Radius float64 `json:"radius"`
}

func (ContemplationComponent) ComponentName() string { return "contemplation" }

type DeathComponent struct {
	KilledBy         ecs.EntityID
	RespawnAt        time.Time
	RespawnStage     StageID
	SpawnPoint       SpawnPointID
	RespawnRequested bool
}

func (DeathComponent) ComponentName() string { return "death" }

type InteractableComponent struct {
	Action string  `json:"action"`
	Label  string  `json:"label"`
	Range  float64 `json:"range"`
}

func (InteractableComponent) ComponentName() string { return "interactable" }

type DoorComponent struct {
	IsOpen     bool   `json:"is_open"`
	OpenLabel  string `json:"open_label,omitempty"`
	CloseLabel string `json:"close_label,omitempty"`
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
	Locked        bool   `json:"locked"`
	KeyID         string `json:"key_id,omitempty"`
	LockedMessage string `json:"locked_message,omitempty"`
}

func (LockComponent) ComponentName() string { return "lock" }

type PortalComponent struct {
	TargetStageID StageID      `json:"target_stage_id"`
	TargetSpawn   SpawnPointID `json:"target_spawn,omitempty"`
}

func (PortalComponent) ComponentName() string { return "portal" }

type DialogueComponent struct {
	DialogueID string `json:"dialogue_id"`
}

func (DialogueComponent) ComponentName() string { return "dialogue" }

const (
	AIBehaviorFlee       = "flee"
	AIBehaviorPassive    = "passive"
	AIBehaviorDefensive  = "defensive"
	AIBehaviorAggressive = "aggressive"
)

const (
	AIStateIdle     = "idle"
	AIStateWander   = "wander"
	AIStateFlee     = "flee"
	AIStateApproach = "approach"
	AIStateCombat   = "combat"
	AIStateReturn   = "return"
)

type AIBehaviorComponent struct {
	Behavior       string  `json:"behavior"`
	DetectionRange float64 `json:"detection_range,omitempty"`
	LeashRange     float64 `json:"leash_range,omitempty"`
}

func (AIBehaviorComponent) ComponentName() string { return "ai_behavior" }

type AIStateComponent struct {
	State         string        `json:"state"`
	StateSince    time.Time     `json:"since,omitempty"`
	StateDuration time.Duration `json:"duration,omitempty"`
}

func (AIStateComponent) ComponentName() string { return "ai_state" }

type AttackableComponent struct{}

func (AttackableComponent) ComponentName() string { return "attackable" }

type AttackComponent struct {
	Cooldown           time.Duration
	ChaseRadius        int32
	LastAttackPosition spatial.Vec3
	Range              float64
	Damage             float64
	ArmorPenetration   float64
	WeaponDiscipline   progression.DisciplineID
}

func (AttackComponent) ComponentName() string { return "attack" }

type AttackCooldownComponent struct {
	LastAttackedAt time.Time
}

func (AttackCooldownComponent) ComponentName() string { return "attack_cooldown" }

type ConsumableCooldownComponent struct {
	ReadyAt time.Time
}

func (ConsumableCooldownComponent) ComponentName() string { return "consumable_cooldown" }

type AttackStatsComponent struct {
	Damage   float64  `json:"damage,omitempty"`
	Range    float64  `json:"range,omitempty"`
	Cooldown Duration `json:"cooldown,omitempty"`
}

func (AttackStatsComponent) ComponentName() string { return "attack_stats" }

type TargetComponent struct {
	TargetID ecs.EntityID
}

func (TargetComponent) ComponentName() string { return "target" }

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

const (
	NPCRoutinePatrol     = "patrol"
	NPCRoutinePOIRoam    = "poi_roam"
	NPCRoutineLocalShift = "local_shift"
	NPCRoutineAnchored   = "anchored"
)

const (
	NPCStateIdle   = "idle"
	NPCStateMoving = "moving"
	NPCStateDwell  = "dwell"
	NPCStatePaused = "paused"
)

type NPCRoutineComponent struct {
	Mode        string   `json:"mode"`
	RouteID     string   `json:"route_id,omitempty"`
	AllowedTags []string `json:"allowed_tags,omitempty"`
	HomeRadius  float64  `json:"home_radius,omitempty"`
	DwellMin    Duration `json:"dwell_min,omitempty"`
	DwellMax    Duration `json:"dwell_max,omitempty"`
	PauseGrace  Duration `json:"pause_grace,omitempty"`

	HomeCaptured    bool         `json:"-"`
	HomePosition    spatial.Vec3 `json:"-"`
	HomeRotation    spatial.Quat `json:"-"`
	State           string       `json:"-"`
	StateUntil      time.Time    `json:"-"`
	RouteIndex      int          `json:"-"`
	RouteDir        int          `json:"-"`
	CurrentPOI      string       `json:"-"`
	LastPOI         string       `json:"-"`
	TargetPos       spatial.Vec3 `json:"-"`
	TargetFacing    *float64     `json:"-"`
	RetryAfter      time.Time    `json:"-"`
	LastProgressPos spatial.Vec3 `json:"-"`
	LastProgressAt  time.Time    `json:"-"`
	ResumeState     string       `json:"-"`
}

func (NPCRoutineComponent) ComponentName() string { return "npc_routine" }

type NPCInteractionLockComponent struct {
	DialogueLocks map[ecs.EntityID]int
	TimedLocks    map[ecs.EntityID]time.Time
	LastSpeaker   ecs.EntityID
	PausedUntil   time.Time
}

func (NPCInteractionLockComponent) ComponentName() string { return "npc_interaction_lock" }

func (l *NPCInteractionLockComponent) HasActiveLocks(now time.Time) bool {
	if l == nil {
		return false
	}
	for _, count := range l.DialogueLocks {
		if count > 0 {
			return true
		}
	}
	for _, exp := range l.TimedLocks {
		if now.Before(exp) {
			return true
		}
	}
	return false
}

func (l *NPCInteractionLockComponent) ActiveSpeaker(now time.Time) (ecs.EntityID, bool) {
	if l == nil {
		return ecs.EntityID{}, false
	}
	if l.LastSpeaker != (ecs.EntityID{}) {
		if l.DialogueLocks[l.LastSpeaker] > 0 {
			return l.LastSpeaker, true
		}
		if exp, ok := l.TimedLocks[l.LastSpeaker]; ok && now.Before(exp) {
			return l.LastSpeaker, true
		}
	}
	for id, count := range l.DialogueLocks {
		if count > 0 {
			return id, true
		}
	}
	for id, exp := range l.TimedLocks {
		if now.Before(exp) {
			return id, true
		}
	}
	return ecs.EntityID{}, false
}
