package systems

import (
	"errors"
	"math"
	"testing"
	"time"

	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/item"
	"github.com/LCmaster/freelands/server/internal/progression"
	"github.com/google/uuid"
)

func TestResourceRegenStaminaDelayFocusAndSustainedDrain(t *testing.T) {
	cat, err := progression.LoadCatalog("../../../../data")
	if err != nil {
		t.Fatalf("LoadCatalog: %v", err)
	}
	now := time.Unix(1000, 0)
	var deactivated []progression.TechniqueID
	regen := NewResourceRegen(cat)
	regen.Now = func() time.Time { return now }
	regen.OnSustainedDeactivated = func(_ *stage.Stage, _ stage.EntityID, techID progression.TechniqueID) {
		deactivated = append(deactivated, techID)
	}

	s := stage.New(stage.NewStageID(), "test", "Test", 40, 40, nil, nil)
	p := &stage.Player{
		Character: character.Character{
			ID:         character.NewCharacterID(),
			Attributes: character.CharacterAttributes{Vigor: 10, Might: 10, Quickness: 10, Acuity: 10, Resolve: 10},
		},
		EntityID: uuid.New(),
		Progression: progression.NewCharacterState(),
	}
	p.Progression.Loadout = []progression.TechniqueID{"/unarmed/steadfast_breath"}
	p.Progression.ActiveSustained["/unarmed/steadfast_breath"] = true
	s.Players[p.ID] = p
	s.ECS.CreateEntity(p.EntityID)
	stage.Set(s.ECS, p.EntityID, stage.HealthComponent{Current: 100, Maximum: 100})
	stage.Set(s.ECS, p.EntityID, stage.StaminaComponent{
		Current:       50,
		Maximum:       100,
		Regen:         10,
		RegenResumeAt: now.Add(StaminaRegenDelay),
	})
	stage.Set(s.ECS, p.EntityID, stage.FocusComponent{Current: 10, Maximum: 100, Regen: 2.5})
	stage.Set(s.ECS, p.EntityID, stage.ProgressionComponent{State: p.Progression.Clone()})

	// During 1.5s delay, Stamina does not regenerate, while Focus drains by net (2.5 - 4.5 = -2.0/s).
	regen.Tick(s, 1.0)
	sc, _ := stage.Get[stage.StaminaComponent](s.ECS, p.EntityID)
	fc, _ := stage.Get[stage.FocusComponent](s.ECS, p.EntityID)
	if sc.Current != 50 {
		t.Fatalf("expected Stamina held at 50 during delay, got %d", sc.Current)
	}
	if fc.Current != 8 {
		t.Fatalf("expected Focus drained to 8, got %d", fc.Current)
	}

	// After delay passes, Steadfast Breath boosts Stamina regen by +35% (13.5/s -> +27 over 2s).
	now = now.Add(2 * time.Second)
	regen.Tick(s, 2.0)
	sc, _ = stage.Get[stage.StaminaComponent](s.ECS, p.EntityID)
	if sc.Current != 77 {
		t.Fatalf("expected Stamina 77 (50 + 27 boosted regen), got %d", sc.Current)
	}

	// Draining Focus to 0 auto-deactivates Steadfast Breath.
	regen.Tick(s, 8.0)
	fc, _ = stage.Get[stage.FocusComponent](s.ECS, p.EntityID)
	prog, _ := stage.Get[stage.ProgressionComponent](s.ECS, p.EntityID)
	if fc.Current != 0 {
		t.Fatalf("expected Focus clamped to 0, got %d", fc.Current)
	}
	if prog.State.ActiveSustained["/unarmed/steadfast_breath"] {
		t.Fatal("expected Steadfast Breath auto-deactivated at 0 Focus")
	}
	if len(deactivated) != 1 || deactivated[0] != "/unarmed/steadfast_breath" {
		t.Fatalf("expected OnSustainedDeactivated callback, got %v", deactivated)
	}
}

