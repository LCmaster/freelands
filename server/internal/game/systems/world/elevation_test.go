package world_test

import (
	"errors"
	"math"
	"testing"

	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/game/ecs"
	"github.com/LCmaster/freelands/server/internal/game/spatial"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/game/systems/combat"
	"github.com/LCmaster/freelands/server/internal/game/systems/items"
	"github.com/LCmaster/freelands/server/internal/item"
	"github.com/google/uuid"
)

func TestElevationAwareInteractionAttackAndLoot(t *testing.T) {
	s := loadCoastalStageForSystems(t)

	// Place actor on Tier 1 (Y=0) and target directly above on Tier 2 (Y=3).
	actorID := s.SpawnEntity(uuid.New(), "Actor", stage.EntityPlayer, "", spatial.NewTransform(spatial.Vec3{X: 0, Y: 0, Z: 6}))
	targetID := s.SpawnEntity(uuid.New(), "UpperNPC", stage.EntityNPC, "", spatial.NewTransform(spatial.Vec3{X: 0, Y: 3, Z: 6}))
	ecs.Set(s.ECS, targetID, stage.InteractableComponent{Action: stage.ActionNPCTalk, Label: "Talk", Range: 3.5})

	if err := s.ResolveInteractable(actorID, targetID, stage.ActionNPCTalk); !errors.Is(err, stage.ErrOutOfRange) {
		t.Fatalf("expected cross-tier ResolveInteractable to fail with ErrOutOfRange, got %v", err)
	}

	// Cross-tier melee attack must fail even with zero XZ separation.
	ecs.Set(s.ECS, targetID, stage.InteractableComponent{Action: stage.ActionTargetAttack, Label: "Attack", Range: 3.5})
	ecs.Set(s.ECS, targetID, stage.AttackableComponent{})
	ecs.Set(s.ECS, targetID, stage.HealthComponent{Current: 20, Maximum: 20})
	atk := combat.NewAttack()
	if err := atk.Attack(s, actorID, targetID); err == nil {
		t.Fatal("expected cross-tier Attack to be rejected")
	}

	// Dropping loot on Tier 2 (Y=3) must preserve Y=3 and not merge into a bag on Tier 1 (Y=0).
	loot := items.NewLoot()
	goldDef, ok := s.ItemCatalog.Get(item.ItemDefinitionID("/currency/gold_coin"))
	if !ok {
		for _, def := range s.ItemCatalog.ItemDefinitions {
			if def.IsStackable() {
				goldDef = def
				ok = true
				break
			}
		}
	}
	if !ok {
		t.Fatal("expected at least one stackable item definition in catalog")
	}

	// Dropping loot on stacked floors (Inn ground floor Y=0 beneath mezzanine Y=3.4)
	// must preserve elevation and not merge bags separated vertically.
	itemCatalog, err := item.LoadCatalog("../../../../data")
	if err != nil {
		t.Fatalf("item.LoadCatalog failed: %v", err)
	}
	stageCatalog, err := stage.LoadCatalog("../../../../data", itemCatalog)
	if err != nil {
		t.Fatalf("stage.LoadCatalog failed: %v", err)
	}
	inn, err := stageCatalog.ResolveStage("inn")
	if err != nil {
		t.Fatalf("ResolveStage(inn) failed: %v", err)
	}

	p1 := &stage.Player{Character: character.Character{ID: character.NewCharacterID(), Name: "Dropper1"}}
	p1.EntityID = inn.SpawnEntity(uuid.New(), "Dropper1", stage.EntityPlayer, "", spatial.NewTransform(spatial.Vec3{X: 2.2, Y: 0.0, Z: -9.2}))
	inv1 := stage.NewInventory(10)
	if _, _, err := inv1.AddStack(goldDef, 2); err != nil {
		t.Fatalf("AddStack failed: %v", err)
	}
	ecs.Set(inn.ECS, p1.EntityID, inv1)

	p2 := &stage.Player{Character: character.Character{ID: character.NewCharacterID(), Name: "Dropper2"}}
	p2.EntityID = inn.SpawnEntity(uuid.New(), "Dropper2", stage.EntityPlayer, "", spatial.NewTransform(spatial.Vec3{X: 2.2, Y: 3.4, Z: -9.2}))
	inv2 := stage.NewInventory(10)
	if _, _, err := inv2.AddStack(goldDef, 2); err != nil {
		t.Fatalf("AddStack failed: %v", err)
	}
	ecs.Set(inn.ECS, p2.EntityID, inv2)

	res1, _, err := loot.DropFromInventory(inn, p1, 0, 1)
	if err != nil {
		t.Fatalf("DropFromInventory ground floor failed: %v", err)
	}
	res2, _, err := loot.DropFromInventory(inn, p2, 0, 1)
	if err != nil {
		t.Fatalf("DropFromInventory mezzanine failed: %v", err)
	}
	if res1.BagID == res2.BagID {
		t.Fatal("expected bags separated by 3.4m vertically NOT to merge")
	}
	bag2Tr, _ := ecs.Get[spatial.Transform](inn.ECS, res2.BagID)
	if math.Abs(bag2Tr.Position.Y-3.4) > 0.05 {
		t.Fatalf("expected mezzanine loot bag at Y=3.4, got %+v", bag2Tr.Position)
	}
}
