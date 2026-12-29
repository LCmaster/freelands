package stage

import (
	"fmt"
	"time"

	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/game/ecs"
	"github.com/LCmaster/freelands/server/internal/game/spatial"
	"github.com/LCmaster/freelands/server/internal/quest"
	"github.com/google/uuid"
)

func (s *Stage) AddPlayer(p *Player, spawnID SpawnPointID) ecs.EntityID {
	if p == nil {
		return uuid.Nil
	}

	spawn := s.ResolveSpawnPoint(spawnID)
	spawn.Position = s.ClampPosition(spawn.Position)
	var spawnSurfID = -1
	if s.Traversal != nil {
		sy := spawn.Position.Y
		if sid, exactY, ok := s.Traversal.ResolvePoint(spawn.Position.X, spawn.Position.Z, &sy, 1.0); ok {
			spawn.Position.Y = exactY
			spawnSurfID = sid
		}
	}

	entityID := p.EntityID
	if entityID == uuid.Nil {
		entityID = uuid.New()
	}

	entityID = s.SpawnEntity(entityID, "", EntityPlayer, "", spawn)
	if spawnSurfID >= 0 {
		ecs.Set(s.ECS, entityID, TraversalSurfaceComponent{SurfaceID: spawnSurfID})
	}

	if p.Health.Maximum > 0 && !p.Health.IsDead() {
		ecs.Set(s.ECS, entityID, p.Health)
		if p.Stamina.Maximum > 0 {
			ecs.Set(s.ECS, entityID, p.Stamina)
		}
		if p.Focus.Maximum > 0 {
			ecs.Set(s.ECS, entityID, p.Focus)
		}
	}

	err := s.RecalculateCharacterStats(entityID, p.Character.Attributes)
	if err != nil {
		s.RemoveEntity(entityID)
		return uuid.Nil
	}
	if health, ok := ecs.Get[HealthComponent](s.ECS, entityID); ok {
		p.Health = *health
	}
	if stamina, ok := ecs.Get[StaminaComponent](s.ECS, entityID); ok {
		p.Stamina = *stamina
	}
	if focus, ok := ecs.Get[FocusComponent](s.ECS, entityID); ok {
		p.Focus = *focus
	}

	ecs.Set(s.ECS, entityID, DisciplinesComponent{Disciplines: p.Character.Disciplines})
	p.Progression = p.Progression.Clone()
	ecs.Set(s.ECS, entityID, ProgressionComponent{State: p.Progression.Clone()})

	if p.Quests.Quests == nil {
		p.Quests = quest.NewCharacterState()
	} else {
		p.Quests = p.Quests.Clone()
	}
	ecs.Set(s.ECS, entityID, QuestComponent{State: p.Quests.Clone()})

	ecs.Set(s.ECS, entityID, MovementComponent{Speed: 5.0})
	ecs.Set(s.ECS, entityID, AttackableComponent{})

	if len(p.Inventory.Slots) == 0 {
		p.Inventory = NewInventory(DefaultInventoryCapacity)
	}
	ecs.Set(s.ECS, entityID, p.Inventory.Clone())

	if p.Equipment.Slots == nil {
		p.Equipment = NewEquipment()
	}
	ecs.Set(s.ECS, entityID, p.Equipment.Clone())

	if !p.ConsumableReadyAt.IsZero() {
		ecs.Set(s.ECS, entityID, ConsumableCooldownComponent{ReadyAt: p.ConsumableReadyAt})
	}

	p.EntityID = entityID
	s.Players[p.ID] = p
	return entityID
}

func (s *Stage) RespawnPlayer(player *Player, spawnID SpawnPointID) error {
	if player == nil {
		return fmt.Errorf("stage: cannot respawn nil player")
	}

	existing, ok := s.Players[player.ID]
	if !ok || existing != player {
		return fmt.Errorf("stage: player %s is not in stage %s", player.ID, s.Slug)
	}

	entityID := player.EntityID
	if entityID == uuid.Nil || !s.ECS.HasEntity(entityID) {
		return fmt.Errorf("stage: player entity not found")
	}
	if _, hasTr := ecs.Get[spatial.Transform](s.ECS, entityID); !hasTr {
		return fmt.Errorf("stage: player entity transform not found")
	}

	if spawnID == "" {
		spawnID = DefaultSpawnPoint
	}
	spawn, ok := s.SpawnPoints[spawnID]
	if !ok {
		return fmt.Errorf("stage: unknown spawn point %q", spawnID)
	}
	spawn.Position = s.ClampPosition(spawn.Position)
	if s.Traversal != nil {
		sy := spawn.Position.Y
		if sid, exactY, ok := s.Traversal.ResolvePoint(spawn.Position.X, spawn.Position.Z, &sy, 1.0); ok {
			spawn.Position.Y = exactY
			ecs.Set(s.ECS, entityID, TraversalSurfaceComponent{SurfaceID: sid})
		}
	}

	ecs.Set(s.ECS, entityID, spawn)

	if _, isDead := ecs.Get[DeathComponent](s.ECS, entityID); isDead {
		speed := 5.0
		if mc, ok := ecs.Get[MovementComponent](s.ECS, entityID); ok && mc.Speed > 0 {
			speed = mc.Speed
		}
		ecs.Set(s.ECS, entityID, MovementComponent{Speed: speed})
		err := s.RecalculateCharacterStats(entityID, player.Character.Attributes)
		if err != nil {
			return err
		}
		if health, ok := ecs.Get[HealthComponent](s.ECS, entityID); ok {
			health.Current = health.Maximum
			player.Health = *health
		}
		if stamina, ok := ecs.Get[StaminaComponent](s.ECS, entityID); ok {
			stamina.Current = stamina.Maximum
			player.Stamina = *stamina
		}
		if focus, ok := ecs.Get[FocusComponent](s.ECS, entityID); ok {
			focus.Current = focus.Maximum
			player.Focus = *focus
		}

		ecs.Remove[DeathComponent](s.ECS, entityID)
	}

	return nil
}

