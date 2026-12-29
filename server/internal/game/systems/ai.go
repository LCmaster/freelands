package systems

import (
	"math"
	"math/rand/v2"
	"time"

	"github.com/LCmaster/freelands/server/internal/game/ecs"
	"github.com/LCmaster/freelands/server/internal/game/spatial"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/google/uuid"
)

const (
	defaultFleeDistance  = 10.0
	returnArrivalEpsilon = 0.05
)

var movingAIQuery = ecs.NewQuery(
	ecs.Comp[stage.AIBehaviorComponent](),
	ecs.Comp[stage.AIStateComponent](),
	ecs.Comp[stage.MovementComponent](),
).Without(
	ecs.Comp[stage.DeathComponent](),
)

var aggroTargetQuery = ecs.NewQuery(
	ecs.Comp[stage.IdentityComponent](),
	ecs.Comp[spatial.Transform](),
	ecs.Comp[stage.AttackableComponent](),
).Without(
	ecs.Comp[stage.DeathComponent](),
)

type AI struct {
	attack *Attack
}

func NewAI(attack *Attack) *AI {
	return &AI{attack: attack}
}

func (ai *AI) Name() string {
	return "ai"
}

func (ai *AI) OnDamaged(s *stage.Stage, evt stage.EntityDamagedEvent) {
	if s == nil || s.ECS == nil {
		return
	}
	if evt.SourceID == uuid.Nil || evt.SourceID == evt.EntityID {
		return
	}
	if ecs.Has[stage.DeathComponent](s.ECS, evt.EntityID) {
		return
	}

	behaviorCmp, hasBehavior := ecs.Get[stage.AIBehaviorComponent](s.ECS, evt.EntityID)
	stateCmp, hasState := ecs.Get[stage.AIStateComponent](s.ECS, evt.EntityID)
	if !hasBehavior || !hasState {
		return
	}

	switch behaviorCmp.Behavior {
	case stage.AIBehaviorDefensive, stage.AIBehaviorAggressive:
		if ai.attack == nil {
			return
		}
		if stateCmp.State == stage.AIStateCombat || ecs.Has[stage.AttackComponent](s.ECS, evt.EntityID) {
			return
		}
		if behaviorCmp.Behavior == stage.AIBehaviorAggressive {
			if stateCmp.State == stage.AIStateReturn {
				return
			}
			if !ai.isWithinLeash(s, evt.EntityID, evt.SourceID, behaviorCmp.LeashRange) {
				return
			}
		}
		ai.engageTarget(s, evt.EntityID, evt.SourceID, stateCmp)

	case stage.AIBehaviorFlee:
		moveCmp, hasMove := ecs.Get[stage.MovementComponent](s.ECS, evt.EntityID)
		creatureTr, hasTr := ecs.Get[spatial.Transform](s.ECS, evt.EntityID)
		if !hasMove || moveCmp.Speed <= 0 || !hasTr {
			return
		}
		sourcePos := creatureTr.Position
		if sourceTr, ok := ecs.Get[spatial.Transform](s.ECS, evt.SourceID); ok {
			sourcePos = sourceTr.Position
		}
		dest := fleeDestination(s, creatureTr.Position, sourcePos, defaultFleeDistance)
		assignMovePath(s, evt.EntityID, moveCmp, creatureTr.Position, dest)
		stateCmp.State = stage.AIStateFlee
		stateCmp.StateSince = time.Now()
		stateCmp.StateDuration = 0
	}
}

