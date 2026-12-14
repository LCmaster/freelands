package stage

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"time"

	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/google/uuid"
)

type StageID uuid.UUID
type ArchetypeID string
type SpawnPointID string

// type PlayerID uuid.UUID

const (
	DefaultSpawnPoint      SpawnPointID = "default"
	interactRangeTolerance              = 0.15

	ActionDoorOpen     = "door.open"
	ActionDoorClose    = "door.close"
	ActionNPCTalk      = "npc.talk"
	ActionTargetAttack = "target.attack"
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

func MaxHealthForCharacter(attr *AttributesComponent) int32 {
	raw := 100 + 5*(attr.Vigor-10)
	if raw < 1 {
		return 1
	}
	if raw > math.MaxUint8 {
		return math.MaxUint8
	}
	return int32(raw)
}

type SpawnSource struct {
	Radius          int32
	Capacity        int32
	Archetype       string
	Name            string
	RespawnInterval time.Duration
	Locations       []Vec3
	Components      map[string]json.RawMessage
}

// Player is the runtime glue binding persistent character.Character data to
// its ephemeral in-world ECS entity representation (EntityID) inside a Stage.
type Player struct {
	character.Character
	EntityID EntityID
	Health   HealthComponent
}

type NPCID uuid.UUID

func NewNPCID() NPCID {
	return NPCID(uuid.New())
}

type NPC struct {
	ID          NPCID
	EntityID    EntityID
	ArchetypeID string
	Name        string
}

type Stage struct {
	ID           StageID
	Slug         string
	Name         string
	Width        float32
	Height       float32
	NPCs         map[NPCID]*NPC
	Players      map[character.CharacterID]*Player
	SpawnPoints  map[SpawnPointID]Transform
	SpawnSources map[string]SpawnSource

	ECS        *Store
	Events     *EventBus
	Archetypes map[string]ArchetypeDef
	Appliers   map[string]componentApplier
}

func New(id StageID, slug, name string, width, height float32, archetypes map[string]ArchetypeDef, appliers map[string]componentApplier) *Stage {
	if id.IsNil() {
		id = NewStageID()
	}
	return &Stage{
		ID:           id,
		Slug:         slug,
		Name:         name,
		Width:        width,
		Height:       height,
		NPCs:         make(map[NPCID]*NPC),
		Players:      make(map[character.CharacterID]*Player),
		SpawnPoints:  make(map[SpawnPointID]Transform),
		SpawnSources: make(map[string]SpawnSource),
		ECS:          NewStore(),
		Events:       NewEventBus(),
		Archetypes:   archetypes,
		Appliers:     appliers,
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

func (s *Stage) IsInBounds(pos Vec3) bool {
	if s.Width > 0 && (pos.X < 0 || pos.X > float64(s.Width)) {
		return false
	}
	if s.Height > 0 && (pos.Z < 0 || pos.Z > float64(s.Height)) {
		return false
	}
	return true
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

func (s *Stage) SetSpawnSource(def SpawnSourceDefinition) {
	s.SpawnSources[def.ArchetypeID] = SpawnSource{
		Radius:          def.Radius,
		Capacity:        def.Capacity,
		Name:            def.Name,
		Archetype:       def.ArchetypeID,
		RespawnInterval: time.Duration(def.RespawnInterval),
		Locations:       append([]Vec3(nil), def.Locations...),
		Components:      def.Components,
	}
}

func (s *Stage) ResolveSpawnLocation(arch string, id int) (Transform, bool) {
	sources, ok := s.SpawnSources[arch]
	if !ok || id < 0 || id >= len(sources.Locations) {
		return Transform{}, false
	}

	return NewTransform(sources.Locations[id]), true
}

func (s *Stage) ResolveRandomSpawnLocation(arch string) (Transform, bool) {
	sources, ok := s.SpawnSources[arch]
	if !ok || len(sources.Locations) == 0 {
		return Transform{}, false
	}

	return NewTransform(sources.Locations[rand.IntN(len(sources.Locations))]), true
}

func (s *Stage) SpawnEntity(id EntityID, name string, kind EntityKind, archetypeID string, tr Transform) EntityID {
	id = s.ECS.CreateEntity(id)
	idCmp := Set(s.ECS, id, IdentityComponent{
		Kind:        kind,
		ArchetypeID: archetypeID,
	})
	if name != "" {
		idCmp.Name = name
	}
	Set(s.ECS, id, tr)
	return id
}

func (s *Stage) SetParent(childID, parentID EntityID) {
	if !s.ECS.HasEntity(childID) {
		return
	}

	if childHier, ok := Get[HierarchyComponent](s.ECS, childID); ok && childHier.Parent != uuid.Nil {
		if oldParentHier, exists := Get[HierarchyComponent](s.ECS, childHier.Parent); exists {
			oldParentHier.Children = slices.DeleteFunc(oldParentHier.Children, func(cid EntityID) bool {
				return cid == childID
			})
		}
		childHier.Parent = uuid.Nil
	}

	if parentID == uuid.Nil || !s.ECS.HasEntity(parentID) {
		return
	}

	childHier, ok := Get[HierarchyComponent](s.ECS, childID)
	if !ok {
		childHier = Set(s.ECS, childID, HierarchyComponent{})
	}
	childHier.Parent = parentID

	parentHier, ok := Get[HierarchyComponent](s.ECS, parentID)
	if !ok {
		parentHier = Set(s.ECS, parentID, HierarchyComponent{})
	}
	if !slices.Contains(parentHier.Children, childID) {
		parentHier.Children = append(parentHier.Children, childID)
	}
}

func (s *Stage) RemoveEntity(id EntityID) {
	if !s.ECS.HasEntity(id) {
		return
	}

	if h, ok := Get[HierarchyComponent](s.ECS, id); ok {
		if h.Parent != uuid.Nil {
			if parentHier, exists := Get[HierarchyComponent](s.ECS, h.Parent); exists {
				parentHier.Children = slices.DeleteFunc(parentHier.Children, func(cid EntityID) bool {
					return cid == id
				})
			}
		}
		for _, cid := range h.Children {
			if childHier, exists := Get[HierarchyComponent](s.ECS, cid); exists && childHier.Parent == id {
				childHier.Parent = uuid.Nil
			}
		}
	}

	s.ECS.DestroyEntity(id)
}

func (s *Stage) WorldTransform(id EntityID) (Transform, bool) {
	trPtr, ok := Get[Transform](s.ECS, id)
	if !ok {
		return Transform{}, false
	}

	tr := *trPtr
	h, hasHier := Get[HierarchyComponent](s.ECS, id)
	for depth := 0; hasHier && h.Parent != uuid.Nil && depth < 32; depth++ {
		parentTr, ok := Get[Transform](s.ECS, h.Parent)
		if !ok {
			break
		}
		tr = tr.Combine(*parentTr)
		h, hasHier = Get[HierarchyComponent](s.ECS, h.Parent)
	}
	return tr, true
}

func (s *Stage) AddNPC(npc *NPC, transform Transform) EntityID {
	if npc == nil {
		return uuid.Nil
	}

	entityID := npc.EntityID
	if entityID == uuid.Nil {
		entityID = uuid.New()
	}

	entityID = s.SpawnEntity(entityID, npc.Name, EntityNPC, npc.ArchetypeID, transform)

	npc.EntityID = entityID
	s.NPCs[npc.ID] = npc
	return entityID
}

func (s *Stage) RemoveNPC(id NPCID) {
	npc, ok := s.NPCs[id]
	if !ok {
		return
	}

	if npc.EntityID != uuid.Nil {
		s.RemoveEntity(npc.EntityID)
		npc.EntityID = uuid.Nil
	}
	delete(s.NPCs, id)
}

func (s *Stage) AddPlayer(p *Player, spawnID SpawnPointID) EntityID {
	if p == nil {
		return uuid.Nil
	}

	spawn := s.ResolveSpawnPoint(spawnID)
	spawn.Position = s.ClampPosition(spawn.Position)

	entityID := p.EntityID
	if entityID == uuid.Nil {
		entityID = uuid.New()
	}

	attr, err := s.RecalculateCharacterStats(entityID, p.Character.Attributes)
	if err != nil {
		//TODO: Log the error
		return uuid.Nil
	}
	maxHP := MaxHealthForCharacter(attr)
	if p.Health.Maximum == 0 || p.Health.IsDead() {
		p.Health = HealthComponent{Current: maxHP, Maximum: maxHP}
	} else {
		p.Health.Maximum = maxHP
		if p.Health.Current > maxHP {
			p.Health.Current = maxHP
		}
	}

	entityID = s.SpawnEntity(entityID, "", EntityPlayer, "", spawn)
	Set(s.ECS, entityID, MovementComponent{Speed: 5.0})
	Set(s.ECS, entityID, p.Health)
	Set(s.ECS, entityID, AttackableComponent{})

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
	if _, hasTr := Get[Transform](s.ECS, entityID); !hasTr {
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

	Set(s.ECS, entityID, spawn)

	if _, isDead := Get[DeathComponent](s.ECS, entityID); isDead {
		speed := 5.0
		if mc, ok := Get[MovementComponent](s.ECS, entityID); ok && mc.Speed > 0 {
			speed = mc.Speed
		}
		Set(s.ECS, entityID, MovementComponent{Speed: speed})
		attr, err := s.RecalculateCharacterStats(entityID, player.Character.Attributes)
		if err != nil {
			return err
		}
		maxHP := MaxHealthForCharacter(attr)
		restored := HealthComponent{Current: maxHP, Maximum: maxHP}
		player.Health = restored
		Set(s.ECS, entityID, restored)

		Remove[DeathComponent](s.ECS, entityID)
	}

	return nil
}

func (s *Stage) RemovePlayer(id character.CharacterID) {
	p, ok := s.Players[id]
	if !ok {
		return
	}

	if p.EntityID != uuid.Nil {
		if health, ok := Get[HealthComponent](s.ECS, p.EntityID); ok {
			p.Health = *health
		}
		s.RemoveEntity(p.EntityID)
		p.EntityID = uuid.Nil
	}
	delete(s.Players, id)
}

func (s *Stage) ResolveInteractable(actorID, targetID EntityID, expectedAction string) error {
	if Has[DeathComponent](s.ECS, actorID) {
		return fmt.Errorf("%w: dead actor cannot interact", ErrNotInteractable)
	}
	ic, ok := Get[InteractableComponent](s.ECS, targetID)
	if !ok {
		return fmt.Errorf("%w: target is not interactable", ErrNotInteractable)
	}
	if ic.Action != expectedAction {
		return fmt.Errorf("%w: target does not support this action", ErrNotInteractable)
	}

	actorTr, ok := s.WorldTransform(actorID)
	if !ok {
		return fmt.Errorf("%w: player entity not found", ErrEntityNotFound)
	}
	targetTr, ok := s.WorldTransform(targetID)
	if !ok {
		return fmt.Errorf("%w: target entity not found", ErrEntityNotFound)
	}

	dx := targetTr.Position.X - actorTr.Position.X
	dz := targetTr.Position.Z - actorTr.Position.Z
	dist := Vec3{X: dx, Z: dz}.Length()
	if dist > ic.Range+interactRangeTolerance {
		return fmt.Errorf("%w: target is out of range", ErrOutOfRange)
	}

	return nil
}

func (s *Stage) RecalculateCharacterStats(id EntityID, baseAttrs character.CharacterAttributes) (*AttributesComponent, error) {
	attrCmp := AttributesComponent{
		Vigor:     baseAttrs.Vigor,
		Might:     baseAttrs.Might,
		Quickness: baseAttrs.Quickness,
		Acuity:    baseAttrs.Acuity,
		Resolve:   baseAttrs.Resolve,
	}
	attr := Set(s.ECS, id, attrCmp)
	if attr == nil {
		return nil, fmt.Errorf("failed to set attributes component for entity %v", id)
	}

	return attr, nil
}

const maxRadiusSampleAttempts = 8

func (s *Stage) RandomPointInRadius(center Vec3, radius int32) Vec3 {
	if radius <= 0 {
		return s.ClampPosition(center)
	}
	var pt Vec3
	for range maxRadiusSampleAttempts {
		pt = RandomPointInRadius(center, radius).Position
		pt.Y = center.Y
		if s.IsInBounds(pt) {
			return pt
		}
	}
	return s.ClampPosition(pt)
}

func (s *Stage) Populate() error {
	for arch, source := range s.SpawnSources {
		if archDef, ok := s.Archetypes[arch]; ok {
			for range source.Capacity {
				tr, ok := s.ResolveRandomSpawnLocation(arch)
				if !ok {
					break
				}

				spawnTr := NewTransform(s.RandomPointInRadius(tr.Position, source.Radius))
				entityID := s.SpawnEntity(uuid.New(), source.Name, archDef.Kind, arch, spawnTr)
				Set(s.ECS, entityID, SpawnOriginComponent{
					Position: tr.Position,
					Radius:   source.Radius,
				})

				if err := applyComponents(s.ECS, entityID, archDef.Components, s.Appliers); err != nil {
					return fmt.Errorf(
						"populating stage %s: applying components for archetype %s: %w",
						s.Slug,
						archDef.ID,
						err,
					)
				}
				if err := applyComponents(s.ECS, entityID, source.Components, s.Appliers); err != nil {
					return fmt.Errorf(
						"populating stage %s: applying source components for entity %s: %w",
						s.Slug,
						archDef.ID,
						err,
					)
				}
			}
		}
	}
	return nil
}

func RandomPointInRadius(center Vec3, radius int32) Transform {
	angle := rand.Float64() * 2 * math.Pi
	distance := math.Sqrt(rand.Float64()) * float64(radius)

	return NewTransform(Vec3{X: center.X + distance*math.Cos(angle), Z: center.Z + distance*math.Sin(angle)})
}