func TestTechniqueQueueFallbackMendAndPassive(t *testing.T) {
	cat, err := progression.LoadCatalog("../../../../data")
	if err != nil {
		t.Fatalf("LoadCatalog: %v", err)
	}
	items, err := item.LoadCatalog("../../../../data")
	if err != nil {
		t.Fatalf("item.LoadCatalog: %v", err)
	}
	now := time.Unix(2000, 0)
	techSys := NewTechnique()
	techSys.Now = func() time.Time { return now }

	s := stage.New(stage.NewStageID(), "test", "Test", 40, 40, nil, nil)
	s.ItemCatalog = items
	s.Events = stage.NewEventBus()
	var lastDmg stage.DamageEvent
	stage.On(s.Events, func(evt stage.DamageEvent) {
		lastDmg = evt
	})
	s.Events.Seal()

	p := &stage.Player{
		Character: character.Character{
			ID:         character.NewCharacterID(),
			Attributes: character.CharacterAttributes{Vigor: 10, Might: 10, Quickness: 10, Acuity: 15, Resolve: 10},
		},
		EntityID:    uuid.New(),
		Progression: progression.NewCharacterState(),
	}
	p.Progression.Loadout = []progression.TechniqueID{
		"/blades/quick_slash",
		"/blades/edge_alignment",
		"/restoration/mend",
	}
	s.Players[p.ID] = p
	s.ECS.CreateEntity(p.EntityID)
	stage.Set(s.ECS, p.EntityID, stage.IdentityComponent{Kind: stage.EntityPlayer, Name: "Hero"})
	stage.Set(s.ECS, p.EntityID, stage.Transform{Position: stage.Vec3{X: 1, Z: 1}})
	stage.Set(s.ECS, p.EntityID, stage.AttributesComponent{Vigor: 10, Might: 10, Quickness: 10, Acuity: 15, Resolve: 10})
	stage.Set(s.ECS, p.EntityID, stage.DisciplinesComponent{Disciplines: progression.Disciplines{Blades: 0, Restoration: 0}})
	stage.Set(s.ECS, p.EntityID, stage.HealthComponent{Current: 40, Maximum: 100})
	stage.Set(s.ECS, p.EntityID, stage.StaminaComponent{Current: 100, Maximum: 100, Regen: 10})
	stage.Set(s.ECS, p.EntityID, stage.FocusComponent{Current: 100, Maximum: 100, Regen: 2.5})
	stage.Set(s.ECS, p.EntityID, stage.ProgressionComponent{State: p.Progression.Clone()})

	// Equip sword (blades).
	swordDef, _ := items.Get("/weapons/worn_shortsword")
	eq := stage.NewEquipment()
	_ = eq.SetEntry(item.EquipmentMainHandSlot, stage.ItemEntry{
		DefinitionID: swordDef.ID,
		InstanceID:   item.NewItemID(),
		Quantity:     1,
	}, items)
	stage.Set(s.ECS, p.EntityID, eq)

	// Passive cannot be manually activated.
	if _, err := techSys.Use(s, p, cat, "/blades/edge_alignment"); !errors.Is(err, ErrTechniquePassiveNotUsable) {
		t.Fatalf("expected ErrTechniquePassiveNotUsable, got %v", err)
	}

	// Queue Quick Slash -> toggle cancel -> queue again.
	res, err := techSys.Use(s, p, cat, "/blades/quick_slash")
	if err != nil || !res.Queued {
		t.Fatalf("expected Quick Slash queued, got (%+v, %v)", res, err)
	}
	res, err = techSys.Use(s, p, cat, "/blades/quick_slash")
	if err != nil || res.Queued {
		t.Fatalf("expected second press to cancel Quick Slash queue, got (%+v, %v)", res, err)
	}
	if _, err := techSys.Use(s, p, cat, "/blades/quick_slash"); err != nil {
		t.Fatalf("re-queue Quick Slash: %v", err)
	}

	// Mend executes immediately, scales with Acuity 15 (+10% potency -> round(25 * 1.1) = 28).
	healRes, err := techSys.Use(s, p, cat, "/restoration/mend")
	if err != nil || healRes.RestoredHealth != 28 {
		t.Fatalf("expected Mend restoring 28 HP (Acuity 15), got (%+v, %v)", healRes, err)
	}
	hc, _ := stage.Get[stage.HealthComponent](s.ECS, p.EntityID)
	fc, _ := stage.Get[stage.FocusComponent](s.ECS, p.EntityID)
	if hc.Current != 68 || fc.Current != 80 {
		t.Fatalf("expected HP=68 Focus=80 after Mend, got HP=%d Focus=%d", hc.Current, fc.Current)
	}
	if _, err := techSys.Use(s, p, cat, "/restoration/mend"); !errors.Is(err, ErrTechniqueOnCooldown) {
		t.Fatalf("expected Mend on cooldown, got %v", err)
	}

	// Attack system applies Edge Alignment passive (+10%) + Quick Slash (1.35x) and deducts Stamina.
	target := s.ECS.CreateEntity(uuid.New())
	stage.Set(s.ECS, target, stage.Transform{Position: stage.Vec3{X: 2, Z: 1}})
	stage.Set(s.ECS, target, stage.AttackableComponent{})
	stage.Set(s.ECS, target, stage.InteractableComponent{Action: stage.ActionTargetAttack, Label: "Attack", Range: 3})

	attackSys := &Attack{Catalog: cat, TechniqueSys: techSys}
	var failMsg string
	attackSys.OnQueuedTechniqueFailed = func(_ *stage.Stage, _ stage.EntityID, _ progression.TechniqueID, reason string) {
		failMsg = reason
	}
	if err := attackSys.Attack(s, p.EntityID, target); err != nil {
		t.Fatalf("Attack: %v", err)
	}
	stage.Set(s.ECS, p.EntityID, stage.AttackCooldownComponent{LastAttackedAt: time.Now().Add(-5 * time.Second)})
	attackSys.Tick(s, 0.05)
	s.Events.Flush()

	// Worn shortsword base 14 * (1 + 0.10 passive) * 1.35 Quick Slash = 20.79
	if math.Abs(lastDmg.RawAmount-20.79) > 0.05 {
		t.Fatalf("expected boosted swing ~20.79, got %v", lastDmg.RawAmount)
	}
	sc, _ := stage.Get[stage.StaminaComponent](s.ECS, p.EntityID)
	if sc.Current != 85 {
		t.Fatalf("expected Stamina deducted to 85, got %d", sc.Current)
	}

	// Low stamina fallback: queue Quick Slash, drain stamina, swing falls back to normal auto-attack.
	now = now.Add(5 * time.Second)
	if _, err := techSys.Use(s, p, cat, "/blades/quick_slash"); err != nil {
		t.Fatalf("queue Quick Slash for fallback test: %v", err)
	}
	sc.Current = 5
	stage.Set(s.ECS, p.EntityID, stage.AttackCooldownComponent{LastAttackedAt: time.Now().Add(-5 * time.Second)})
	attackSys.Tick(s, 0.05)
	s.Events.Flush()

	if failMsg == "" {
		t.Fatal("expected fallback failure message when stamina insufficient")
	}
	if math.Abs(lastDmg.RawAmount-15.4) > 0.05 {
		t.Fatalf("expected fallback normal swing 14*1.1=15.4, got %v", lastDmg.RawAmount)
	}
	sc, _ = stage.Get[stage.StaminaComponent](s.ECS, p.EntityID)
	if sc.Current != 5 {
		t.Fatalf("expected stamina untouched on fallback, got %d", sc.Current)
	}
}
