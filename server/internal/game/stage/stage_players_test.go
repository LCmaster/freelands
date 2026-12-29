package stage_test

import (
	"math"
	"testing"

	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/game/ecs"
	"github.com/LCmaster/freelands/server/internal/game/spatial"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/progression"
	"github.com/google/uuid"
)

func TestAddAndRemovePlayerEntityLifecycle(t *testing.T) {
	s := &stage.Stage{
		ID:      stage.StageID(uuid.New()),
		Slug:    "test_stage",
		Name:    "Test Stage",
		Width:   40,
		Height:  40,
		Players: make(map[character.CharacterID]*stage.Player),
		SpawnPoints: map[stage.SpawnPointID]spatial.Transform{
			stage.DefaultSpawnPoint: {Position: spatial.Vec3{X: 10, Z: 10}},
		},
		ECS:    ecs.NewStore(),
		Events: stage.NewEventBus(),
	}

	ch, err := character.NewCharacter(
		character.AccountID(uuid.New()),
		"Aldric",
		character.CharacterAttributes{Vigor: 15, Might: 15, Quickness: 15, Acuity: 15, Resolve: 15},
	)
	if err != nil {
		t.Fatalf("NewCharacter failed: %v", err)
	}

	p := &stage.Player{Character: ch}
	eid1 := s.AddPlayer(p, stage.DefaultSpawnPoint)
	if eid1 == uuid.Nil {
		t.Fatal("expected non-nil entity ID from AddPlayer")
	}
	if eid1 == uuid.UUID(ch.ID) {
		t.Fatalf("expected ephemeral entity ID (%s) to differ from persistent character ID (%s)", eid1, ch.ID)
	}
	if p.EntityID != eid1 {
		t.Fatalf("expected Player.EntityID %s, got %s", eid1, p.EntityID)
	}
	if !s.ECS.HasEntity(eid1) {
		t.Fatalf("expected ECS to contain player entity %s", eid1)
	}

	s.RemovePlayer(ch.ID)
	if p.EntityID != uuid.Nil {
		t.Fatalf("expected Player.EntityID cleared on RemovePlayer, got %s", p.EntityID)
	}
	if s.ECS.HasEntity(eid1) {
		t.Fatalf("expected ECS entity %s destroyed on RemovePlayer", eid1)
	}
	if s.PlayerCount() != 0 {
		t.Fatalf("expected PlayerCount 0 after RemovePlayer, got %d", s.PlayerCount())
	}

	eid2 := s.AddPlayer(p, stage.DefaultSpawnPoint)
	if eid2 == uuid.Nil || eid2 == eid1 || eid2 == uuid.UUID(ch.ID) {
		t.Fatalf("expected fresh distinct entity ID on re-add, got eid2=%s (eid1=%s, charID=%s)", eid2, eid1, ch.ID)
	}
}