func fleeDestination(s *stage.Stage, creaturePos, threatPos spatial.Vec3, distance float64) spatial.Vec3 {
	dx := creaturePos.X - threatPos.X
	dz := creaturePos.Z - threatPos.Z

	var baseAngle float64
	if math.Hypot(dx, dz) < 1e-6 {
		baseAngle = rand.Float64() * 2 * math.Pi
	} else {
		baseAngle = math.Atan2(dz, dx)
	}

	offsets := []float64{
		0,
		math.Pi / 4, -math.Pi / 4,
		math.Pi / 2, -math.Pi / 2,
		3 * math.Pi / 4, -3 * math.Pi / 4,
		math.Pi,
	}
	minTravel := distance * 0.5
	bestDest := s.ClampPosition(creaturePos)
	bestTravel := -1.0

	for _, offset := range offsets {
		a := baseAngle + offset
		cand := s.ClampPosition(spatial.Vec3{
			X: creaturePos.X + math.Cos(a)*distance,
			Y: creaturePos.Y,
			Z: creaturePos.Z + math.Sin(a)*distance,
		})
		travel := math.Hypot(cand.X-creaturePos.X, cand.Z-creaturePos.Z)
		if travel >= minTravel {
			return cand
		}
		if travel > bestTravel {
			bestTravel = travel
			bestDest = cand
		}
	}
	return bestDest
}

func (ai *AI) Tick(s *stage.Stage, dt float64) {
	if s == nil || s.ECS == nil || dt <= 0 {
		return
	}

	for id := range movingAIQuery.Iter(s.ECS) {
		behaviorCmp, _ := ecs.Get[stage.AIBehaviorComponent](s.ECS, id)
		moveCmp, _ := ecs.Get[stage.MovementComponent](s.ECS, id)
		aiStateCmp, _ := ecs.Get[stage.AIStateComponent](s.ECS, id)
		selfTr, hasTr := ecs.Get[spatial.Transform](s.ECS, id)

		switch aiStateCmp.State {
		case stage.AIStateCombat:
			if !ecs.Has[stage.AttackComponent](s.ECS, id) {
				if behaviorCmp.Behavior == stage.AIBehaviorAggressive {
					ai.beginReturnOrIdle(s, id, moveCmp, aiStateCmp)
				} else {
					setIdleState(aiStateCmp)
				}
			} else if behaviorCmp.LeashRange > 0 && hasTr && ai.exceedsLeash(s, id, selfTr.Position, behaviorCmp.LeashRange) {
				if ai.attack != nil {
					ai.attack.Stop(s, id)
				}
				ai.beginReturnOrIdle(s, id, moveCmp, aiStateCmp)
			}
		case stage.AIStateReturn:
			if !hasActivePath(moveCmp) {
				setIdleState(aiStateCmp)
			}
		case stage.AIStateWander:
			if ai.tryAcquireTarget(s, id, selfTr, hasTr, behaviorCmp, aiStateCmp) {
				continue
			}
			if !hasActivePath(moveCmp) {
				setIdleState(aiStateCmp)
			}
		case stage.AIStateFlee:
			if !hasActivePath(moveCmp) {
				setIdleState(aiStateCmp)
			}
		case stage.AIStateIdle:
			if ai.tryAcquireTarget(s, id, selfTr, hasTr, behaviorCmp, aiStateCmp) {
				continue
			}
			if time.Now().After(aiStateCmp.StateSince.Add(aiStateCmp.StateDuration)) {
				var dest spatial.Vec3
				if origin, ok := ecs.Get[stage.SpawnOriginComponent](s.ECS, id); ok && origin.Radius > 0 {
					dest = s.RandomPointInRadius(origin.Position, origin.Radius)
				} else {
					y := 0.0
					if hasTr {
						y = selfTr.Position.Y
					}
					dest = randomDestination(s, y)
				}
				var curPos spatial.Vec3
				if hasTr {
					curPos = selfTr.Position
				}
				assignMovePath(s, id, moveCmp, curPos, dest)
				aiStateCmp.State = stage.AIStateWander
			}
		}

	}
}

func setIdleState(stateCmp *stage.AIStateComponent) {
	stateCmp.State = stage.AIStateIdle
	stateCmp.StateSince = time.Now()
	stateCmp.StateDuration = time.Duration(rand.IntN(3)+1) * time.Second
}

