package world_test

import (
	"math"
	"testing"

	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/game/ecs"
	"github.com/LCmaster/freelands/server/internal/game/spatial"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/game/systems/world"
	"github.com/LCmaster/freelands/server/internal/item"
)

func loadCoastalStageForSystems(t *testing.T) *stage.Stage {
	t.Helper()
	itemCatalog, err := item.LoadCatalog("../../../../data")
	if err != nil {
		t.Fatalf("item.LoadCatalog failed: %v", err)
	}
	stageCatalog, err := stage.LoadCatalog("../../../../data", itemCatalog)
	if err != nil {
		t.Fatalf("stage.LoadCatalog failed: %v", err)
	}
	coastal, err := stageCatalog.ResolveStage("coastal_town_square")
	if err != nil {
		t.Fatalf("ResolveStage(coastal_town_square) failed: %v", err)
	}
	return coastal
}

func TestMovementCoastalMultiTierAndObstacles(t *testing.T) {
	s := loadCoastalStageForSystems(t)
	move := world.NewMovement()

	p := &stage.Player{
		Character: character.Character{
			ID:   character.NewCharacterID(),
			Name: "Runner",
			Attributes: character.CharacterAttributes{
				Vigor: 10, Might: 10, Quickness: 10, Acuity: 10, Resolve: 10,
			},
		},
	}
	eid := s.AddPlayer(p, stage.DefaultSpawnPoint)
	if eid == [16]byte{} {
		t.Fatal("AddPlayer failed")
	}

	// Walk from Tier 2 default spawn (0, 3, -0.5) up Sanctuary Stairs to Hall of Contemplation entrance (0, 6, -28.0).
	tier3Y := 6.0
	if err := move.Move(s, eid, 0.0, -28.0, &tier3Y); err != nil {
		t.Fatalf("Move to Tier 3 failed: %v", err)
	}
	for range 300 {
		move.Tick(s, 0.05)
	}
	tr, _ := ecs.Get[spatial.Transform](s.ECS, eid)
	if math.Abs(tr.Position.Y-6.0) > 0.05 {
		t.Fatalf("expected player on Tier 3 (Y=6.0), got pos=%+v", tr.Position)
	}
	if math.Hypot(tr.Position.X-0.0, tr.Position.Z-(-28.0)) > 0.5 {
		t.Fatalf("expected player near Hall entrance, got pos=%+v", tr.Position)
	}

	// Click inside The Inn within the snap radius: should snap to nearest walkable porch/doorway cell and NOT clip inside.
	innY := 3.0
	if err := move.Move(s, eid, -16.5, -8.5, &innY); err != nil {
		t.Fatalf("Move targeting inside Inn wall should snap to walkable doorway/porch, got err=%v", err)
	}
	for range 400 {
		move.Tick(s, 0.05)
		cur, _ := ecs.Get[spatial.Transform](s.ECS, eid)
		if blocked, _ := s.Collision.CheckCylinder(cur.Position, spatial.DefaultActorRadius, spatial.DefaultActorHeight); blocked {
			t.Fatalf("player clipped into static collider at %+v", cur.Position)
		}
	}
	tr, _ = ecs.Get[spatial.Transform](s.ECS, eid)
	if math.Abs(tr.Position.Y-3.0) > 0.05 {
		t.Fatalf("expected player back on Tier 2 (Y=3.0), got %+v", tr.Position)
	}

	// Walk all the way down Central Stairs to Tier 1 East Forest Gate inside (36.5, 0, -2.0).
	tier1Y := 0.0
	if err := move.Move(s, eid, 36.5, -2.0, &tier1Y); err != nil {
		t.Fatalf("Move to East Forest Gate inside failed: %v", err)
	}
	for range 600 {
		move.Tick(s, 0.05)
		cur, _ := ecs.Get[spatial.Transform](s.ECS, eid)
		if blocked, _ := s.Collision.CheckCylinder(cur.Position, spatial.DefaultActorRadius, spatial.DefaultActorHeight); blocked {
			t.Fatalf("player clipped into static collider en route to East Forest Gate at %+v", cur.Position)
		}
	}
	tr, _ = ecs.Get[spatial.Transform](s.ECS, eid)
	if math.Abs(tr.Position.Y-0.0) > 0.05 {
		t.Fatalf("expected player on Tier 1 (Y=0.0), got %+v", tr.Position)
	}
	if math.Hypot(tr.Position.X-36.5, tr.Position.Z-(-2.0)) > 0.75 {
		t.Fatalf("expected player near East Forest Gate inside, got pos=%+v", tr.Position)
	}
}
