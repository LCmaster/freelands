package stage

import (
	"time"

	"github.com/LCmaster/freelands/server/internal/game/ecs"
	"github.com/LCmaster/freelands/server/internal/game/spatial"
)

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