func (ai *AI) engageTarget(s *stage.Stage, selfID, targetID ecs.EntityID, stateCmp *stage.AIStateComponent) bool {
	if ai.attack == nil {
		return false
	}
	if err := ai.attack.Engage(s, selfID, targetID); err != nil {
		return false
	}
	stateCmp.State = stage.AIStateCombat
	stateCmp.StateSince = time.Now()
	stateCmp.StateDuration = 0
	return true
}

func (ai *AI) tryAcquireTarget(
	s *stage.Stage,
	id ecs.EntityID,
	selfTr *spatial.Transform,
	hasTr bool,
	behaviorCmp *stage.AIBehaviorComponent,
	stateCmp *stage.AIStateComponent,
) bool {
	if ai.attack == nil || !hasTr || behaviorCmp.Behavior != stage.AIBehaviorAggressive || behaviorCmp.DetectionRange <= 0 {
		return false
	}
	if ecs.Has[stage.AttackComponent](s.ECS, id) {
		return false
	}
	targetID, ok := ai.findAggressiveTarget(s, id, selfTr.Position, behaviorCmp)
	if !ok {
		return false
	}
	return ai.engageTarget(s, id, targetID, stateCmp)
}

func (ai *AI) findAggressiveTarget(
	s *stage.Stage,
	selfID ecs.EntityID,
	selfPos spatial.Vec3,
	behaviorCmp *stage.AIBehaviorComponent,
) (ecs.EntityID, bool) {
	maxDistSq := behaviorCmp.DetectionRange * behaviorCmp.DetectionRange
	origin, hasOrigin := ecs.Get[stage.SpawnOriginComponent](s.ECS, selfID)
	hasLeashOrigin := behaviorCmp.LeashRange > 0 && hasOrigin
	leashSq := behaviorCmp.LeashRange * behaviorCmp.LeashRange

	var bestID ecs.EntityID
	bestDistSq := math.Inf(1)

	for candidateID := range aggroTargetQuery.Iter(s.ECS) {
		if candidateID == selfID {
			continue
		}
		ident, ok := ecs.Get[stage.IdentityComponent](s.ECS, candidateID)
		if !ok || ident.Kind != stage.EntityPlayer {
			continue
		}
		if hc, ok := ecs.Get[stage.HealthComponent](s.ECS, candidateID); ok && hc.IsDead() {
			continue
		}
		candTr, ok := ecs.Get[spatial.Transform](s.ECS, candidateID)
		if !ok {
			continue
		}

		dx := candTr.Position.X - selfPos.X
		dz := candTr.Position.Z - selfPos.Z
		distSq := dx*dx + dz*dz
		if distSq > maxDistSq {
			continue
		}
		if hasLeashOrigin {
			odx := candTr.Position.X - origin.Position.X
			odz := candTr.Position.Z - origin.Position.Z
			if odx*odx+odz*odz > leashSq {
				continue
			}
		}

		if distSq < bestDistSq || (distSq == bestDistSq && candidateID.String() < bestID.String()) {
			bestID = candidateID
			bestDistSq = distSq
		}
	}

	return bestID, bestID != uuid.Nil
}

func (ai *AI) isWithinLeash(s *stage.Stage, selfID, targetID ecs.EntityID, leashRange float64) bool {
	if leashRange <= 0 {
		return true
	}
	origin, hasOrigin := ecs.Get[stage.SpawnOriginComponent](s.ECS, selfID)
	if !hasOrigin {
		return true
	}
	targetTr, hasTargetTr := ecs.Get[spatial.Transform](s.ECS, targetID)
	if !hasTargetTr {
		return false
	}
	dx := targetTr.Position.X - origin.Position.X
	dz := targetTr.Position.Z - origin.Position.Z
	return dx*dx+dz*dz <= leashRange*leashRange
}

