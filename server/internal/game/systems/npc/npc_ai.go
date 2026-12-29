package npc

import (
	"math"
	"math/rand/v2"
	"time"

	"github.com/LCmaster/freelands/server/internal/game/ecs"
	"github.com/LCmaster/freelands/server/internal/game/spatial"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/game/systems/world"
)

const (
	defaultNPCDwellMin            = 4 * time.Second
	defaultNPCDwellMax            = 10 * time.Second
	defaultNPCPauseGrace          = 2 * time.Second
	npcRetryBackoff               = 3 * time.Second
	npcStallTimeout               = 3 * time.Second
	npcStallMinDist               = 0.05
	npcLockMaxRangeXZ             = 4.5
	npcLockMaxRangeY              = 2.0
	npcHomeReturnDist             = 0.5
	npcInitialStaggerMin          = 500 * time.Millisecond
	npcInitialStaggerSpan         = 2000 * time.Millisecond
	npcResumeDwell                = 500 * time.Millisecond
	MerchantPauseDuration         = 12 * time.Second
	TerminalDialoguePauseDuration = 4 * time.Second
)

var npcRoutineQuery = ecs.NewQuery(
	ecs.Comp[stage.NPCRoutineComponent](),
	ecs.Comp[spatial.Transform](),
	ecs.Comp[stage.MovementComponent](),
).Without(
	ecs.Comp[stage.DeathComponent](),
	ecs.Comp[stage.AttackComponent](),
)

var npcLockQuery = ecs.NewQuery(
	ecs.Comp[stage.NPCInteractionLockComponent](),
)

type NPCRoutine struct {
	movement *world.Movement
	now      func() time.Time
	rng      *rand.Rand
}

func NewNPCRoutine(movement *world.Movement) *NPCRoutine {
	if movement == nil {
		movement = world.NewMovement()
	}
	return &NPCRoutine{
		movement: movement,
		now:      time.Now,
		rng:      rand.New(rand.NewPCG(uint64(time.Now().UnixNano()), 0x4e50434149)),
	}
}

func (r *NPCRoutine) Name() string {
	return "npc_routine"
}

func (r *NPCRoutine) SetClock(fn func() time.Time) {
	if fn != nil {
		r.now = fn
	}
}

func (r *NPCRoutine) SetRNG(rng *rand.Rand) {
	if rng != nil {
		r.rng = rng
	}
}

func (r *NPCRoutine) randFloat() float64 {
	if r.rng != nil {
		return r.rng.Float64()
	}
	return rand.Float64()
}

func (r *NPCRoutine) randIntN(n int) int {
	if n <= 1 {
		return 0
	}
	if r.rng != nil {
		return r.rng.IntN(n)
	}
	return rand.IntN(n)
}

func graceDuration(rc *stage.NPCRoutineComponent) time.Duration {
	if rc != nil && time.Duration(rc.PauseGrace) > 0 {
		return time.Duration(rc.PauseGrace)
	}
	return defaultNPCPauseGrace
}

func (r *NPCRoutine) ensureLock(s *stage.Stage, npcID ecs.EntityID) *stage.NPCInteractionLockComponent {
	if lock, ok := ecs.Get[stage.NPCInteractionLockComponent](s.ECS, npcID); ok {
		if lock.DialogueLocks == nil {
			lock.DialogueLocks = make(map[ecs.EntityID]int)
		}
		if lock.TimedLocks == nil {
			lock.TimedLocks = make(map[ecs.EntityID]time.Time)
		}
		return lock
	}
	lock := stage.NPCInteractionLockComponent{
		DialogueLocks: make(map[ecs.EntityID]int),
		TimedLocks:    make(map[ecs.EntityID]time.Time),
	}
	ecs.Set(s.ECS, npcID, lock)
	got, _ := ecs.Get[stage.NPCInteractionLockComponent](s.ECS, npcID)
	return got
}

func faceEntity(s *stage.Stage, npcID, speakerID ecs.EntityID) {
	npcTr, okNPC := ecs.Get[spatial.Transform](s.ECS, npcID)
	speakerTr, okSpeaker := ecs.Get[spatial.Transform](s.ECS, speakerID)
	if !okNPC || !okSpeaker {
		return
	}
	target := spatial.Vec3{X: speakerTr.Position.X, Y: npcTr.Position.Y, Z: speakerTr.Position.Z}
	if target.Sub(npcTr.Position).Length() > 1e-4 {
		npcTr.LookAt(target)
	}
}

