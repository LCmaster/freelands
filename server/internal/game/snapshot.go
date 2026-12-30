package game

import (
	"time"

	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/events"
	"github.com/LCmaster/freelands/server/internal/game/ecs"
	gameevents "github.com/LCmaster/freelands/server/internal/game/events"
	"github.com/LCmaster/freelands/server/internal/game/spatial"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/item"
	"github.com/google/uuid"
)

func publishPlayerResources(bus *events.Bus, s *stage.Stage, sess *playerSession, reliable bool, force bool) {
	if bus == nil || s == nil || sess == nil || sess.player == nil || sess.player.EntityID == uuid.Nil {
		return
	}
	sc, hasStam := ecs.Get[stage.StaminaComponent](s.ECS, sess.player.EntityID)
	fc, hasFocus := ecs.Get[stage.FocusComponent](s.ECS, sess.player.EntityID)
	if !hasStam && !hasFocus {
		return
	}

	var stamPtr *gameevents.ResourceView
	var focusPtr *gameevents.ResourceView
	changed := force

	if hasStam {
		res := gameevents.ResourceView{Current: sc.Current, Maximum: sc.Maximum}
		stamPtr = &res
		if !sess.hasSentResources || sess.lastSentStamina != res {
			changed = true
		}
	}
	if hasFocus {
		fres := gameevents.ResourceView{Current: fc.Current, Maximum: fc.Maximum}
		focusPtr = &fres
		if !sess.hasSentFocus || sess.lastSentFocus != fres {
			changed = true
		}
	}
	if !changed {
		return
	}

	if stamPtr != nil {
		sess.hasSentResources = true
		sess.lastSentStamina = *stamPtr
	}
	if focusPtr != nil {
		sess.hasSentFocus = true
		sess.lastSentFocus = *focusPtr
	}
	bus.Publish(gameevents.PlayerResourcesUpdated{
		SessionID: sess.sessionID,
		StageID:   uuid.UUID(s.ID),
		EntityID:  uuid.UUID(sess.player.EntityID),
		Stamina:   stamPtr,
		Focus:     focusPtr,
		Reliable:  reliable,
	})
}

func buildItemSummaryView(cat *item.Catalog, entry stage.ItemEntry) gameevents.ItemSummaryView {
	view := gameevents.ItemSummaryView{
		DefinitionID: string(entry.DefinitionID),
		InstanceID:   formatInstanceID(entry.InstanceID),
		Name:         string(entry.DefinitionID),
		Quantity:     entry.Quantity,
	}
	if def, ok := cat.Get(entry.DefinitionID); ok {
		view.Name = def.Name
		view.Category = string(def.Category)
		view.Type = string(def.Type)
		view.Slot = string(def.Slot)
		view.Weight = def.Weight
		view.MaxStack = def.MaxStack
		view.Value = def.Value
		view.Description = def.Description
		if def.Weapon != nil {
			view.BaseDamage = def.Weapon.BaseDamage
			view.MightScaling = def.Weapon.MightScaling
			view.AttackIntervalMs = time.Duration(def.Weapon.AttackInterval).Milliseconds()
			view.Range = def.Weapon.Range
		}
		if def.Armor != nil {
			view.Mitigation = def.Armor.Mitigation
		}
		if def.Consumable != nil {
			view.RestoreHealth = def.Consumable.RestoreHealth
			view.RestoreStamina = def.Consumable.RestoreStamina
			view.CooldownMs = time.Duration(def.Consumable.Cooldown).Milliseconds()
		}
	}
	return view
}

func publishPlayerInventory(bus *events.Bus, s *stage.Stage, sess *playerSession) {
	if bus == nil || s == nil || sess == nil || sess.player == nil || sess.player.EntityID == uuid.Nil {
		return
	}
	inv, hasInv := ecs.Get[stage.InventoryComponent](s.ECS, sess.player.EntityID)
	eq, hasEq := ecs.Get[stage.EquipmentComponent](s.ECS, sess.player.EntityID)

	var slots []gameevents.InventorySlotView
	capacity := stage.DefaultInventoryCapacity
	if hasInv {
		capacity = inv.Capacity()
		for i, entry := range inv.Slots {
			if entry.IsEmpty() {
				continue
			}
			slots = append(slots, gameevents.InventorySlotView{
				Slot: i,
				Item: buildItemSummaryView(s.ItemCatalog, entry),
			})
		}
	}

	equipment := make(map[string]gameevents.ItemSummaryView)
	if hasEq {
		for eqSlot, entry := range eq.Slots {
			if entry.IsEmpty() {
				continue
			}
			equipment[string(eqSlot)] = buildItemSummaryView(s.ItemCatalog, entry)
		}
	}

	bus.Publish(gameevents.PlayerInventoryUpdated{
		SessionID: sess.sessionID,
		StageID:   uuid.UUID(s.ID),
		EntityID:  uuid.UUID(sess.player.EntityID),
		Capacity:  capacity,
		Slots:     slots,
		Equipment: equipment,
	})
}