func (s *Stage) RemovePlayer(id character.CharacterID) {
	p, ok := s.Players[id]
	if !ok {
		return
	}

	if p.EntityID != uuid.Nil {
		if health, ok := ecs.Get[HealthComponent](s.ECS, p.EntityID); ok {
			p.Health = *health
		}
		if stamina, ok := ecs.Get[StaminaComponent](s.ECS, p.EntityID); ok {
			p.Stamina = *stamina
		}
		if focus, ok := ecs.Get[FocusComponent](s.ECS, p.EntityID); ok {
			p.Focus = *focus
		}
		if inv, ok := ecs.Get[InventoryComponent](s.ECS, p.EntityID); ok {
			p.Inventory = inv.Clone()
		}
		if eq, ok := ecs.Get[EquipmentComponent](s.ECS, p.EntityID); ok {
			p.Equipment = eq.Clone()
		}
		if disc, ok := ecs.Get[DisciplinesComponent](s.ECS, p.EntityID); ok {
			p.Character.Disciplines = disc.Disciplines
		}
		if prog, ok := ecs.Get[ProgressionComponent](s.ECS, p.EntityID); ok {
			p.Progression = prog.State.Clone()
		}
		if qc, ok := ecs.Get[QuestComponent](s.ECS, p.EntityID); ok {
			p.Quests = qc.State.Clone()
		}
		if cd, ok := ecs.Get[ConsumableCooldownComponent](s.ECS, p.EntityID); ok {
			p.ConsumableReadyAt = cd.ReadyAt
		} else {
			p.ConsumableReadyAt = time.Time{}
		}
		s.RemoveEntity(p.EntityID)
		p.EntityID = uuid.Nil
	}
	delete(s.Players, id)
}

func (s *Stage) RecalculateCharacterStats(id ecs.EntityID, baseAttrs character.CharacterAttributes) error {
	maxHealth := character.MaxHealth(baseAttrs.Vigor)

	maxStamina := character.MaxStamina(baseAttrs.Vigor)
	staminaRegen := character.StaminaRegenPerSec(baseAttrs.Vigor)

	maxFocus := character.MaxFocus(baseAttrs.Resolve)
	focusRegen := character.FocusRegenPerSec(baseAttrs.Resolve)

	health, ok := ecs.Get[HealthComponent](s.ECS, id)
	if !ok {
		health = ecs.Set(s.ECS, id, HealthComponent{Current: maxHealth, Maximum: maxHealth})
		if health == nil {
			return fmt.Errorf("failed to set health component for entity %v", id)
		}
	} else {
		health.Maximum = maxHealth
		if health.Current > maxHealth {
			health.Current = maxHealth
		}
	}

	stamina, ok := ecs.Get[StaminaComponent](s.ECS, id)
	if !ok {
		stamina = ecs.Set(s.ECS, id, StaminaComponent{Current: maxStamina, Maximum: maxStamina, Regen: staminaRegen})
		if stamina == nil {
			return fmt.Errorf("failed to set stamina component for entity %v", id)
		}
	} else {
		stamina.Maximum = maxStamina
		stamina.Regen = staminaRegen
		if stamina.Current > maxStamina {
			stamina.Current = maxStamina
		}
	}

	focus, ok := ecs.Get[FocusComponent](s.ECS, id)
	if !ok {
		focus = ecs.Set(s.ECS, id, FocusComponent{Current: maxFocus, Maximum: maxFocus, Regen: focusRegen})
		if focus == nil {
			return fmt.Errorf("failed to set focus component for entity %v", id)
		}
	} else {
		focus.Maximum = maxFocus
		focus.Regen = focusRegen
		if focus.Current > maxFocus {
			focus.Current = maxFocus
		}
	}

	attrCmp := AttributesComponent{
		Vigor:     baseAttrs.Vigor,
		Might:     baseAttrs.Might,
		Quickness: baseAttrs.Quickness,
		Acuity:    baseAttrs.Acuity,
		Resolve:   baseAttrs.Resolve,
	}

	attr := ecs.Set(s.ECS, id, attrCmp)
	if attr == nil {
		return fmt.Errorf("failed to set attributes component for entity %v", id)
	}

	return nil
}
