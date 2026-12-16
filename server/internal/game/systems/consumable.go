package systems

import (
	"errors"
	"fmt"
	"time"

	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/item"
	"github.com/google/uuid"
)

var (
	ErrNotConsumable        = errors.New("item is not consumable")
	ErrConsumableOnCooldown = errors.New("consumable is on cooldown")
	ErrResourceAlreadyFull  = errors.New("resource is already full")
	ErrActorDead            = errors.New("cannot use consumables while dead")
)

type ConsumableResult struct {
	Definition      item.ItemDefinition
	HealthRestored  int32
	StaminaRestored int32
	Cooldown        time.Duration
}

type Consumable struct {
	Now func() time.Time
}

func NewConsumable() *Consumable {
	return &Consumable{
		Now: time.Now,
	}
}

func (c *Consumable) Name() string { return "consumable" }

func (c *Consumable) now() time.Time {
	if c != nil && c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

// Use consumes 1 unit from invSlot, applies instant Health/Stamina restoration,
// sets the shared consumable cooldown, and persists state atomically.
func (c *Consumable) Use(
	s *stage.Stage,
	p *stage.Player,
	invSlot int,
	persistFn func() error,
) (ConsumableResult, error) {
	if s == nil || s.ECS == nil || s.ItemCatalog == nil {
		return ConsumableResult{}, fmt.Errorf("%w: stage item catalog unavailable", stage.ErrNotInteractable)
	}
	if p == nil || p.EntityID == uuid.Nil || !s.ECS.HasEntity(p.EntityID) {
		return ConsumableResult{}, stage.ErrEntityNotFound
	}
	if stage.Has[stage.DeathComponent](s.ECS, p.EntityID) {
		return ConsumableResult{}, ErrActorDead
	}

	health, hasHealth := stage.Get[stage.HealthComponent](s.ECS, p.EntityID)
	if hasHealth && health.IsDead() {
		return ConsumableResult{}, ErrActorDead
	}
	stamina, hasStamina := stage.Get[stage.StaminaComponent](s.ECS, p.EntityID)

	inv, hasInv := stage.Get[stage.InventoryComponent](s.ECS, p.EntityID)
	if !hasInv {
		return ConsumableResult{}, fmt.Errorf("%w: actor has no inventory", stage.ErrNotInteractable)
	}
	if invSlot < 0 || invSlot >= len(inv.Slots) {
		return ConsumableResult{}, stage.ErrInvalidSlot
	}
	entry := inv.Slots[invSlot]
	if entry.IsEmpty() {
		return ConsumableResult{}, stage.ErrItemNotFound
	}

	def, ok := s.ItemCatalog.Get(entry.DefinitionID)
	if !ok {
		return ConsumableResult{}, stage.ErrInvalidItem
	}
	if !def.IsConsumable() {
		return ConsumableResult{}, ErrNotConsumable
	}

	now := c.now()
	prevCD, hadCD := stage.Get[stage.ConsumableCooldownComponent](s.ECS, p.EntityID)
	if hadCD && now.Before(prevCD.ReadyAt) {
		return ConsumableResult{}, ErrConsumableOnCooldown
	}

	var healed int32
	if def.Consumable.RestoreHealth > 0 && hasHealth && health.Current < health.Maximum {
		healed = min(def.Consumable.RestoreHealth, health.Maximum-health.Current)
	}

	var staminaRestored int32
	if def.Consumable.RestoreStamina > 0 && hasStamina && stamina.Current < stamina.Maximum {
		staminaRestored = min(def.Consumable.RestoreStamina, stamina.Maximum-stamina.Current)
	}

	if healed == 0 && staminaRestored == 0 {
		return ConsumableResult{}, ErrResourceAlreadyFull
	}

	// Snapshot pre-mutation state so persistence errors roll back atomically.
	prevInv := inv.Clone()
	var prevHealth stage.HealthComponent
	if hasHealth {
		prevHealth = *health
	}
	var prevStamina stage.StaminaComponent
	if hasStamina {
		prevStamina = *stamina
	}
	var savedCD stage.ConsumableCooldownComponent
	if hadCD {
		savedCD = *prevCD
	}
	prevReadyAt := p.ConsumableReadyAt

	if _, err := inv.RemoveFromSlot(invSlot, 1); err != nil {
		return ConsumableResult{}, err
	}
	if healed > 0 && hasHealth {
		health.Current += healed
		p.Health = *health
	}
	if staminaRestored > 0 && hasStamina {
		stamina.Current += staminaRestored
		p.Stamina = *stamina
	}

	cdDur := time.Duration(def.Consumable.Cooldown)
	if cdDur > 0 {
		readyAt := now.Add(cdDur)
		stage.Set(s.ECS, p.EntityID, stage.ConsumableCooldownComponent{ReadyAt: readyAt})
		p.ConsumableReadyAt = readyAt
	}
	p.Inventory = inv.Clone()

	if persistFn != nil {
		if persistErr := persistFn(); persistErr != nil {
			*inv = prevInv
			p.Inventory = prevInv.Clone()
			if hasHealth {
				*health = prevHealth
				p.Health = prevHealth
			}
			if hasStamina {
				*stamina = prevStamina
				p.Stamina = prevStamina
			}
			if hadCD {
				stage.Set(s.ECS, p.EntityID, savedCD)
			} else {
				stage.Remove[stage.ConsumableCooldownComponent](s.ECS, p.EntityID)
			}
			p.ConsumableReadyAt = prevReadyAt
			return ConsumableResult{}, persistErr
		}
	}

	return ConsumableResult{
		Definition:      def,
		HealthRestored:  healed,
		StaminaRestored: staminaRestored,
		Cooldown:        cdDur,
	}, nil
}
