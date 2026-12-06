package game

import (
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/network/protocol"
)

var snapshotQuery = stage.NewQuery(
	stage.Comp[stage.IdentityComponent](),
	stage.Comp[stage.Transform](),
)

func buildStageSnapshot(s *stage.Stage, tick uint64) protocol.StageSnapshotPayload {
	entities := make([]protocol.EntitySnapshot, 0, s.ECS.EntityCount())
	for id := range snapshotQuery.Iter(s.ECS) {
		entities = append(entities, buildEntitySnapshot(s, id))
	}
	return protocol.StageSnapshotPayload{
		StageID:  s.ID.String(),
		Tick:     tick,
		Entities: entities,
	}
}

func buildEntitySnapshot(s *stage.Stage, id stage.EntityID) protocol.EntitySnapshot {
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

	snap := protocol.EntitySnapshot{
		ID:          id.String(),
		Kind:        string(kind),
		ArchetypeID: archetypeID,
		Position: protocol.Vec3Payload{
			X: tr.Position.X,
			Y: tr.Position.Y,
			Z: tr.Position.Z,
		},
		Rotation: protocol.QuatPayload{
			X: tr.Rotation.X,
			Y: tr.Rotation.Y,
			Z: tr.Rotation.Z,
			W: tr.Rotation.W,
		},
	}
	if ic, ok := stage.Get[stage.InteractableComponent](s.ECS, id); ok {
		snap.Interactable = &protocol.InteractableSnapshot{
			Action: ic.Action,
			Label:  ic.Label,
			Range:  ic.Range,
		}
	}
	if door, ok := stage.Get[stage.DoorComponent](s.ECS, id); ok {
		snap.Door = &protocol.DoorSnapshot{
			IsOpen: door.IsOpen,
		}
	}
	return snap
}
