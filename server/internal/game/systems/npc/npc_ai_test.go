package npc_test

import (
	"math"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/LCmaster/freelands/server/internal/game/ecs"
	"github.com/LCmaster/freelands/server/internal/game/spatial"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/game/systems/npc"
	"github.com/LCmaster/freelands/server/internal/game/systems/world"
	"github.com/google/uuid"
)

func newTestStageWithAI(t *testing.T, pois map[string]stage.PointOfInterestDef, routes map[string]stage.PatrolRouteDef) *stage.Stage {
	t.Helper()
	s := stage.New(stage.NewStageID(), "ai_unit", "AI Unit", 40, 40, nil, nil)
	aiWorld, err := stage.BuildAIWorld(pois, routes, nil, s.Bounds)
	if err != nil {
		t.Fatalf("BuildAIWorld failed: %v", err)
	}
	s.AI = aiWorld
	return s
}

func spawnTestNPC(s *stage.Stage, pos spatial.Vec3, speed float64, routine stage.NPCRoutineComponent) ecs.EntityID {
	id := uuid.New()
	s.SpawnEntity(id, "NPC", stage.EntityNPC, "/characters/humanoids/townsfolk/town_civilian", spatial.NewTransform(pos))
	ecs.Set(s.ECS, id, stage.MovementComponent{Speed: speed})
	ecs.Set(s.ECS, id, routine)
	return id
}

func spawnTestPlayer(s *stage.Stage, pos spatial.Vec3) ecs.EntityID {
	id := uuid.New()
	s.SpawnEntity(id, "Player", stage.EntityPlayer, "", spatial.NewTransform(pos))
	return id
}

func newDeterministicNPCRoutine(clock *time.Time) (*npc.NPCRoutine, *world.Movement) {
	mv := world.NewMovement()
	sys := npc.NewNPCRoutine(mv)
	sys.SetClock(func() time.Time { return *clock })
	sys.SetRNG(rand.New(rand.NewPCG(42, 99)))
	return sys, mv
}

func stepTicks(s *stage.Stage, clock *time.Time, ai *npc.NPCRoutine, mv *world.Movement, ticks int, dt float64) {
	for i := 0; i < ticks; i++ {
		*clock = clock.Add(time.Duration(dt * float64(time.Second)))
		ai.Tick(s, dt)
		mv.Tick(s, dt)
	}
}

func TestNPCRoutine_PatrolLoopAndPingPong(t *testing.T) {
	yawA := 90.0
	yawB := 180.0
	s := newTestStageWithAI(t,
		map[string]stage.PointOfInterestDef{
			"a": {Position: spatial.Vec3{X: 2, Y: 0, Z: 2}, FacingYaw: &yawA, DwellMin: stage.Duration(200 * time.Millisecond), DwellMax: stage.Duration(200 * time.Millisecond)},
			"b": {Position: spatial.Vec3{X: 6, Y: 0, Z: 2}, FacingYaw: &yawB, DwellMin: stage.Duration(200 * time.Millisecond), DwellMax: stage.Duration(200 * time.Millisecond)},
			"c": {Position: spatial.Vec3{X: 10, Y: 0, Z: 2}, DwellMin: stage.Duration(200 * time.Millisecond), DwellMax: stage.Duration(200 * time.Millisecond)},
		},
		map[string]stage.PatrolRouteDef{
			"loop": {Mode: "loop", Stops: []stage.PatrolStopDef{{POIID: "a"}, {POIID: "b"}}},
			"pp":   {Mode: "ping_pong", Stops: []stage.PatrolStopDef{{POIID: "a"}, {POIID: "b"}, {POIID: "c"}}},
		},
	)

	now := time.Unix(1000, 0)
	ai, mv := newDeterministicNPCRoutine(&now)

	loopNPC := spawnTestNPC(s, spatial.Vec3{X: 2, Y: 0, Z: 2}, 4.0, stage.NPCRoutineComponent{
		Mode:     stage.NPCRoutinePatrol,
		RouteID:  "loop",
		DwellMin: stage.Duration(200 * time.Millisecond),
		DwellMax: stage.Duration(200 * time.Millisecond),
	})
	ppNPC := spawnTestNPC(s, spatial.Vec3{X: 2, Y: 0, Z: 2}, 4.0, stage.NPCRoutineComponent{
		Mode:     stage.NPCRoutinePatrol,
		RouteID:  "pp",
		DwellMin: stage.Duration(200 * time.Millisecond),
		DwellMax: stage.Duration(200 * time.Millisecond),
	})

	visitedLoop := make(map[int]bool)
	visitedPP := make(map[int]bool)
	for i := 0; i < 160; i++ {
		stepTicks(s, &now, ai, mv, 1, 0.1)
		rl, _ := ecs.Get[stage.NPCRoutineComponent](s.ECS, loopNPC)
		rp, _ := ecs.Get[stage.NPCRoutineComponent](s.ECS, ppNPC)
		visitedLoop[rl.RouteIndex] = true
		visitedPP[rp.RouteIndex] = true
	}

	if !visitedLoop[0] || !visitedLoop[1] {
		t.Fatalf("expected loop patrol to visit stops 0 and 1, got %v", visitedLoop)
	}
	if !visitedPP[0] || !visitedPP[1] || !visitedPP[2] {
		t.Fatalf("expected ping_pong patrol to visit stops 0,1,2, got %v", visitedPP)
	}
}

