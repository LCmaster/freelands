package game

import (
	"math"
	"slices"

	"github.com/LCmaster/freelands/server/internal/ecs"
	"github.com/LCmaster/freelands/server/internal/event"
	"github.com/LCmaster/freelands/server/internal/protocol"
	"github.com/google/uuid"
)

type StageID uuid.UUID
type SpawnPointID string

const (
	DefaultSpawnPoint      SpawnPointID = "default"
	interactRangeTolerance              = 0.15
)

func NewStageID() StageID {
	return StageID(uuid.New())
}

func (id StageID) String() string {
	return uuid.UUID(id).String()
}

func (id StageID) IsNil() bool {
	return uuid.UUID(id) == uuid.Nil
}

func (id StageID) MarshalText() ([]byte, error) {
	return []byte(id.String()), nil
}

func (id *StageID) UnmarshalText(text []byte) error {
	if len(text) == 0 {
		*id = StageID{}
		return nil
	}
	parsed, err := uuid.ParseBytes(text)
	if err != nil {
		return err
	}
	*id = StageID(parsed)
	return nil
}

type Stage struct {
	ID          StageID
	Name        string
	Width       float32
	Height      float32
	Players     map[PlayerID]*Player
	SpawnPoints map[SpawnPointID]Transform

	ECS    *ecs.Store
	Events *event.Dispatcher
}

func NewStage(id StageID, name string, width, height float32) *Stage {
	if id.IsNil() {
		id = NewStageID()
	}
	return &Stage{
		ID:          id,
		Name:        name,
		Width:       width,
		Height:      height,
		Players:     make(map[PlayerID]*Player),
		SpawnPoints: make(map[SpawnPointID]Transform),
		ECS:         ecs.NewStore(),
		Events:      event.NewDispatcher(),
	}
}

func (s *Stage) IsActive() bool {
	return len(s.Players) > 0
}

func (s *Stage) PlayerCount() int {
	return len(s.Players)
}

func (s *Stage) ClampPosition(pos Vec3) Vec3 {
	if s.Width > 0 {
		pos.X = math.Max(0, math.Min(pos.X, float64(s.Width)))
	}
	if s.Height > 0 {
		pos.Z = math.Max(0, math.Min(pos.Z, float64(s.Height)))
	}
	return pos
}

func (s *Stage) SetSpawnPoint(id SpawnPointID, tr Transform) {
	tr.Rotation = tr.Rotation.Normalize()
	if tr.Scale == (Vec3{}) {
		tr.Scale = Vec3{X: 1, Y: 1, Z: 1}
	}
	s.SpawnPoints[id] = tr
}

func (s *Stage) ResolveSpawnPoint(id SpawnPointID) Transform {
	if id != "" {
		if tr, ok := s.SpawnPoints[id]; ok {
			return tr
		}
	}
	if tr, ok := s.SpawnPoints[DefaultSpawnPoint]; ok {
		return tr
	}
	return NewTransform(Vec3{})
}

func (s *Stage) SpawnEntity(id ecs.EntityID, kind EntityKind, archetypeID string, tr Transform) ecs.EntityID {
	id = s.ECS.CreateEntity(id)
	ecs.Set(s.ECS, id, IdentityComponent{
		Kind:        kind,
		ArchetypeID: archetypeID,
	})
	ecs.Set(s.ECS, id, tr)
	return id
}

func (s *Stage) SetParent(childID, parentID ecs.EntityID) {
	if !s.ECS.HasEntity(childID) {
		return
	}

	if childHier, ok := ecs.Get[HierarchyComponent](s.ECS, childID); ok && childHier.Parent != uuid.Nil {
		if oldParentHier, exists := ecs.Get[HierarchyComponent](s.ECS, childHier.Parent); exists {
			oldParentHier.Children = slices.DeleteFunc(oldParentHier.Children, func(cid ecs.EntityID) bool {
				return cid == childID
			})
		}
		childHier.Parent = uuid.Nil
	}

	if parentID == uuid.Nil || !s.ECS.HasEntity(parentID) {
		return
	}

	childHier, ok := ecs.Get[HierarchyComponent](s.ECS, childID)
	if !ok {
		childHier = ecs.Set(s.ECS, childID, HierarchyComponent{})
	}
	childHier.Parent = parentID

	parentHier, ok := ecs.Get[HierarchyComponent](s.ECS, parentID)
	if !ok {
		parentHier = ecs.Set(s.ECS, parentID, HierarchyComponent{})
	}
	if !slices.Contains(parentHier.Children, childID) {
		parentHier.Children = append(parentHier.Children, childID)
	}
}

