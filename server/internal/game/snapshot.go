package game

import (
	gameevents "github.com/LCmaster/freelands/server/internal/game/events"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/google/uuid"
)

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
		view.Interactable = &gameevents.InteractableView{
			Action: ic.Action,
			Label:  ic.Label,
			Range:  ic.Range,
		}
	}
	if door, ok := stage.Get[stage.DoorComponent](s.ECS, id); ok {
		view.Door = &gameevents.DoorView{
			IsOpen: door.IsOpen,
		}
	}
	return view
}