func cancelMovement(s *stage.Stage, entityID ecs.EntityID) {
	if mc, ok := ecs.Get[stage.MovementComponent](s.ECS, entityID); ok {
		mc.Path = nil
		mc.Waypoints = nil
		mc.NextWaypoint = 0
	}
}

func (r *NPCRoutine) AcquireDialogueLock(s *stage.Stage, npcID, playerID ecs.EntityID) {
	if s == nil || s.ECS == nil || npcID == (ecs.EntityID{}) || playerID == (ecs.EntityID{}) {
		return
	}
	if !s.ECS.HasEntity(npcID) {
		return
	}
	faceEntity(s, npcID, playerID)
	if !ecs.Has[stage.NPCRoutineComponent](s.ECS, npcID) {
		return
	}
	lock := r.ensureLock(s, npcID)
	lock.DialogueLocks[playerID]++
	lock.LastSpeaker = playerID
	lock.PausedUntil = time.Time{}
	cancelMovement(s, npcID)
}

func (r *NPCRoutine) ReleaseDialogueLock(s *stage.Stage, npcID, playerID ecs.EntityID) {
	if s == nil || s.ECS == nil || npcID == (ecs.EntityID{}) || playerID == (ecs.EntityID{}) {
		return
	}
	lock, ok := ecs.Get[stage.NPCInteractionLockComponent](s.ECS, npcID)
	if !ok {
		return
	}
	if count := lock.DialogueLocks[playerID]; count <= 1 {
		delete(lock.DialogueLocks, playerID)
	} else {
		lock.DialogueLocks[playerID] = count - 1
	}
	now := r.now()
	if !lock.HasActiveLocks(now) {
		rc, _ := ecs.Get[stage.NPCRoutineComponent](s.ECS, npcID)
		lock.PausedUntil = now.Add(graceDuration(rc))
	}
}

func (r *NPCRoutine) RefreshTimedLock(s *stage.Stage, npcID, playerID ecs.EntityID, ttl time.Duration) {
	if s == nil || s.ECS == nil || npcID == (ecs.EntityID{}) || playerID == (ecs.EntityID{}) || ttl <= 0 {
		return
	}
	if !s.ECS.HasEntity(npcID) {
		return
	}
	faceEntity(s, npcID, playerID)
	if !ecs.Has[stage.NPCRoutineComponent](s.ECS, npcID) {
		return
	}
	lock := r.ensureLock(s, npcID)
	lock.TimedLocks[playerID] = r.now().Add(ttl)
	lock.LastSpeaker = playerID
	lock.PausedUntil = time.Time{}
	cancelMovement(s, npcID)
}

func (r *NPCRoutine) ReleaseAllForPlayer(s *stage.Stage, playerID ecs.EntityID) {
	if s == nil || s.ECS == nil || playerID == (ecs.EntityID{}) {
		return
	}
	now := r.now()
	for npcID := range npcLockQuery.Iter(s.ECS) {
		lock, ok := ecs.Get[stage.NPCInteractionLockComponent](s.ECS, npcID)
		if !ok {
			continue
		}
		_, hadDlg := lock.DialogueLocks[playerID]
		_, hadTimed := lock.TimedLocks[playerID]
		if !hadDlg && !hadTimed {
			continue
		}
		delete(lock.DialogueLocks, playerID)
		delete(lock.TimedLocks, playerID)
		if !lock.HasActiveLocks(now) {
			rc, _ := ecs.Get[stage.NPCRoutineComponent](s.ECS, npcID)
			lock.PausedUntil = now.Add(graceDuration(rc))
		}
	}
}

