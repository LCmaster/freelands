package systems

import (
	"errors"
	"math"
	"testing"
	"time"

	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/game/ecs"
	"github.com/LCmaster/freelands/server/internal/game/spatial"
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
	regen.OnSustainedDeactivated = func(_ *stage.Stage, _ ecs.EntityID, techID progression.TechniqueID) {
		deactivated = append(deactivated, techID)
	}

	s := stage.New(stage.NewStageID(), "test", "Test", 40, 40, nil, nil)
	p := &stage.Player{
		Character: character.Character{
			ID:         character.NewCharacterID(),
			Attributes: character.CharacterAttributes{Vigor: 10, Might: 10, Quickness: 10, Acuity: 10, Resolve: 10},
		},
		EntityID:    uuid.New(),
		Progression: progression.NewCharacterState(),
	}
	p.Progression.Loadout = []progression.TechniqueID{"/unarmed/steadfast_breath"}
	p.Progression.ActiveSustained["/unarmed/steadfast_breath"] = true
	s.Players[p.ID] = p
	s.ECS.CreateEntity(p.EntityID)
	ecs.Set(s.ECS, p.EntityID, stage.HealthComponent{Current: 100, Maximum: 100})
	ecs.Set(s.ECS, p.EntityID, stage.StaminaComponent{
		Current:       50,
		Maximum:       100,
		Regen:         10,
		RegenResumeAt: now.Add(StaminaRegenDelay),
	})
	ecs.Set(s.ECS, p.EntityID, stage.FocusComponent{Current: 10, Maximum: 100, Regen: 2.5})
	ecs.Set(s.ECS, p.EntityID, stage.ProgressionComponent{State: p.Progression.Clone()})

	// During 1.5s delay, Stamina does not regenerate, while Focus drains by net (2.5 - 4.5 = -2.0/s).
	regen.Tick(s, 1.0)
	sc, _ := ecs.Get[stage.StaminaComponent](s.ECS, p.EntityID)
	fc, _ := ecs.Get[stage.FocusComponent](s.ECS, p.EntityID)
	if sc.Current != 50 {
		t.Fatalf("expected Stamina held at 50 during delay, got %d", sc.Current)
	}
	if fc.Current != 8 {
		t.Fatalf("expected Focus drained to 8, got %d", fc.Current)
	}

	// After delay passes, Steadfast Breath boosts Stamina regen by +35% (13.5/s -> +27 over 2s).
	now = now.Add(2 * time.Second)
	regen.Tick(s, 2.0)
	sc, _ = ecs.Get[stage.StaminaComponent](s.ECS, p.EntityID)
	if sc.Current != 77 {
		t.Fatalf("expected Stamina 77 (50 + 27 boosted regen), got %d", sc.Current)
	}

	// Draining Focus to 0 auto-deactivates Steadfast Breath.
	regen.Tick(s, 8.0)
	fc, _ = ecs.Get[stage.FocusComponent](s.ECS, p.EntityID)
	prog, _ := ecs.Get[stage.ProgressionComponent](s.ECS, p.EntityID)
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
	ecs.Set(s.ECS, p.EntityID, stage.IdentityComponent{Kind: stage.EntityPlayer, Name: "Hero"})
	ecs.Set(s.ECS, p.EntityID, spatial.Transform{Position: spatial.Vec3{X: 1, Z: 1}})
	ecs.Set(s.ECS, p.EntityID, stage.AttributesComponent{Vigor: 10, Might: 10, Quickness: 10, Acuity: 15, Resolve: 10})
	ecs.Set(s.ECS, p.EntityID, stage.DisciplinesComponent{Disciplines: progression.Disciplines{Blades: 0, Restoration: 0}})
	ecs.Set(s.ECS, p.EntityID, stage.HealthComponent{Current: 40, Maximum: 100})
	ecs.Set(s.ECS, p.EntityID, stage.StaminaComponent{Current: 100, Maximum: 100, Regen: 10})
	ecs.Set(s.ECS, p.EntityID, stage.FocusComponent{Current: 100, Maximum: 100, Regen: 2.5})
	ecs.Set(s.ECS, p.EntityID, stage.ProgressionComponent{State: p.Progression.Clone()})

	// Equip sword (blades).
	swordDef, _ := items.Get("/weapons/worn_shortsword")
	eq := stage.NewEquipment()
	_ = eq.SetEntry(item.EquipmentMainHandSlot, stage.ItemEntry{
		DefinitionID: swordDef.ID,
		Quantity:     1,
	}, items)
	ecs.Set(s.ECS, p.EntityID, eq)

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
	hc, _ := ecs.Get[stage.HealthComponent](s.ECS, p.EntityID)
	fc, _ := ecs.Get[stage.FocusComponent](s.ECS, p.EntityID)
	if hc.Current != 68 || fc.Current != 80 {
		t.Fatalf("expected HP=68 Focus=80 after Mend, got HP=%d Focus=%d", hc.Current, fc.Current)
	}
	if _, err := techSys.Use(s, p, cat, "/restoration/mend"); !errors.Is(err, ErrTechniqueOnCooldown) {
		t.Fatalf("expected Mend on cooldown, got %v", err)
	}

	// Attack system applies Edge Alignment passive (+10%) + Quick Slash (1.35x) and deducts Stamina.
	target := s.ECS.CreateEntity(uuid.New())
	ecs.Set(s.ECS, target, spatial.Transform{Position: spatial.Vec3{X: 2, Z: 1}})
	ecs.Set(s.ECS, target, stage.AttackableComponent{})
	ecs.Set(s.ECS, target, stage.InteractableComponent{Action: stage.ActionTargetAttack, Label: "Attack", Range: 3})

	attackSys := &Attack{Catalog: cat, TechniqueSys: techSys}
	var failMsg string
	attackSys.OnQueuedTechniqueFailed = func(_ *stage.Stage, _ ecs.EntityID, _ progression.TechniqueID, reason string) {
		failMsg = reason
	}
	if err := attackSys.Attack(s, p.EntityID, target); err != nil {
		t.Fatalf("Attack: %v", err)
	}
	ecs.Set(s.ECS, p.EntityID, stage.AttackCooldownComponent{LastAttackedAt: time.Now().Add(-5 * time.Second)})
	attackSys.Tick(s, 0.05)
	s.Events.Flush()

	// Worn shortsword base 14 * (1 + 0.10 passive) * 1.35 Quick Slash = 20.79
	if math.Abs(lastDmg.RawAmount-20.79) > 0.05 {
		t.Fatalf("expected boosted swing ~20.79, got %v", lastDmg.RawAmount)
	}
	sc, _ := ecs.Get[stage.StaminaComponent](s.ECS, p.EntityID)
	if sc.Current != 85 {
		t.Fatalf("expected Stamina deducted to 85, got %d", sc.Current)
	}

	// Low stamina fallback: queue Quick Slash, drain stamina, swing falls back to normal auto-attack.
	now = now.Add(5 * time.Second)
	if _, err := techSys.Use(s, p, cat, "/blades/quick_slash"); err != nil {
		t.Fatalf("queue Quick Slash for fallback test: %v", err)
	}
	sc.Current = 5
	ecs.Set(s.ECS, p.EntityID, stage.AttackCooldownComponent{LastAttackedAt: time.Now().Add(-5 * time.Second)})
	attackSys.Tick(s, 0.05)
	s.Events.Flush()

	if failMsg == "" {
		t.Fatal("expected fallback failure message when stamina insufficient")
	}
	if math.Abs(lastDmg.RawAmount-15.4) > 0.05 {
		t.Fatalf("expected fallback normal swing 14*1.1=15.4, got %v", lastDmg.RawAmount)
	}
	sc, _ = ecs.Get[stage.StaminaComponent](s.ECS, p.EntityID)
	if sc.Current != 5 {
		t.Fatalf("expected stamina untouched on fallback, got %d", sc.Current)
	}
}

