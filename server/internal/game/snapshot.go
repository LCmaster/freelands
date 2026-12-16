package game

import (
	"github.com/LCmaster/freelands/server/internal/events"
	gameevents "github.com/LCmaster/freelands/server/internal/game/events"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/google/uuid"
)

func publishPlayerResources(bus *events.Bus, s *stage.Stage, sess *playerSession, reliable bool, force bool) {
	if bus == nil || s == nil || sess == nil || sess.player == nil || sess.player.EntityID == uuid.Nil {
		return
	}
	sc, ok := stage.Get[stage.StaminaComponent](s.ECS, sess.player.EntityID)
	if !ok {
		return
	}
	res := gameevents.ResourceView{
		Current: sc.Current,
		Maximum: sc.Maximum,
	}
	if !force && sess.hasSentResources && sess.lastSentStamina == res {
		return
	}
	sess.hasSentResources = true
	sess.lastSentStamina = res
	bus.Publish(gameevents.PlayerResourcesUpdated{
		SessionID: sess.sessionID,
		StageID:   uuid.UUID(s.ID),
		EntityID:  uuid.UUID(sess.player.EntityID),
		Stamina:   &res,
		Reliable:  reliable,
	})
}

var snapshotQuery = stage.NewQuery(
	stage.Comp[stage.IdentityComponent](),
	stage.Comp[stage.Transform](),
)

func buildStageEntities(s *stage.Stage) []gameevents.EntityView {
	entities := make([]gameevents.EntityView, 0, s.ECS.EntityCount())
	for id := range snapshotQuery.Iter(s.ECS) {
		entities = append(entities, buildEntityView(s, id))
	}
	return entities
}

func buildEntityView(s *stage.Stage, id stage.EntityID) gameevents.EntityView {
	ident, _ := stage.Get[stage.IdentityComponent](s.ECS, id)
	var kind stage.EntityKind
	var archetypeID string
	if ident != nil {
		kind = ident.Kind
		archetypeID = ident.ArchetypeID
	}

	tr, ok := s.WorldTransform(id)
	if !ok {
		if rawTr, hasTr := stage.Get[stage.Transform](s.ECS, id); hasTr {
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
	if ic, ok := stage.Get[stage.InteractableComponent](s.ECS, id); ok {
		if action, valid := mapStageInteractionAction(ic.Action); valid {
			view.Interactable = &gameevents.InteractableView{
				Action: action,
				Label:  ic.Label,
				Range:  ic.Range,
			}
		}
	}
	if door, ok := stage.Get[stage.DoorComponent](s.ECS, id); ok {
		view.Door = &gameevents.DoorView{
			IsOpen: door.IsOpen,
		}
	}
	for _, p := range s.Players {
		if p != nil && p.EntityID == id {
			view.Name = p.Name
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
	if ic, ok := stage.Get[stage.ItemComponent](s.ECS, id); ok {
		view.ItemID = string(ic.Item.DefinitionID)
		view.Quantity = ic.Quantity
	}
	if health, ok := stage.Get[stage.HealthComponent](s.ECS, id); ok {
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
	default:
		return 0, false
	}
}