func TestDerivedResourcesAndAddPlayerHealthLifecycle(t *testing.T) {
	s := stage.New(stage.NewStageID(), "test", "Test", 40, 40, nil, nil)
	s.SetSpawnPoint(stage.DefaultSpawnPoint, spatial.NewTransform(spatial.Vec3{X: 10, Z: 10}))

	for _, tc := range []struct {
		attr        character.CharacterAttributes
		wantHealth  int32
		wantStamina int32
		wantStamReg float64
		wantFocus   int32
		wantFocReg  float64
	}{
		{attr: character.CharacterAttributes{Vigor: 10, Might: 20, Quickness: 15, Acuity: 15, Resolve: 15}, wantHealth: 100, wantStamina: 100, wantStamReg: 10.0, wantFocus: 120, wantFocReg: 3.0},
		{attr: character.CharacterAttributes{Vigor: 15, Might: 15, Quickness: 15, Acuity: 15, Resolve: 15}, wantHealth: 125, wantStamina: 110, wantStamReg: 11.0, wantFocus: 120, wantFocReg: 3.0},
		{attr: character.CharacterAttributes{Vigor: 25, Might: 15, Quickness: 15, Acuity: 10, Resolve: 10}, wantHealth: 175, wantStamina: 130, wantStamReg: 13.0, wantFocus: 100, wantFocReg: 2.5},
	} {
		ch, err := character.NewCharacter(
			character.AccountID(uuid.New()),
			"Char",
			tc.attr,
		)
		if err != nil {
			t.Fatalf("NewCharacter failed: %v", err)
		}
		a := ch.Attributes
		if got := character.MaxHealth(a.Vigor); got != tc.wantHealth {
			t.Fatalf("GetMaxHealth(vigor=%d) = %d, want %d", a.Vigor, got, tc.wantHealth)
		}
		if got := character.MaxStamina(a.Vigor); got != tc.wantStamina {
			t.Fatalf("GetMaxStamina(vigor=%d) = %d, want %d", a.Vigor, got, tc.wantStamina)
		}
		if got := character.StaminaRegenPerSec(a.Vigor); math.Abs(got-tc.wantStamReg) > 1e-9 {
			t.Fatalf("GetStaminaRegenPerSec(vigor=%d) = %v, want %v", a.Vigor, got, tc.wantStamReg)
		}
		if got := character.MaxFocus(a.Resolve); got != tc.wantFocus {
			t.Fatalf("GetMaxFocus(resolve=%d) = %d, want %d", a.Resolve, got, tc.wantFocus)
		}
		if got := character.FocusRegenPerSec(a.Resolve); math.Abs(got-tc.wantFocReg) > 1e-9 {
			t.Fatalf("GetFocusRegenPerSec(resolve=%d) = %v, want %v", a.Resolve, got, tc.wantFocReg)
		}
	}

	ch, err := character.NewCharacter(
		character.AccountID(uuid.New()),
		"Aldric",
		character.CharacterAttributes{Vigor: 15, Might: 16, Quickness: 14, Acuity: 17, Resolve: 13},
	)
	if err != nil {
		t.Fatalf("NewCharacter failed: %v", err)
	}

	// Dead player re-entering via AddPlayer (cross-stage respawn) must restore full health.
	deadPlayer := &stage.Player{
		Character: ch,
		Health:    stage.HealthComponent{Current: 0, Maximum: 125},
	}
	eid := s.AddPlayer(deadPlayer, stage.DefaultSpawnPoint)
	attr, ok := ecs.Get[stage.AttributesComponent](s.ECS, eid)
	if !ok ||
		attr.Vigor != ch.Attributes.Vigor ||
		attr.Might != ch.Attributes.Might ||
		attr.Quickness != ch.Attributes.Quickness ||
		attr.Acuity != ch.Attributes.Acuity ||
		attr.Resolve != ch.Attributes.Resolve {
		t.Fatalf("expected AttributesComponent %+v on AddPlayer, got %+v ok=%v", ch.Attributes, attr, ok)
	}
	hc, ok := ecs.Get[stage.HealthComponent](s.ECS, eid)
	if !ok || hc.Current != 125 || hc.Maximum != 125 {
		t.Fatalf("expected restored ECS health 125/125 on dead AddPlayer, got %+v ok=%v", hc, ok)
	}
	if deadPlayer.Health.Current != 125 || deadPlayer.Health.Maximum != 125 {
		t.Fatalf("expected restored Player.Health 125/125, got %+v", deadPlayer.Health)
	}
	// Vigor 15 -> stamina 110 (+11/s); Resolve 13 -> focus 112 (+2.8/s).
	sc, ok := ecs.Get[stage.StaminaComponent](s.ECS, eid)
	if !ok || sc.Current != 110 || sc.Maximum != 110 || math.Abs(sc.Regen-11.0) > 1e-9 {
		t.Fatalf("expected ECS stamina 110/110 regen 11 on AddPlayer, got %+v ok=%v", sc, ok)
	}
	fc, ok := ecs.Get[stage.FocusComponent](s.ECS, eid)
	if !ok || fc.Current != 112 || fc.Maximum != 112 || math.Abs(fc.Regen-2.8) > 1e-9 {
		t.Fatalf("expected ECS focus 112/112 regen 2.8 on AddPlayer, got %+v ok=%v", fc, ok)
	}
	if deadPlayer.Stamina != *sc || deadPlayer.Focus != *fc {
		t.Fatalf("expected Player stamina/focus mirrored from ECS, got %+v / %+v", deadPlayer.Stamina, deadPlayer.Focus)
	}

	// Living player with partial health keeps damaged health across AddPlayer.
	s.RemovePlayer(ch.ID)
	deadPlayer.Health = stage.HealthComponent{Current: 60, Maximum: 125}
	eid2 := s.AddPlayer(deadPlayer, stage.DefaultSpawnPoint)
	hc2, ok := ecs.Get[stage.HealthComponent](s.ECS, eid2)
	if !ok || hc2.Current != 60 || hc2.Maximum != 125 {
		t.Fatalf("expected living partial health 60/125 preserved on AddPlayer, got %+v ok=%v", hc2, ok)
	}

	// Stamina and Focus persist across re-entry for living players, clamped to maximums.
	s.RemovePlayer(ch.ID)
	deadPlayer.Stamina = stage.StaminaComponent{Current: 40, Maximum: 110, Regen: 11}
	deadPlayer.Focus = stage.FocusComponent{Current: 0, Maximum: 112, Regen: 2.8}
	eid3 := s.AddPlayer(deadPlayer, stage.DefaultSpawnPoint)
	sc3, _ := ecs.Get[stage.StaminaComponent](s.ECS, eid3)
	fc3, _ := ecs.Get[stage.FocusComponent](s.ECS, eid3)
	if sc3.Current != 40 || sc3.Maximum != 110 || fc3.Current != 0 || fc3.Maximum != 112 {
		t.Fatalf("expected stamina 40/110 and focus 0/112 preserved, got %+v / %+v", sc3, fc3)
	}
}