func (r *NPCRoutine) Tick(s *stage.Stage, dt float64) {
	if s == nil || s.ECS == nil {
		return
	}
	now := r.now()

	for id := range npcRoutineQuery.Iter(s.ECS) {
		rc, _ := ecs.Get[stage.NPCRoutineComponent](s.ECS, id)
		tr, _ := ecs.Get[spatial.Transform](s.ECS, id)
		mc, _ := ecs.Get[stage.MovementComponent](s.ECS, id)

		// 1. Capture home transform once.
		if !rc.HomeCaptured {
			rc.HomeCaptured = true
			rc.HomePosition = tr.Position
			rc.HomeRotation = tr.Rotation
			if rc.RouteDir == 0 {
				rc.RouteDir = 1
			}
		}
		if rc.State == "" {
			rc.State = stage.NPCStateDwell
			stagger := npcInitialStaggerMin + time.Duration(r.randFloat()*float64(npcInitialStaggerSpan))
			rc.StateUntil = now.Add(stagger)
		}

		// 2. Interaction lock pruning, pause, facing, and grace period.
		if lock, hasLock := ecs.Get[stage.NPCInteractionLockComponent](s.ECS, id); hasLock {
			if r.handleInteractionLock(s, id, rc, tr, mc, lock, now) {
				continue
			}
		}

		// 3. Monitor active movement for arrival or stalls.
		if rc.State == stage.NPCStateMoving {
			if len(mc.Waypoints) == 0 && len(mc.Path) == 0 {
				r.onArrived(rc, tr, s, now)
				continue
			}
			if tr.Position.Sub(rc.LastProgressPos).Length() >= npcStallMinDist {
				rc.LastProgressPos = tr.Position
				rc.LastProgressAt = now
			} else if !rc.LastProgressAt.IsZero() && now.Sub(rc.LastProgressAt) >= npcStallTimeout {
				mc.Path = nil
				mc.Waypoints = nil
				mc.NextWaypoint = 0
				if rc.CurrentPOI != "" && s.AI != nil {
					s.AI.ReleasePOI(rc.CurrentPOI, id)
					rc.CurrentPOI = ""
				}
				rc.RetryAfter = now.Add(npcRetryBackoff)
				rc.State = stage.NPCStateIdle
			}
			continue
		}

		// 4. Dwell / Idle destination selection.
		if now.Before(rc.StateUntil) || now.Before(rc.RetryAfter) {
			continue
		}
		r.pickNextDestination(s, id, rc, tr, now)
	}
}

func (r *NPCRoutine) handleInteractionLock(
	s *stage.Stage,
	id ecs.EntityID,
	rc *stage.NPCRoutineComponent,
	tr *spatial.Transform,
	mc *stage.MovementComponent,
	lock *stage.NPCInteractionLockComponent,
	now time.Time,
) bool {
	// Prune timed locks that expired or moved out of range.
	for playerID, exp := range lock.TimedLocks {
		if !now.Before(exp) {
			delete(lock.TimedLocks, playerID)
			continue
		}
		pTr, ok := ecs.Get[spatial.Transform](s.ECS, playerID)
		if !ok {
			delete(lock.TimedLocks, playerID)
			continue
		}
		dxz := math.Hypot(pTr.Position.X-tr.Position.X, pTr.Position.Z-tr.Position.Z)
		dy := math.Abs(pTr.Position.Y - tr.Position.Y)
		if dxz > npcLockMaxRangeXZ || dy > npcLockMaxRangeY {
			delete(lock.TimedLocks, playerID)
		}
	}

	// Defensive cleanup of dialogue locks for departed entities.
	for playerID, count := range lock.DialogueLocks {
		if count <= 0 || !s.ECS.HasEntity(playerID) {
			delete(lock.DialogueLocks, playerID)
		}
	}

	if lock.HasActiveLocks(now) {
		mc.Path = nil
		mc.Waypoints = nil
		mc.NextWaypoint = 0
		if rc.State != stage.NPCStatePaused {
			rc.ResumeState = rc.State
			rc.State = stage.NPCStatePaused
		}
		if speakerID, ok := lock.ActiveSpeaker(now); ok {
			faceEntity(s, id, speakerID)
		}
		return true
	}

	// No active locks remain; enforce PauseGrace before resuming.
	if rc.State == stage.NPCStatePaused && lock.PausedUntil.IsZero() {
		lock.PausedUntil = now.Add(graceDuration(rc))
	}
	if !lock.PausedUntil.IsZero() && now.Before(lock.PausedUntil) {
		return true
	}

	// Grace elapsed: clear lock component and resume prior behavior.
	ecs.Remove[stage.NPCInteractionLockComponent](s.ECS, id)
	resumeState := rc.ResumeState
	rc.ResumeState = ""
	if resumeState == stage.NPCStateMoving && rc.TargetPos != (spatial.Vec3{}) {
		targetY := rc.TargetPos.Y
		if err := r.movement.Move(s, id, rc.TargetPos.X, rc.TargetPos.Z, &targetY); err == nil {
			rc.State = stage.NPCStateMoving
			rc.LastProgressPos = tr.Position
			rc.LastProgressAt = now
			return true
		}
		rc.RetryAfter = now.Add(npcRetryBackoff)
	}
	rc.State = stage.NPCStateDwell
	rc.StateUntil = now.Add(npcResumeDwell)
	return true
}

func (r *NPCRoutine) computeDwell(rc *stage.NPCRoutineComponent, stopMin, stopMax time.Duration) time.Duration {
	dMin, dMax := stopMin, stopMax
	if time.Duration(rc.DwellMin) > 0 || time.Duration(rc.DwellMax) > 0 {
		dMin = time.Duration(rc.DwellMin)
		dMax = time.Duration(rc.DwellMax)
	}
	if dMin <= 0 && dMax <= 0 {
		dMin = defaultNPCDwellMin
		dMax = defaultNPCDwellMax
	} else if dMax < dMin {
		dMax = dMin
	}
	if dMax == dMin {
		return dMin
	}
	return dMin + time.Duration(r.randFloat()*float64(dMax-dMin))
}