func TestTechniqueCostReductionsAndRestorationHealingMastery(t *testing.T) {
	cat, err := progression.LoadCatalog("../../../../data")
	if err != nil {
		t.Fatalf("LoadCatalog: %v", err)
	}
	now := time.Unix(3000, 0)
	techSys := NewTechnique()
	techSys.Now = func() time.Time { return now }

	s := stage.New(stage.NewStageID(), "test", "Test", 40, 40, nil, nil)
	p := &stage.Player{
		Character: character.Character{
			ID:         character.NewCharacterID(),
			Attributes: character.CharacterAttributes{Vigor: 10, Might: 10, Quickness: 10, Acuity: 20, Resolve: 10},
		},
		EntityID:    uuid.New(),
		Progression: progression.NewCharacterState(),
	}
	p.Progression.Loadout = []progression.TechniqueID{"/blades/quick_slash", "/unarmed/palm_strike", "/restoration/mend"}
	s.Players[p.ID] = p
	s.ECS.CreateEntity(p.EntityID)
	ecs.Set(s.ECS, p.EntityID, stage.HealthComponent{Current: 100, Maximum: 100})
	ecs.Set(s.ECS, p.EntityID, stage.StaminaComponent{Current: 100, Maximum: 100, Regen: 10})
	ecs.Set(s.ECS, p.EntityID, stage.FocusComponent{Current: 100, Maximum: 100, Regen: 2.5})
	ecs.Set(s.ECS, p.EntityID, stage.AttributesComponent{Vigor: 10, Might: 10, Quickness: 10, Acuity: 20, Resolve: 10})
	ecs.Set(s.ECS, p.EntityID, stage.DisciplinesComponent{Disciplines: progression.Disciplines{
		Blades:      999,
		Unarmed:     999,
		Restoration: 999,
	}})
	ecs.Set(s.ECS, p.EntityID, stage.ProgressionComponent{State: p.Progression.Clone()})

	// Full-health Mend returns RestoredHealth == 0 (never awards Restoration).
	fullHeal, err := techSys.Use(s, p, cat, "/restoration/mend")
	if err != nil || fullHeal.RestoredHealth != 0 {
		t.Fatalf("expected full-health Mend RestoredHealth=0, got (%+v, %v)", fullHeal, err)
	}
	// Restoration 999 gives -25% Focus cost (20 * 0.75 = 15 -> 85 remaining).
	fc, _ := ecs.Get[stage.FocusComponent](s.ECS, p.EntityID)
	if fc.Current != 85 {
		t.Fatalf("expected Focus 85 after -25%% discount on Mend, got %d", fc.Current)
	}

	// Injured Mend stacks Restoration +35% additively with Acuity 20 (+20%): round(25 * 1.55) = 39.
	now = now.Add(10 * time.Second)
	hc, _ := ecs.Get[stage.HealthComponent](s.ECS, p.EntityID)
	hc.Current = 20
	healRes, err := techSys.Use(s, p, cat, "/restoration/mend")
	if err != nil || healRes.RestoredHealth != 39 {
		t.Fatalf("expected Mend restoring 39 HP (additive Acuity+Restoration), got (%+v, %v)", healRes, err)
	}

	// Blades 999 Quick Slash costs round(15 * 0.75) = 11 Stamina.
	progCmp, _ := ecs.Get[stage.ProgressionComponent](s.ECS, p.EntityID)
	progCmp.State.QueuedTechnique = &progression.QueuedTechnique{TechniqueID: "/blades/quick_slash", ExpiresAt: now.Add(5 * time.Second)}
	_, _, consumed, _, failReason := techSys.ConsumeQueuedWeaponStrike(s, p.EntityID, cat, progression.DisciplineBlades)
	if !consumed || failReason != "" {
		t.Fatalf("expected Quick Slash consumed, got consumed=%v reason=%q", consumed, failReason)
	}
	sc, _ := ecs.Get[stage.StaminaComponent](s.ECS, p.EntityID)
	if sc.Current != 89 {
		t.Fatalf("expected Stamina 89 (100 - 11), got %d", sc.Current)
	}

	// Unarmed 999 Palm Strike costs round(14 * 0.75) = 11 Stamina (10.5 rounds to 11).
	progCmp.State.QueuedTechnique = &progression.QueuedTechnique{TechniqueID: "/unarmed/palm_strike", ExpiresAt: now.Add(5 * time.Second)}
	_, _, consumed, _, failReason = techSys.ConsumeQueuedWeaponStrike(s, p.EntityID, cat, progression.DisciplineUnarmed)
	if !consumed || failReason != "" {
		t.Fatalf("expected Palm Strike consumed, got consumed=%v reason=%q", consumed, failReason)
	}
	sc, _ = ecs.Get[stage.StaminaComponent](s.ECS, p.EntityID)
	if sc.Current != 78 {
		t.Fatalf("expected Stamina 78 (89 - 11), got %d", sc.Current)
	}
}