func TestRespawnPlayerDeadLivingAndErrors(t *testing.T) {
	s := stage.New(stage.NewStageID(), "test", "Test", 40, 40, nil, nil)
	s.SetSpawnPoint(stage.DefaultSpawnPoint, spatial.NewTransform(spatial.Vec3{X: 5, Z: 5}))
	s.SetSpawnPoint("alt", spatial.NewTransform(spatial.Vec3{X: 25, Z: 30}))

	ch, err := character.NewCharacter(
		character.AccountID(uuid.New()),
		"Aldric",
		character.CharacterAttributes{Vigor: 15, Might: 16, Quickness: 14, Acuity: 17, Resolve: 13},
	)
	if err != nil {
		t.Fatalf("NewCharacter failed: %v", err)
	}

	// Error cases before adding.
	if err := s.RespawnPlayer(nil, stage.DefaultSpawnPoint); err == nil {
		t.Fatal("expected error for nil player")
	}
	p := &stage.Player{Character: ch}
	if err := s.RespawnPlayer(p, stage.DefaultSpawnPoint); err == nil {
		t.Fatal("expected error for player not registered in stage")
	}

	eid := s.AddPlayer(p, stage.DefaultSpawnPoint)

	// Invalid spawn point fails without mutating entity.
	if err := s.RespawnPlayer(p, "nonexistent"); err == nil {
		t.Fatal("expected error for unknown spawn point")
	}

	// Living player relocation preserves damaged health and movement path.
	damaged := stage.HealthComponent{Current: 70, Maximum: 125}
	p.Health = damaged
	ecs.Set(s.ECS, eid, damaged)
	ecs.Set(s.ECS, eid, stage.MovementComponent{Speed: 6.5, Path: []spatial.Vec3{{X: 1, Z: 1}}})

	if err := s.RespawnPlayer(p, "alt"); err != nil {
		t.Fatalf("living RespawnPlayer failed: %v", err)
	}
	tr, _ := ecs.Get[spatial.Transform](s.ECS, eid)
	if tr.Position.X != 25 || tr.Position.Z != 30 {
		t.Fatalf("expected living relocation to (25, 30), got %+v", tr.Position)
	}
	hc, _ := ecs.Get[stage.HealthComponent](s.ECS, eid)
	if hc.Current != 70 || hc.Maximum != 125 || p.Health.Current != 70 {
		t.Fatalf("expected living relocation not to restore health, got ecs=%+v player=%+v", hc, p.Health)
	}
	mc, _ := ecs.Get[stage.MovementComponent](s.ECS, eid)
	if mc.Speed != 6.5 || len(mc.Path) != 1 {
		t.Fatalf("expected living relocation to preserve movement component, got %+v", mc)
	}

	// Dead player respawn preserves EntityID, relocates, resets movement, restores health, recalculates attributes, removes DeathComponent.
	zeroHP := stage.HealthComponent{Current: 0, Maximum: 125}
	p.Health = zeroHP
	ecs.Set(s.ECS, eid, zeroHP)
	ecs.Set(s.ECS, eid, stage.AttributesComponent{})
	ecs.Set(s.ECS, eid, stage.StaminaComponent{Current: 0, Maximum: 110})
	ecs.Set(s.ECS, eid, stage.FocusComponent{Current: 0, Maximum: 112})
	ecs.Set(s.ECS, eid, stage.DeathComponent{SpawnPoint: stage.DefaultSpawnPoint})

	if err := s.RespawnPlayer(p, stage.DefaultSpawnPoint); err != nil {
		t.Fatalf("dead RespawnPlayer failed: %v", err)
	}
	if p.EntityID != eid {
		t.Fatalf("expected EntityID %s preserved, got %s", eid, p.EntityID)
	}
	if ecs.Has[stage.DeathComponent](s.ECS, eid) {
		t.Fatal("expected DeathComponent removed after RespawnPlayer")
	}
	tr, _ = ecs.Get[spatial.Transform](s.ECS, eid)
	if tr.Position.X != 5 || tr.Position.Z != 5 {
		t.Fatalf("expected dead respawn at (5, 5), got %+v", tr.Position)
	}
	attr, ok := ecs.Get[stage.AttributesComponent](s.ECS, eid)
	if !ok ||
		attr.Vigor != ch.Attributes.Vigor ||
		attr.Might != ch.Attributes.Might ||
		attr.Quickness != ch.Attributes.Quickness ||
		attr.Acuity != ch.Attributes.Acuity ||
		attr.Resolve != ch.Attributes.Resolve {
		t.Fatalf("expected AttributesComponent restored to %+v on dead RespawnPlayer, got %+v ok=%v", ch.Attributes, attr, ok)
	}
	hc, _ = ecs.Get[stage.HealthComponent](s.ECS, eid)
	if hc.Current != 125 || hc.Maximum != 125 || p.Health.Current != 125 || p.Health.Maximum != 125 {
		t.Fatalf("expected health restored to 125/125, got ecs=%+v player=%+v", hc, p.Health)
	}
	sc, _ := ecs.Get[stage.StaminaComponent](s.ECS, eid)
	if sc.Current != 110 || sc.Maximum != 110 || p.Stamina.Current != 110 {
		t.Fatalf("expected stamina restored to 110/110 on dead RespawnPlayer, got ecs=%+v player=%+v", sc, p.Stamina)
	}
	fc, _ := ecs.Get[stage.FocusComponent](s.ECS, eid)
	if fc.Current != 112 || fc.Maximum != 112 || p.Focus.Current != 112 {
		t.Fatalf("expected focus restored to 112/112 on dead RespawnPlayer, got ecs=%+v player=%+v", fc, p.Focus)
	}
	mc, _ = ecs.Get[stage.MovementComponent](s.ECS, eid)
	if mc.Speed != 6.5 || len(mc.Path) != 0 || mc.NextWaypoint != 0 {
		t.Fatalf("expected movement path cleared while keeping speed, got %+v", mc)
	}

	// Missing transform error case.
	ecs.Remove[spatial.Transform](s.ECS, eid)
	if err := s.RespawnPlayer(p, stage.DefaultSpawnPoint); err == nil {
		t.Fatal("expected error when player entity transform is missing")
	}
}