func (r *NPCRoutine) onArrived(rc *stage.NPCRoutineComponent, tr *spatial.Transform, s *stage.Stage, now time.Time) {
	if rc.TargetFacing != nil {
		tr.Rotation = spatial.QuatFromEulerDegrees(spatial.Vec3{Y: *rc.TargetFacing})
		rc.TargetFacing = nil
	}

	var dwellMin, dwellMax time.Duration
	if rc.Mode == stage.NPCRoutinePatrol && s.AI != nil {
		if route, ok := s.AI.Routes[rc.RouteID]; ok && len(route.Stops) > 0 {
			idx := rc.RouteIndex
			if idx >= 0 && idx < len(route.Stops) {
				dwellMin = route.Stops[idx].DwellMin
				dwellMax = route.Stops[idx].DwellMax
			}
			advancePatrolIndex(rc, route)
		}
	} else if rc.CurrentPOI != "" && s.AI != nil {
		if poi, ok := s.AI.POIs[rc.CurrentPOI]; ok {
			dwellMin = poi.DwellMin
			dwellMax = poi.DwellMax
		}
	}

	rc.State = stage.NPCStateDwell
	rc.StateUntil = now.Add(r.computeDwell(rc, dwellMin, dwellMax))
}

func advancePatrolIndex(rc *stage.NPCRoutineComponent, route *stage.PatrolRoute) {
	n := len(route.Stops)
	if n <= 1 {
		rc.RouteIndex = 0
		return
	}
	if route.Mode == stage.PatrolModePingPong {
		if rc.RouteDir == 0 {
			rc.RouteDir = 1
		}
		next := rc.RouteIndex + rc.RouteDir
		if next >= n {
			rc.RouteDir = -1
			next = n - 2
		} else if next < 0 {
			rc.RouteDir = 1
			next = 1
		}
		rc.RouteIndex = next
		return
	}
	rc.RouteIndex = (rc.RouteIndex + 1) % n
}

func cloneYawPtr(v *float64) *float64 {
	if v == nil {
		return nil
	}
	c := *v
	return &c
}

func (r *NPCRoutine) startMove(s *stage.Stage, id ecs.EntityID, rc *stage.NPCRoutineComponent, tr *spatial.Transform, dest spatial.Vec3, facing *float64, now time.Time) bool {
	destY := dest.Y
	if err := r.movement.Move(s, id, dest.X, dest.Z, &destY); err != nil {
		return false
	}
	rc.State = stage.NPCStateMoving
	rc.TargetPos = dest
	rc.TargetFacing = cloneYawPtr(facing)
	rc.LastProgressPos = tr.Position
	rc.LastProgressAt = now
	return true
}

func (r *NPCRoutine) releaseCurrentPOI(s *stage.Stage, id ecs.EntityID, rc *stage.NPCRoutineComponent) {
	if rc.CurrentPOI != "" {
		rc.LastPOI = rc.CurrentPOI
		if s.AI != nil {
			s.AI.ReleasePOI(rc.CurrentPOI, id)
		}
		rc.CurrentPOI = ""
	}
}