func TestNPCRoutine_POIRoamCapacityAndLastPOI(t *testing.T) {
	s := newTestStageWithAI(t,
		map[string]stage.PointOfInterestDef{
			"p1": {Position: spatial.Vec3{X: 5, Y: 0, Z: 5}, Tags: []string{"plaza"}, Capacity: 1, DwellMin: stage.Duration(10 * time.Second), DwellMax: stage.Duration(10 * time.Second)},
			"p2": {Position: spatial.Vec3{X: 15, Y: 0, Z: 5}, Tags: []string{"plaza"}, Capacity: 1, DwellMin: stage.Duration(10 * time.Second), DwellMax: stage.Duration(10 * time.Second)},
			"p3": {Position: spatial.Vec3{X: 25, Y: 0, Z: 5}, Tags: []string{"market"}, Capacity: 1},
		},
		nil,
	)

	now := time.Unix(1000, 0)
	ai, mv := newDeterministicNPCRoutine(&now)

	n1 := spawnTestNPC(s, spatial.Vec3{X: 5, Y: 0, Z: 5}, 5.0, stage.NPCRoutineComponent{
		Mode:        stage.NPCRoutinePOIRoam,
		AllowedTags: []string{"plaza"},
		DwellMin:    stage.Duration(10 * time.Second),
		DwellMax:    stage.Duration(10 * time.Second),
	})
	n2 := spawnTestNPC(s, spatial.Vec3{X: 15, Y: 0, Z: 5}, 5.0, stage.NPCRoutineComponent{
		Mode:        stage.NPCRoutinePOIRoam,
		AllowedTags: []string{"plaza"},
		DwellMin:    stage.Duration(10 * time.Second),
		DwellMax:    stage.Duration(10 * time.Second),
	})

	stepTicks(s, &now, ai, mv, 40, 0.1)
	r1, _ := ecs.Get[stage.NPCRoutineComponent](s.ECS, n1)
	r2, _ := ecs.Get[stage.NPCRoutineComponent](s.ECS, n2)
	if r1.CurrentPOI == "p3" || r2.CurrentPOI == "p3" {
		t.Fatalf("plaza roamers should never pick market POI p3 (got %q, %q)", r1.CurrentPOI, r2.CurrentPOI)
	}
	if r1.CurrentPOI != "" && r1.CurrentPOI == r2.CurrentPOI {
		t.Fatalf("capacity=1 POIs must not be double-booked (both got %q)", r1.CurrentPOI)
	}
}

func TestNPCRoutine_LocalShiftStaysWithinHomeRadius(t *testing.T) {
	s := newTestStageWithAI(t, nil, nil)
	now := time.Unix(1000, 0)
	ai, mv := newDeterministicNPCRoutine(&now)

	home := spatial.Vec3{X: 20, Y: 0, Z: 20}
	npcID := spawnTestNPC(s, home, 3.0, stage.NPCRoutineComponent{
		Mode:       stage.NPCRoutineLocalShift,
		HomeRadius: 3.5,
		DwellMin:   stage.Duration(100 * time.Millisecond),
		DwellMax:   stage.Duration(200 * time.Millisecond),
	})

	for i := 0; i < 120; i++ {
		stepTicks(s, &now, ai, mv, 1, 0.1)
		tr, _ := ecs.Get[spatial.Transform](s.ECS, npcID)
		dist := math.Hypot(tr.Position.X-home.X, tr.Position.Z-home.Z)
		if dist > 3.55 {
			t.Fatalf("local_shift wandered %.2fm from home (radius 3.5m)", dist)
		}
	}
}

