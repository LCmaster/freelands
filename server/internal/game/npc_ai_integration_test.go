package game

import (
	"testing"
	"time"

	"github.com/LCmaster/freelands/server/internal/game/ecs"
	gameevents "github.com/LCmaster/freelands/server/internal/game/events"
	"github.com/LCmaster/freelands/server/internal/game/spatial"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/game/systems/npc"
	"github.com/google/uuid"
)

func TestNPCRoutine_DialoguePausesAndResumesIntegration(t *testing.T) {
	g, _, rec, sessID, _, s := setupDialogueGame(t, 0)
	now := time.Unix(2000, 0)
	g.sys.npcRoutine.SetClock(func() time.Time { return now })

	informantID := uuid.MustParse("11111111-0000-4000-8000-000000000010")
	infTr, ok := ecs.Get[spatial.Transform](s.ECS, informantID)
	if !ok {
		t.Fatal("missing informant entity")
	}

	dest := infTr.Position.Add(spatial.Vec3{X: 8, Y: 0, Z: 0})
	aiWorld, err := stage.BuildAIWorld(nil, map[string]stage.PatrolRouteDef{
		"test_patrol": {
			Mode: "loop",
			Stops: []stage.PatrolStopDef{
				{Position: &dest},
				{Position: &spatial.Vec3{X: infTr.Position.X, Y: infTr.Position.Y, Z: infTr.Position.Z}},
			},
		},
	}, s.NavGrid, s.Bounds)
	if err != nil {
		t.Fatalf("BuildAIWorld: %v", err)
	}
	s.AI = aiWorld
	ecs.Set(s.ECS, informantID, stage.MovementComponent{Speed: 2.5})
	ecs.Set(s.ECS, informantID, stage.NPCRoutineComponent{
		Mode:       stage.NPCRoutinePatrol,
		RouteID:    "test_patrol",
		PauseGrace: stage.Duration(2 * time.Second),
	})

	// Advance until the NPC is clearly mid-walk (at least 1m away, well before the 8m destination).
	startPos := infTr.Position
	for i := 0; i < 40 && infTr.Position.Sub(startPos).Length() < 1.0; i++ {
		now = now.Add(100 * time.Millisecond)
		g.step(0.1)
	}
	movingPos := infTr.Position
	if movingPos.Sub(startPos).Length() < 1.0 {
		t.Fatalf("expected NPC to begin patrolling, start=%+v now=%+v", startPos, movingPos)
	}

	// Player walks next to the moving NPC and opens dialogue.
	movePlayerImmediate(s, g, sessID, movingPos.Add(spatial.Vec3{X: 1.5, Y: 0, Z: 0}))
	g.router.handleNPCTalk(gameevents.NPCTalkRequested{
		SessionID:     sessID,
		CorrelationID: "talk-1",
		TargetID:      informantID,
	})
	if len(rec.states) == 0 {
		t.Fatalf("expected dialogue to open, rejects=%+v", rec.rejects)
	}
	dlgSessionID := rec.states[len(rec.states)-1].DialogueSessionID
	if rec.states[len(rec.states)-1].IsTerminal {
		t.Fatalf("expected non-terminal dialogue on informant")
	}

	// Tick for 5 seconds while dialogue is open — NPC must stay paused and dialogue must NOT end out_of_range.
	for i := 0; i < 50; i++ {
		now = now.Add(100 * time.Millisecond)
		g.step(0.1)
	}
	if infTr.Position.Sub(movingPos).Length() > 1e-4 {
		t.Fatalf("expected NPC to stay paused during dialogue, paused=%+v now=%+v", movingPos, infTr.Position)
	}
	if len(rec.ended) != 0 {
		t.Fatalf("expected dialogue to remain open, ended=%+v", rec.ended)
	}

	// Close dialogue: stays paused during grace, then resumes patrolling.
	g.router.handleDialogueClose(gameevents.DialogueCloseRequested{
		SessionID:         sessID,
		CorrelationID:     "close-1",
		DialogueSessionID: dlgSessionID,
	})
	for i := 0; i < 15; i++ {
		now = now.Add(100 * time.Millisecond)
		g.step(0.1)
	}
	if infTr.Position.Sub(movingPos).Length() > 1e-4 {
		t.Fatalf("expected NPC to remain paused during 2s grace period")
	}
	for i := 0; i < 20; i++ {
		now = now.Add(100 * time.Millisecond)
		g.step(0.1)
	}
	if infTr.Position.Sub(movingPos).Length() <= 0.1 {
		t.Fatalf("expected NPC to resume walking after dialogue close + grace, paused=%+v now=%+v", movingPos, infTr.Position)
	}
}

func TestNPCRoutine_DisconnectReleasesLocksAndEmptyStageSleeps(t *testing.T) {
	g, _, _, sessID, _, s := setupDialogueGame(t, 0)
	now := time.Unix(2000, 0)
	g.sys.npcRoutine.SetClock(func() time.Time { return now })

	npcID := uuid.New()
	npcStart := spatial.Vec3{X: 10, Y: 0, Z: 10}
	s.SpawnEntity(npcID, "MerchantTest", stage.EntityNPC, "/characters/humanoids/townsfolk/market_merchant", spatial.NewTransform(npcStart))
	ecs.Set(s.ECS, npcID, stage.MovementComponent{Speed: 2.5})
	ecs.Set(s.ECS, npcID, stage.NPCRoutineComponent{
		Mode:       stage.NPCRoutineLocalShift,
		HomeRadius: 4.0,
		PauseGrace: stage.Duration(1 * time.Second),
	})

	sess, _ := g.sessions.getBySession(sessID)
	g.sys.npcRoutine.RefreshTimedLock(s, npcID, sess.player.EntityID, npc.MerchantPauseDuration)
	g.cleanupCombatForDepartedPlayer(s, sess.player.EntityID, nil)

	lock, ok := ecs.Get[stage.NPCInteractionLockComponent](s.ECS, npcID)
	if ok && lock.HasActiveLocks(now) {
		t.Fatalf("expected departing player lock to be released immediately")
	}

	// Remove player so stage becomes empty; NPC must sleep and not advance.
	s.RemovePlayer(sess.player.ID)
	if s.IsActive() {
		t.Fatal("expected stage to be inactive with 0 players")
	}
	npcTr, _ := ecs.Get[spatial.Transform](s.ECS, npcID)
	for i := 0; i < 60; i++ {
		now = now.Add(100 * time.Millisecond)
		g.step(0.1)
	}
	if npcTr.Position != npcStart {
		t.Fatalf("expected empty-stage NPC to sleep, start=%+v now=%+v", npcStart, npcTr.Position)
	}
}