func (r *NPCRoutine) pickNextDestination(s *stage.Stage, id ecs.EntityID, rc *stage.NPCRoutineComponent, tr *spatial.Transform, now time.Time) {
	switch rc.Mode {
	case stage.NPCRoutineAnchored:
		if tr.Position.Sub(rc.HomePosition).Length() > npcHomeReturnDist {
			if !r.startMove(s, id, rc, tr, rc.HomePosition, nil, now) {
				rc.RetryAfter = now.Add(npcRetryBackoff)
			}
			return
		}
		tr.Rotation = rc.HomeRotation
		rc.State = stage.NPCStateDwell
		rc.StateUntil = now.Add(r.computeDwell(rc, 0, 0))

	case stage.NPCRoutinePatrol:
		if s.AI == nil {
			rc.RetryAfter = now.Add(npcRetryBackoff)
			return
		}
		route, ok := s.AI.Routes[rc.RouteID]
		if !ok || len(route.Stops) == 0 {
			rc.RetryAfter = now.Add(npcRetryBackoff)
			return
		}
		if rc.RouteIndex < 0 || rc.RouteIndex >= len(route.Stops) {
			rc.RouteIndex = 0
		}
		stop := route.Stops[rc.RouteIndex]
		dest := stop.Position
		r.releaseCurrentPOI(s, id, rc)
		if stop.POIID != "" {
			if slotPos, _, reserved := s.AI.ReservePOI(stop.POIID, id); reserved {
				dest = slotPos
				rc.CurrentPOI = stop.POIID
			}
		}
		if !r.startMove(s, id, rc, tr, dest, stop.FacingYaw, now) {
			if rc.CurrentPOI != "" {
				s.AI.ReleasePOI(rc.CurrentPOI, id)
				rc.CurrentPOI = ""
			}
			advancePatrolIndex(rc, route)
			rc.RetryAfter = now.Add(npcRetryBackoff)
		}

	case stage.NPCRoutinePOIRoam:
		if s.AI == nil {
			rc.RetryAfter = now.Add(npcRetryBackoff)
			return
		}
		all := s.AI.POIsMatchingTags(rc.AllowedTags)
		if len(all) == 0 {
			rc.RetryAfter = now.Add(npcRetryBackoff)
			return
		}
		// Prefer open POIs different from LastPOI.
		preferred := make([]*stage.PointOfInterest, 0, len(all))
		openFallback := make([]*stage.PointOfInterest, 0, len(all))
		for _, poi := range all {
			if len(poi.Occupants) >= poi.Capacity {
				continue
			}
			openFallback = append(openFallback, poi)
			if poi.ID != rc.LastPOI && poi.ID != rc.CurrentPOI {
				preferred = append(preferred, poi)
			}
		}
		candidates := preferred
		if len(candidates) == 0 {
			candidates = openFallback
		}
		if len(candidates) == 0 {
			rc.RetryAfter = now.Add(npcRetryBackoff)
			if tr.Position.Sub(rc.HomePosition).Length() > npcHomeReturnDist {
				r.startMove(s, id, rc, tr, rc.HomePosition, nil, now)
			}
			return
		}

		// Try up to len(candidates) starting at a random offset.
		start := r.randIntN(len(candidates))
		for attempt := 0; attempt < len(candidates); attempt++ {
			poi := candidates[(start+attempt)%len(candidates)]
			slotPos, _, reserved := s.AI.ReservePOI(poi.ID, id)
			if !reserved {
				continue
			}
			r.releaseCurrentPOI(s, id, rc)
			if r.startMove(s, id, rc, tr, slotPos, poi.FacingYaw, now) {
				rc.CurrentPOI = poi.ID
				return
			}
			s.AI.ReleasePOI(poi.ID, id)
		}
		rc.RetryAfter = now.Add(npcRetryBackoff)

	case stage.NPCRoutineLocalShift:
		var localPOIs []*stage.PointOfInterest
		if s.AI != nil && len(rc.AllowedTags) > 0 {
			for _, poi := range s.AI.POIsMatchingTags(rc.AllowedTags) {
				if rc.HomeRadius == 0 || poi.Position.Sub(rc.HomePosition).Length() <= rc.HomeRadius {
					if len(poi.Occupants) < poi.Capacity || poi.ID == rc.CurrentPOI {
						localPOIs = append(localPOIs, poi)
					}
				}
			}
		}
		if len(localPOIs) > 0 {
			poi := localPOIs[r.randIntN(len(localPOIs))]
			if poi.ID != rc.CurrentPOI {
				if slotPos, _, reserved := s.AI.ReservePOI(poi.ID, id); reserved {
					r.releaseCurrentPOI(s, id, rc)
					if r.startMove(s, id, rc, tr, slotPos, poi.FacingYaw, now) {
						rc.CurrentPOI = poi.ID
						return
					}
					s.AI.ReleasePOI(poi.ID, id)
				}
			} else if rc.HomeRadius == 0 {
				rc.State = stage.NPCStateDwell
				rc.StateUntil = now.Add(r.computeDwell(rc, poi.DwellMin, poi.DwellMax))
				return
			}
		}

		if rc.HomeRadius > 0 {
			surfID := -1
			if sc, ok := ecs.Get[stage.TraversalSurfaceComponent](s.ECS, id); ok {
				surfID = sc.SurfaceID
			}
			if pt, ok := s.AI.RandomWalkableNear(s.NavGrid, s.Bounds, rc.HomePosition, surfID, rc.HomeRadius, r.rng); ok {
				r.releaseCurrentPOI(s, id, rc)
				if r.startMove(s, id, rc, tr, pt, nil, now) {
					return
				}
			}
		}
		rc.RetryAfter = now.Add(npcRetryBackoff)
	}
}