func TestNPCRoutine_AnchoredReturnsHome(t *testing.T) {
	s := newTestStageWithAI(t, nil, nil)
	now := time.Unix(1000, 0)
	ai, mv := newDeterministicNPCRoutine(&now)

	home := spatial.Vec3{X: 10, Y: 0, Z: 10}
	npcID := spawnTestNPC(s, home, 3.0, stage.NPCRoutineComponent{
		Mode:     stage.NPCRoutineAnchored,
		DwellMin: stage.Duration(100 * time.Millisecond),
		DwellMax: stage.Duration(100 * time.Millisecond),
	})

	stepTicks(s, &now, ai, mv, 2, 0.1)
	tr, _ := ecs.Get[spatial.Transform](s.ECS, npcID)
	tr.Position = spatial.Vec3{X: 14, Y: 0, Z: 10}

	stepTicks(s, &now, ai, mv, 50, 0.1)
	tr, _ = ecs.Get[spatial.Transform](s.ECS, npcID)
	if tr.Position.Sub(home).Length() > 0.1 {
		t.Fatalf("expected anchored NPC to return home, got %+v", tr.Position)
	}
}

func TestNPCRoutine_DialogueRefCountAndGraceResume(t *testing.T) {
	s := newTestStageWithAI(t, nil, map[string]stage.PatrolRouteDef{
		"r": {Mode: "loop", Stops: []stage.PatrolStopDef{
			{Position: &spatial.Vec3{X: 10, Y: 0, Z: 2}},
			{Position: &spatial.Vec3{X: 2, Y: 0, Z: 2}},
		}},
	})
	now := time.Unix(1000, 0)
	ai, mv := newDeterministicNPCRoutine(&now)

	npcID := spawnTestNPC(s, spatial.Vec3{X: 2, Y: 0, Z: 2}, 4.0, stage.NPCRoutineComponent{
		Mode:       stage.NPCRoutinePatrol,
		RouteID:    "r",
		PauseGrace: stage.Duration(2 * time.Second),
	})
	p1 := spawnTestPlayer(s, spatial.Vec3{X: 2, Y: 0, Z: 5})
	p2 := spawnTestPlayer(s, spatial.Vec3{X: 2, Y: 0, Z: 5})

	// Wait until NPC starts moving toward X=10.
	stepTicks(s, &now, ai, mv, 35, 0.1)
	trBefore, _ := ecs.Get[spatial.Transform](s.ECS, npcID)
	if trBefore.Position.X <= 2.1 {
		t.Fatalf("expected NPC to have begun walking, got %+v", trBefore.Position)
	}

	// Both players lock the NPC.
	ai.AcquireDialogueLock(s, npcID, p1)
	ai.AcquireDialogueLock(s, npcID, p2)
	pausedPos := trBefore.Position
	stepTicks(s, &now, ai, mv, 15, 0.1)
	trPaused, _ := ecs.Get[spatial.Transform](s.ECS, npcID)
	if trPaused.Position.Sub(pausedPos).Length() > 1e-4 {
		t.Fatalf("NPC moved while locked: before=%+v after=%+v", pausedPos, trPaused.Position)
	}

	// Release p1: p2 still holds lock so NPC must remain paused.
	ai.ReleaseDialogueLock(s, npcID, p1)
	stepTicks(s, &now, ai, mv, 30, 0.1)
	trStillPaused, _ := ecs.Get[spatial.Transform](s.ECS, npcID)
	if trStillPaused.Position.Sub(pausedPos).Length() > 1e-4 {
		t.Fatalf("NPC resumed before last player released lock")
	}

	// Release p2: stays paused during 2s grace, then resumes walking.
	ai.ReleaseDialogueLock(s, npcID, p2)
	stepTicks(s, &now, ai, mv, 15, 0.1) // 1.5s < 2.0s grace
	trGrace, _ := ecs.Get[spatial.Transform](s.ECS, npcID)
	if trGrace.Position.Sub(pausedPos).Length() > 1e-4 {
		t.Fatalf("NPC resumed before PauseGrace elapsed")
	}

	stepTicks(s, &now, ai, mv, 15, 0.1) // 3.0s > 2.0s grace
	trResumed, _ := ecs.Get[spatial.Transform](s.ECS, npcID)
	if trResumed.Position.X <= pausedPos.X+0.2 {
		t.Fatalf("expected NPC to resume walking after grace, paused=%+v now=%+v", pausedPos, trResumed.Position)
	}
}