func TestSetSustainedValidationReactiveAndActiveEffectTick(t *testing.T) {
	cat, err := progression.LoadCatalog("../../../../data")
	if err != nil {
		t.Fatalf("LoadCatalog: %v", err)
	}
	// Register a synthetic reactive technique (test-only) to verify explicit rejection.
	cat.Techniques["/blades/test_reactive"] = progression.TechniqueDef{
		ID:            "/blades/test_reactive",
		Name:          "Test Reactive",
		DisciplineIDs: []progression.DisciplineID{progression.DisciplineBlades},
		Lifecycle:     progression.LifecycleReactive,
		Resource:      progression.ResourceStamina,
		Effect:        &progression.TechniqueEffectDef{Kind: progression.EffectWeaponStrike, DamageMultiplier: 1.2},
	}

	now := time.Unix(4000, 0)
	var changedCount int
	techSys := NewTechnique()
	techSys.Now = func() time.Time { return now }
	techSys.OnProgressionChanged = func(_ *stage.Stage, _ ecs.EntityID) {
		changedCount++
	}

	s := stage.New(stage.NewStageID(), "test", "Test", 40, 40, nil, nil)
	p := &stage.Player{
		Character:   character.Character{ID: character.NewCharacterID()},
		EntityID:    uuid.New(),
		Progression: progression.NewCharacterState(),
	}
	p.Progression.Loadout = []progression.TechniqueID{"/unarmed/steadfast_breath", "/blades/test_reactive"}
	s.Players[p.ID] = p
	s.ECS.CreateEntity(p.EntityID)
	ecs.Set(s.ECS, p.EntityID, stage.HealthComponent{Current: 100, Maximum: 100})
	ecs.Set(s.ECS, p.EntityID, stage.FocusComponent{Current: 0, Maximum: 100, Regen: 2.5})
	ecs.Set(s.ECS, p.EntityID, stage.ProgressionComponent{State: p.Progression.Clone()})

	// Reactive technique rejected cleanly.
	if _, err := techSys.Use(s, p, cat, "/blades/test_reactive"); !errors.Is(err, ErrTechniqueReactiveNotImplemented) {
		t.Fatalf("expected ErrTechniqueReactiveNotImplemented, got %v", err)
	}

	// Activation at 0 Focus fails without modifying state or starting cooldown.
	if _, err := techSys.SetSustained(s, p, cat, "/unarmed/steadfast_breath", true); !errors.Is(err, ErrTechniqueInsufficientFocus) {
		t.Fatalf("expected ErrTechniqueInsufficientFocus, got %v", err)
	}
	progCmp, _ := ecs.Get[stage.ProgressionComponent](s.ECS, p.EntityID)
	if progCmp.State.ActiveSustained["/unarmed/steadfast_breath"] || !progCmp.State.Cooldowns["/unarmed/steadfast_breath"].IsZero() {
		t.Fatalf("failed activation must leave state untouched, got %+v", progCmp.State)
	}

	// Activate with Focus > 0 -> succeeds and starts 2s cooldown.
	fc, _ := ecs.Get[stage.FocusComponent](s.ECS, p.EntityID)
	fc.Current = 20
	res, err := techSys.SetSustained(s, p, cat, "/unarmed/steadfast_breath", true)
	if err != nil || !res.Active || res.CooldownMs != 2000 {
		t.Fatalf("expected sustained active with 2000ms CD, got (%+v, %v)", res, err)
	}

	// Idempotent activation does not reset state or error.
	res, err = techSys.SetSustained(s, p, cat, "/unarmed/steadfast_breath", true)
	if err != nil || !res.Active || res.CooldownMs != 0 {
		t.Fatalf("expected idempotent activation no-op, got (%+v, %v)", res, err)
	}

	// Deactivation succeeds immediately even while on cooldown, and does not extend cooldown.
	res, err = techSys.SetSustained(s, p, cat, "/unarmed/steadfast_breath", false)
	if err != nil || res.Active || res.CooldownMs != 0 {
		t.Fatalf("expected immediate deactivation without new CD, got (%+v, %v)", res, err)
	}

	// Re-activation during cooldown is rejected.
	if _, err := techSys.SetSustained(s, p, cat, "/unarmed/steadfast_breath", true); !errors.Is(err, ErrTechniqueOnCooldown) {
		t.Fatalf("expected ErrTechniqueOnCooldown on rapid re-activation, got %v", err)
	}

	// ActiveTechniqueEffect survives loadout change and expires via Technique.Tick.
	progCmp.State.ActiveEffects = []progression.ActiveTechniqueEffect{
		{TechniqueID: "/unarmed/steadfast_breath", RemainingMs: 150},
	}
	progCmp.State.ApplyLoadout(nil)
	if len(progCmp.State.ActiveEffects) != 1 {
		t.Fatalf("expected ActiveEffects independent of loadout, got %+v", progCmp.State.ActiveEffects)
	}
	techSys.Tick(s, 0.1)
	if changedCount != 0 || len(progCmp.State.ActiveEffects) != 1 || progCmp.State.ActiveEffects[0].RemainingMs != 50 {
		t.Fatalf("expected 50ms remaining without callback, got count=%d effects=%+v", changedCount, progCmp.State.ActiveEffects)
	}
	techSys.Tick(s, 0.1)
	if changedCount != 1 || len(progCmp.State.ActiveEffects) != 0 {
		t.Fatalf("expected effect expired and callback fired, got count=%d effects=%+v", changedCount, progCmp.State.ActiveEffects)
	}
}