func (s *Stage) RemoveEntity(id ecs.EntityID) {
	if !s.ECS.HasEntity(id) {
		return
	}

	if h, ok := ecs.Get[HierarchyComponent](s.ECS, id); ok {
		if h.Parent != uuid.Nil {
			if parentHier, exists := ecs.Get[HierarchyComponent](s.ECS, h.Parent); exists {
				parentHier.Children = slices.DeleteFunc(parentHier.Children, func(cid ecs.EntityID) bool {
					return cid == id
				})
			}
		}
		for _, cid := range h.Children {
			if childHier, exists := ecs.Get[HierarchyComponent](s.ECS, cid); exists && childHier.Parent == id {
				childHier.Parent = uuid.Nil
			}
		}
	}

	s.ECS.DestroyEntity(id)
}

func (s *Stage) WorldTransform(id ecs.EntityID) (Transform, bool) {
	trPtr, ok := ecs.Get[Transform](s.ECS, id)
	if !ok {
		return Transform{}, false
	}

	tr := *trPtr
	h, hasHier := ecs.Get[HierarchyComponent](s.ECS, id)
	for depth := 0; hasHier && h.Parent != uuid.Nil && depth < 32; depth++ {
		parentTr, ok := ecs.Get[Transform](s.ECS, h.Parent)
		if !ok {
			break
		}
		tr = tr.Combine(*parentTr)
		h, hasHier = ecs.Get[HierarchyComponent](s.ECS, h.Parent)
	}
	return tr, true
}

func (s *Stage) AddPlayer(p *Player, spawnID SpawnPointID) ecs.EntityID {
	if p == nil {
		return uuid.Nil
	}

	spawn := s.ResolveSpawnPoint(spawnID)
	spawn.Position = s.ClampPosition(spawn.Position)

	entityID := p.EntityID
	if entityID == uuid.Nil {
		entityID = uuid.UUID(p.ID)
	}

	entityID = s.SpawnEntity(entityID, EntityPlayer, "", spawn)
	ecs.Set(s.ECS, entityID, MovementComponent{Speed: 5.0})
	ecs.Set(s.ECS, entityID, HealthComponent{Current: 100, Maximum: 100})

	p.EntityID = entityID
	s.Players[p.ID] = p
	return entityID
}

func (s *Stage) RemovePlayer(id PlayerID) {
	p, ok := s.Players[id]
	if !ok {
		return
	}
	delete(s.Players, id)
	if p.EntityID != uuid.Nil {
		s.RemoveEntity(p.EntityID)
	}
}

func (s *Stage) ResolveInteractable(actorID, targetID ecs.EntityID, expectedAction string) error {
	ic, ok := ecs.Get[InteractableComponent](s.ECS, targetID)
	if !ok {
		return &protocol.ProtocolError{Code: protocol.ErrNotInteractable, Message: "Target is not interactable."}
	}
	if ic.Action != expectedAction {
		return &protocol.ProtocolError{Code: protocol.ErrNotInteractable, Message: "Target does not support this action."}
	}

	actorTr, ok := s.WorldTransform(actorID)
	if !ok {
		return &protocol.ProtocolError{Code: protocol.ErrEntityNotFound, Message: "Player entity not found."}
	}
	targetTr, ok := s.WorldTransform(targetID)
	if !ok {
		return &protocol.ProtocolError{Code: protocol.ErrEntityNotFound, Message: "Target entity not found."}
	}

	dx := targetTr.Position.X - actorTr.Position.X
	dz := targetTr.Position.Z - actorTr.Position.Z
	dist := Vec3{X: dx, Z: dz}.Length()
	if dist > ic.Range+interactRangeTolerance {
		return &protocol.ProtocolError{Code: protocol.ErrOutOfRange, Message: "Target is out of range."}
	}

	return nil
}