func TestAddPlayerAttachesDisciplinesComponent(t *testing.T) {
	s := stage.New(stage.NewStageID(), "test", "Test", 20, 20, nil, nil)
	s.SpawnPoints[stage.DefaultSpawnPoint] = spatial.Transform{Position: spatial.Vec3{X: 5, Y: 0, Z: 5}}

	ch, err := character.NewCharacter(
		character.AccountID(uuid.New()),
		"Ranger",
		character.CharacterAttributes{Vigor: 15, Might: 15, Quickness: 15, Acuity: 15, Resolve: 15},
	)
	if err != nil {
		t.Fatalf("NewCharacter failed: %v", err)
	}
	ch.Disciplines = progression.Disciplines{
		HeavyArms:    50,
		Blades:       150,
		Stealth:      200,
		Marksmanship: 350,
		Wildcraft:    450,
		Artifice:     500,
		Arcana:       650,
		Restoration:  800,
		Unarmed:      100,
	}

	p := &stage.Player{Character: ch}
	entityID := s.AddPlayer(p, stage.DefaultSpawnPoint)
	if entityID == uuid.Nil {
		t.Fatal("AddPlayer returned nil entity ID")
	}

	got, ok := ecs.Get[stage.DisciplinesComponent](s.ECS, entityID)
	if !ok {
		t.Fatal("expected DisciplinesComponent to be attached to player entity")
	}
	if got.Disciplines != ch.Disciplines {
		t.Fatalf("DisciplinesComponent = %+v, want %+v", got.Disciplines, ch.Disciplines)
	}
}