func (ai *AI) exceedsLeash(s *stage.Stage, id ecs.EntityID, selfPos spatial.Vec3, leashRange float64) bool {
	targetCmp, ok := ecs.Get[stage.TargetComponent](s.ECS, id)
	if !ok {
		return false
	}
	targetTr, ok := ecs.Get[spatial.Transform](s.ECS, targetCmp.TargetID)
	if !ok {
		return true
	}
	anchor := selfPos
	if origin, ok := ecs.Get[stage.SpawnOriginComponent](s.ECS, id); ok {
		anchor = origin.Position
	}
	dx := targetTr.Position.X - anchor.X
	dz := targetTr.Position.Z - anchor.Z
	return dx*dx+dz*dz > leashRange*leashRange
}

func (ai *AI) beginReturnOrIdle(s *stage.Stage, id ecs.EntityID, moveCmp *stage.MovementComponent, stateCmp *stage.AIStateComponent) {
	if origin, ok := ecs.Get[stage.SpawnOriginComponent](s.ECS, id); ok {
		home := s.ClampPosition(origin.Position)
		if selfTr, hasTr := ecs.Get[spatial.Transform](s.ECS, id); hasTr && moveCmp.Speed > 0 {
			if math.Hypot(selfTr.Position.X-home.X, selfTr.Position.Z-home.Z) > returnArrivalEpsilon {
				assignMovePath(s, id, moveCmp, selfTr.Position, home)
				stateCmp.State = stage.AIStateReturn
				stateCmp.StateSince = time.Now()
				stateCmp.StateDuration = 0
				return
			}
		}
	}
	moveCmp.Path = nil
	moveCmp.Waypoints = nil
	moveCmp.NextWaypoint = 0
	setIdleState(stateCmp)
}

func (ai *AI) OnCombatEnded(s *stage.Stage, id ecs.EntityID) {
	if s == nil || s.ECS == nil || id == uuid.Nil {
		return
	}
	if ecs.Has[stage.DeathComponent](s.ECS, id) {
		return
	}
	behaviorCmp, hasBehavior := ecs.Get[stage.AIBehaviorComponent](s.ECS, id)
	stateCmp, hasState := ecs.Get[stage.AIStateComponent](s.ECS, id)
	moveCmp, hasMove := ecs.Get[stage.MovementComponent](s.ECS, id)
	if !hasBehavior || !hasState || !hasMove || stateCmp.State != stage.AIStateCombat {
		return
	}
	if behaviorCmp.Behavior == stage.AIBehaviorAggressive {
		ai.beginReturnOrIdle(s, id, moveCmp, stateCmp)
		return
	}
	moveCmp.Path = nil
	moveCmp.Waypoints = nil
	moveCmp.NextWaypoint = 0
	setIdleState(stateCmp)
}

func hasActivePath(mc *stage.MovementComponent) bool {
	return len(mc.Path) > 0 || len(mc.Waypoints) > 0
}

func assignMovePath(s *stage.Stage, entityID ecs.EntityID, mc *stage.MovementComponent, curPos, dest spatial.Vec3) {
	if s.NavGrid != nil {
		surfID := resolveEntitySurface(s, entityID, curPos)
		dy := dest.Y
		if wps, err := s.NavGrid.FindPath(curPos, surfID, dest.X, dest.Z, &dy); err == nil {
			mc.Path = nil
			mc.Waypoints = wps
			mc.NextWaypoint = 0
			return
		}
		mc.Path = nil
		mc.Waypoints = nil
		mc.NextWaypoint = 0
		return
	}
	mc.Waypoints = nil
	mc.Path = []spatial.Vec3{dest}
	mc.NextWaypoint = 0
}

func randomDestination(s *stage.Stage, y float64) spatial.Vec3 {
	if s.Bounds.IsValid() {
		return spatial.Vec3{
			X: s.Bounds.MinX + rand.Float64()*(s.Bounds.MaxX-s.Bounds.MinX),
			Y: y,
			Z: s.Bounds.MinZ + rand.Float64()*(s.Bounds.MaxZ-s.Bounds.MinZ),
		}
	}
	return spatial.Vec3{
		X: rand.Float64() * float64(s.Width),
		Y: y,
		Z: rand.Float64() * float64(s.Height),
	}
}