var snapshotQuery = ecs.NewQuery(
	ecs.Comp[stage.IdentityComponent](),
	ecs.Comp[spatial.Transform](),
)

func buildStageEntitiesWithCatalog(s *stage.Stage, cat *character.AppearanceCatalog) []gameevents.EntityView {
	entities := make([]gameevents.EntityView, 0, s.ECS.EntityCount())
	for id := range snapshotQuery.Iter(s.ECS) {
		entities = append(entities, buildEntityViewWithCatalog(s, id, cat))
	}
	return entities
}

func buildEntityView(s *stage.Stage, id ecs.EntityID) gameevents.EntityView {
	return buildEntityViewWithCatalog(s, id, nil)
}

func buildEntityViewWithCatalog(s *stage.Stage, id ecs.EntityID, cat *character.AppearanceCatalog) gameevents.EntityView {
	ident, _ := ecs.Get[stage.IdentityComponent](s.ECS, id)
	var kind stage.EntityKind
	var archetypeID string
	if ident != nil {
		kind = ident.Kind
		archetypeID = ident.ArchetypeID
	}

	tr, ok := s.WorldTransform(id)
	if !ok {
		if rawTr, hasTr := ecs.Get[spatial.Transform](s.ECS, id); hasTr {
			tr = *rawTr
		}
	}

	view := gameevents.EntityView{
		ID:          uuid.UUID(id),
		Name:        ident.Name,
		Kind:        string(kind),
		ArchetypeID: archetypeID,
		Position: gameevents.Vec3{
			X: tr.Position.X,
			Y: tr.Position.Y,
			Z: tr.Position.Z,
		},
		Rotation: gameevents.Quat{
			X: tr.Rotation.X,
			Y: tr.Rotation.Y,
			Z: tr.Rotation.Z,
			W: tr.Rotation.W,
		},
	}
	if ic, ok := ecs.Get[stage.InteractableComponent](s.ECS, id); ok {
		if action, valid := mapStageInteractionAction(ic.Action); valid {
			view.Interactable = &gameevents.InteractableView{
				Action: action,
				Label:  ic.Label,
				Range:  ic.Range,
			}
		}
	}
	if door, ok := ecs.Get[stage.DoorComponent](s.ECS, id); ok {
		view.Door = &gameevents.DoorView{
			IsOpen: door.IsOpen,
		}
	}
	for _, p := range s.Players {
		if p != nil && p.EntityID == id {
			view.Name = p.Name
			app := cat.Normalize(p.Appearance)
			view.Appearance = &gameevents.CharacterAppearanceView{
				Body:        app.Body,
				SkinColor:   app.SkinColor,
				Hair:        app.Hair,
				HairColor:   app.HairColor,
				Beard:       app.Beard,
				Outfit:      app.Outfit,
				OutfitColor: app.OutfitColor,
				AccentColor: app.AccentColor,
				Pauldron:    app.Pauldron,
				Hood:        app.Hood,
			}
			break
		}
	}
	if view.Name == "" {
		for _, npc := range s.NPCs {
			if npc != nil && npc.EntityID == id {
				view.Name = npc.Name
				break
			}
		}
	}
	if ic, ok := ecs.Get[stage.ItemComponent](s.ECS, id); ok {
		view.ItemID = string(ic.Entry.DefinitionID)
		view.Quantity = ic.Entry.Quantity
	}
	if health, ok := ecs.Get[stage.HealthComponent](s.ECS, id); ok {
		view.Health = &gameevents.HealthView{
			Current: health.Current,
			Maximum: health.Maximum,
		}
	}
	return view
}

func mapStageInteractionAction(action string) (gameevents.InteractionAction, bool) {
	switch action {
	case stage.ActionDoorOpen:
		return gameevents.InteractionDoorOpen, true
	case stage.ActionDoorClose:
		return gameevents.InteractionDoorClose, true
	case stage.ActionNPCTalk:
		return gameevents.InteractionNPCTalk, true
	case stage.ActionTargetAttack:
		return gameevents.InteractionTargetAttack, true
	case stage.ActionItemPickup:
		return gameevents.InteractionItemPickup, true
	case stage.ActionContainerOpen:
		return gameevents.InteractionContainerOpen, true
	case stage.ActionMerchantOpen:
		return gameevents.InteractionMerchantOpen, true
	case stage.ActionContemplationOpen:
		return gameevents.InteractionContemplationOpen, true
	default:
		return 0, false
	}
}