func TestNPCRoutine_MerchantTimedLockAndRangeClear(t *testing.T) {
	s := newTestStageWithAI(t, nil, map[string]stage.PatrolRouteDef{
		"r": {Mode: "loop", Stops: []stage.PatrolStopDef{
			{Position: &spatial.Vec3{X: 15, Y: 0, Z: 2}},
			{Position: &spatial.Vec3{X: 2, Y: 0, Z: 2}},
		}},
	})
	now := time.Unix(1000, 0)
	ai, mv := newDeterministicNPCRoutine(&now)

	npcID := spawnTestNPC(s, spatial.Vec3{X: 2, Y: 0, Z: 2}, 4.0, stage.NPCRoutineComponent{
		Mode:       stage.NPCRoutinePatrol,
		RouteID:    "r",
		PauseGrace: stage.Duration(1 * time.Second),
	})
	player := spawnTestPlayer(s, spatial.Vec3{X: 3, Y: 0, Z: 2})

	stepTicks(s, &now, ai, mv, 35, 0.1)
	trStart, _ := ecs.Get[spatial.Transform](s.ECS, npcID)
	startPos := trStart.Position
	ai.RefreshTimedLock(s, npcID, player, npc.MerchantPauseDuration)

	// Move player within range — NPC stays paused.
	pTr, _ := ecs.Get[spatial.Transform](s.ECS, player)
	pTr.Position = startPos.Add(spatial.Vec3{X: 3.0, Y: 0, Z: 0})
	stepTicks(s, &now, ai, mv, 10, 0.1)
	trMid, _ := ecs.Get[spatial.Transform](s.ECS, npcID)
	if trMid.Position.Sub(startPos).Length() > 1e-4 {
		t.Fatalf("NPC moved while merchant timed lock active within range")
	}

	// Move player > 4.5m away — timed lock clears immediately, then resumes after grace.
	pTr.Position = startPos.Add(spatial.Vec3{X: 6.0, Y: 0, Z: 0})
	stepTicks(s, &now, ai, mv, 20, 0.1)
	trAfter, _ := ecs.Get[spatial.Transform](s.ECS, npcID)
	if trAfter.Position.X <= startPos.X+0.2 {
		t.Fatalf("expected NPC to resume after player moved out of range, start=%+v after=%+v", startPos, trAfter.Position)
	}
}

func TestNPCRoutine_StallRecoveryWithoutTeleport(t *testing.T) {
	s := newTestStageWithAI(t, nil, map[string]stage.PatrolRouteDef{
		"r": {Mode: "loop", Stops: []stage.PatrolStopDef{
			{Position: &spatial.Vec3{X: 15, Y: 0, Z: 2}},
			{Position: &spatial.Vec3{X: 2, Y: 0, Z: 2}},
		}},
	})
	now := time.Unix(1000, 0)
	ai, mv := newDeterministicNPCRoutine(&now)

	npcID := spawnTestNPC(s, spatial.Vec3{X: 2, Y: 0, Z: 2}, 4.0, stage.NPCRoutineComponent{
		Mode:    stage.NPCRoutinePatrol,
		RouteID: "r",
	})
	// Start moving, sync progress on one AI tick without movement, then advance past stall timeout.
	stepTicks(s, &now, ai, mv, 35, 0.1)
	ai.Tick(s, 0.1)
	trBefore, _ := ecs.Get[spatial.Transform](s.ECS, npcID)
	posBefore := trBefore.Position

	now = now.Add(4 * time.Second)
	ai.Tick(s, 0.1)

	rc, _ := ecs.Get[stage.NPCRoutineComponent](s.ECS, npcID)
	mc, _ := ecs.Get[stage.MovementComponent](s.ECS, npcID)
	trAfter, _ := ecs.Get[spatial.Transform](s.ECS, npcID)
	if rc.State != stage.NPCStateIdle {
		t.Fatalf("expected stall recovery to transition to idle, got %q", rc.State)
	}
	if len(mc.Path) != 0 || len(mc.Waypoints) != 0 {
		t.Fatalf("expected stall recovery to clear path/waypoints")
	}
	if !rc.RetryAfter.After(now) {
		t.Fatalf("expected RetryAfter cooldown after stall")
	}
	if trAfter.Position != posBefore {
		t.Fatalf("stall recovery must never teleport: before=%+v after=%+v", posBefore, trAfter.Position)
	}
}
