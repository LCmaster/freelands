package game

import (
	"math"
	"slices"

	"github.com/google/uuid"
)

type StageID uuid.UUID
type SpawnPointID string

const DefaultSpawnPoint SpawnPointID = "default"

func NewStageID() StageID {
	return StageID(uuid.New())
}

func (id StageID) String() string {
	return uuid.UUID(id).String()
}

func (id StageID) IsNil() bool {
	return uuid.UUID(id) == uuid.Nil
}

type Stage struct {
	ID          StageID
	Name        string
	Width       float32
	Height      float32
	Players     map[PlayerID]*Player
	Entities    map[EntityID]*Entity
	SpawnPoints map[SpawnPointID]Transform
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
		Entities:    make(map[EntityID]*Entity),
		SpawnPoints: make(map[SpawnPointID]Transform),
	}
}

func (s *Stage) IsActive() bool {
	return len(s.Players) > 0
}

func (s *Stage) PlayerCount() int {
	return len(s.Players)
}

func (s *Stage) InBounds(pos Vec3) bool {
	if s.Width > 0 && (pos.X < 0 || pos.X > float64(s.Width)) {
		return false
	}
	if s.Height > 0 && (pos.Z < 0 || pos.Z > float64(s.Height)) {
		return false
	}
	return true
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

func (s *Stage) GetSpawnPoint(id SpawnPointID) (Transform, bool) {
	tr, ok := s.SpawnPoints[id]
	return tr, ok
}

func (s *Stage) RemoveSpawnPoint(id SpawnPointID) {
	delete(s.SpawnPoints, id)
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

func (s *Stage) AddEntity(e *Entity) {
	if e == nil {
		return
	}
	if e.ID == uuid.Nil {
		e.ID = uuid.New()
	}

	s.Entities[e.ID] = e

	if e.Parent != uuid.Nil {
		if parent, ok := s.Entities[e.Parent]; ok && !slices.Contains(parent.Children, e.ID) {
			parent.Children = append(parent.Children, e.ID)
		}
	}
}

func (s *Stage) GetEntity(id EntityID) (*Entity, bool) {
	e, ok := s.Entities[id]
	return e, ok
}

func (s *Stage) RemoveEntity(id EntityID) {
	e, ok := s.Entities[id]
	if !ok {
		return
	}

	if e.Parent != uuid.Nil {
		if parent, ok := s.Entities[e.Parent]; ok {
			parent.Children = slices.DeleteFunc(parent.Children, func(cid EntityID) bool {
				return cid == id
			})
		}
	}

	for _, cid := range e.Children {
		if child, ok := s.Entities[cid]; ok && child.Parent == id {
			child.Parent = uuid.Nil
		}
	}

	delete(s.Entities, id)
}

func (s *Stage) EntitiesByKind(kind EntityKind) []*Entity {
	var result []*Entity
	for _, e := range s.Entities {
		if e.Kind == kind {
			result = append(result, e)
		}
	}
	return result
}

func (s *Stage) WorldTransform(id EntityID) (Transform, bool) {
	e, ok := s.Entities[id]
	if !ok {
		return Transform{}, false
	}

	tr := e.Transform
	parentID := e.Parent
	for depth := 0; parentID != uuid.Nil && depth < 32; depth++ {
		parent, exists := s.Entities[parentID]
		if !exists {
			break
		}
		tr = tr.Combine(parent.Transform)
		parentID = parent.Parent
	}
	return tr, true
}

func (s *Stage) AddPlayer(p *Player, spawnID SpawnPointID, avatar *Entity) *Entity {
	if p == nil {
		return nil
	}

	spawn := s.ResolveSpawnPoint(spawnID)
	spawn.Position = s.ClampPosition(spawn.Position)

	if avatar == nil {
		entityID := p.EntityID
		if entityID == uuid.Nil {
			entityID = uuid.UUID(p.ID)
		}
		avatar = &Entity{
			ID:        entityID,
			Kind:      EntityPlayer,
			Transform: spawn,
			Components: EntityComponents{
				Movement: &MovementComponent{Speed: 5.0},
				Health:   &HealthComponent{Current: 100, Maximum: 100},
			},
		}
	} else {
		avatar.Transform = spawn
	}

	p.EntityID = avatar.ID
	s.Players[p.ID] = p
	s.AddEntity(avatar)
	return avatar
}

func (s *Stage) GetPlayer(id PlayerID) (*Player, bool) {
	p, ok := s.Players[id]
	return p, ok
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

func (s *Stage) Tick(dt float64) {
	if dt <= 0 {
		return
	}

	for _, e := range s.Entities {
		m := e.Components.Movement
		if m == nil || m.Speed <= 0 || m.NextWaypoint >= len(m.Path) {
			continue
		}

		remaining := m.Speed * dt
		for remaining > 0 && m.NextWaypoint < len(m.Path) {
			target := s.ClampPosition(m.Path[m.NextWaypoint])
			delta := target.Sub(e.Transform.Position)
			dist := delta.Length()

			if dist <= remaining {
				e.Transform.Position = target
				remaining -= dist
				m.NextWaypoint++
				if dist > 0 {
					e.Transform.LookAt(target)
				}
			} else {
				e.Transform.LookAt(target)
				e.Transform.Position = s.ClampPosition(
					e.Transform.Position.Add(delta.Normalize().Scale(remaining)),
				)
				remaining = 0
			}
		}

		if m.NextWaypoint >= len(m.Path) {
			m.Path = nil
			m.NextWaypoint = 0
		}
	}
}
