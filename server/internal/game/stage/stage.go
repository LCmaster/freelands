package stage

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"time"

	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/game/ecs"
	"github.com/LCmaster/freelands/server/internal/item"
	"github.com/LCmaster/freelands/server/internal/progression"
	"github.com/LCmaster/freelands/server/internal/quest"
	"github.com/google/uuid"
)

type StageID uuid.UUID
type ArchetypeID string
type SpawnPointID string

// type PlayerID uuid.UUID

const (
	DefaultSpawnPoint         SpawnPointID = "default"
	interactRangeTolerance                 = 0.15
	MaxInteractElevationDelta              = 2.0

	ActionDoorOpen          = "door.open"
	ActionDoorClose         = "door.close"
	ActionNPCTalk           = "npc.talk"
	ActionTargetAttack      = "target.attack"
	ActionItemPickup        = "item.pickup"
	ActionContainerOpen     = "container.open"
	ActionMerchantOpen      = "merchant.open"
	ActionContemplationOpen = "contemplation.open"

	ArchetypeLootBag = "/objects/containers/loot_bag"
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

type SpawnSource struct {
	Radius          int32
	Capacity        int32
	MinCapacity     int32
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
	EntityID          ecs.EntityID
	Health            HealthComponent
	Stamina           StaminaComponent
	Focus             FocusComponent
	Inventory         InventoryComponent
	Equipment         EquipmentComponent
	Progression       progression.CharacterState
	Quests            quest.CharacterState
	ConsumableReadyAt time.Time
}

type NPCID uuid.UUID

func NewNPCID() NPCID {
	return NPCID(uuid.New())
}

type NPC struct {
	ID          NPCID
	EntityID    ecs.EntityID
	ArchetypeID string
	Name        string
}

type StageBounds struct {
	MinX float64
	MaxX float64
	MinZ float64
	MaxZ float64
}

func (b StageBounds) IsValid() bool {
	return b.MinX < b.MaxX && b.MinZ < b.MaxZ
}

func (b StageBounds) Clamp(pos Vec3) Vec3 {
	if !b.IsValid() {
		return pos
	}
	pos.X = math.Max(b.MinX, math.Min(pos.X, b.MaxX))
	pos.Z = math.Max(b.MinZ, math.Min(pos.Z, b.MaxZ))
	return pos
}

func (b StageBounds) Contains(pos Vec3) bool {
	if !b.IsValid() {
		return true
	}
	return pos.X >= b.MinX && pos.X <= b.MaxX && pos.Z >= b.MinZ && pos.Z <= b.MaxZ
}

func (b StageBounds) Inset(margin float64) StageBounds {
	if margin <= 0 || !b.IsValid() {
		return b
	}
	halfX := (b.MaxX - b.MinX) * 0.5
	halfZ := (b.MaxZ - b.MinZ) * 0.5
	mx := math.Min(margin, halfX)
	mz := math.Min(margin, halfZ)
	return StageBounds{
		MinX: b.MinX + mx,
		MaxX: b.MaxX - mx,
		MinZ: b.MinZ + mz,
		MaxZ: b.MaxZ - mz,
	}
}

type Stage struct {
	ID           StageID
	Slug         string
	Name         string
	Width        float32
	Height       float32
	Bounds       StageBounds
	VisualAsset  string
	AssetDir     string
	Collision    *CollisionWorld
	Traversal    *TraversalWorld
	NavGrid      *NavGrid
	AI           *AIWorld
	NPCs         map[NPCID]*NPC
	Players      map[character.CharacterID]*Player
	SpawnPoints  map[SpawnPointID]Transform
	SpawnSources []*SpawnSource

	ECS         *ecs.Store
	Events      *EventBus
	Archetypes  map[string]ArchetypeDef
	ItemCatalog *item.Catalog
	Appliers    map[string]componentApplier
}

func New(id StageID, slug, name string, width, height float32, archetypes map[string]ArchetypeDef, appliers map[string]componentApplier) *Stage {
	if id.IsNil() {
		id = NewStageID()
	}
	var bounds StageBounds
	if width > 0 && height > 0 {
		bounds = StageBounds{
			MinX: 0,
			MaxX: float64(width),
			MinZ: 0,
			MaxZ: float64(height),
		}
	}
	return &Stage{
		ID:           id,
		Slug:         slug,
		Name:         name,
		Width:        width,
		Height:       height,
		Bounds:       bounds,
		NPCs:         make(map[NPCID]*NPC),
		Players:      make(map[character.CharacterID]*Player),
		SpawnPoints:  make(map[SpawnPointID]Transform),
		SpawnSources: make([]*SpawnSource, 0),
		ECS:          ecs.NewStore(),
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
	if s.Bounds.IsValid() {
		return s.Bounds.Clamp(pos)
	}
	if s.Width > 0 {
		pos.X = math.Max(0, math.Min(pos.X, float64(s.Width)))
	}
	if s.Height > 0 {
		pos.Z = math.Max(0, math.Min(pos.Z, float64(s.Height)))
	}
	return pos
}

func (s *Stage) IsInBounds(pos Vec3) bool {
	if s.Bounds.IsValid() {
		return s.Bounds.Contains(pos)
	}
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
	s.SpawnSources = append(s.SpawnSources, &SpawnSource{
		Radius:          def.Radius,
		Capacity:        def.Capacity,
		MinCapacity:     def.MinCapacity,
		Name:            def.Name,
		Archetype:       def.ArchetypeID,
		RespawnInterval: time.Duration(def.RespawnInterval),
		Locations:       append([]Vec3(nil), def.Locations...),
		Components:      def.Components,
	})
}

func (s *Stage) ResolveSpawnLocation(arch string, id int) (Transform, bool) {
	if id < 0 {
		return Transform{}, false
	}
	for _, src := range s.SpawnSources {
		if src != nil && src.Archetype == arch && id < len(src.Locations) {
			return NewTransform(src.Locations[id]), true
		}
	}
	return Transform{}, false
}

func (s *Stage) ResolveRandomSpawnLocation(arch string) (Transform, bool) {
	var matching []*SpawnSource
	for _, src := range s.SpawnSources {
		if src != nil && src.Archetype == arch && len(src.Locations) > 0 {
			matching = append(matching, src)
		}
	}
	if len(matching) == 0 {
		return Transform{}, false
	}
	chosen := matching[rand.IntN(len(matching))]
	return NewTransform(chosen.Locations[rand.IntN(len(chosen.Locations))]), true
}

func (s *Stage) SpawnEntity(id ecs.EntityID, name string, kind EntityKind, archetypeID string, tr Transform) ecs.EntityID {
	id = s.ECS.CreateEntity(id)
	idCmp := ecs.Set(s.ECS, id, IdentityComponent{
		Kind:        kind,
		ArchetypeID: archetypeID,
	})
	if name != "" {
		idCmp.Name = name
	}
	ecs.Set(s.ECS, id, tr)
	return id
}

func (s *Stage) SpawnItem(id ecs.EntityID, name string, def item.ItemDefinition, quantity int32, tr Transform) ecs.EntityID {
	if name == "" {
		name = def.Name
	}
	var instID item.ItemID
	if def.IsStackable() {
		if quantity <= 0 {
			quantity = 1
		} else if quantity > def.MaxStack {
			quantity = def.MaxStack
		}
	} else {
		quantity = 1
		instID = item.NewItemID()
	}
	id = s.SpawnEntity(id, name, EntityItem, "", tr)
	ecs.Set(s.ECS, id, ItemComponent{
		Entry: ItemEntry{
			DefinitionID: def.ID,
			InstanceID:   instID,
			Quantity:     quantity,
		},
	})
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

func (s *Stage) AddNPC(npc *NPC, transform Transform) ecs.EntityID {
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

var contemplationQuery = ecs.NewQuery(
	ecs.Comp[ContemplationComponent](),
	ecs.Comp[Transform](),
)

// IsAtPlaceOfContemplation reports whether entityID is within the radius of any
// Place of Contemplation entity in the stage.
func IsAtPlaceOfContemplation(s *Stage, entityID ecs.EntityID) bool {
	if s == nil || s.ECS == nil || entityID == uuid.Nil {
		return false
	}
	actorTr, ok := s.WorldTransform(entityID)
	if !ok {
		return false
	}
	for spotID := range contemplationQuery.Iter(s.ECS) {
		spot, ok := ecs.Get[ContemplationComponent](s.ECS, spotID)
		if !ok || spot.Radius <= 0 {
			continue
		}
		spotTr, ok := s.WorldTransform(spotID)
		if !ok {
			continue
		}
		dx := actorTr.Position.X - spotTr.Position.X
		dz := actorTr.Position.Z - spotTr.Position.Z
		if math.Abs(actorTr.Position.Y-spotTr.Position.Y) > MaxInteractElevationDelta {
			continue
		}
		if dx*dx+dz*dz <= spot.Radius*spot.Radius {
			return true
		}
	}
	return false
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
	if _, hasTr := ecs.Get[Transform](s.ECS, entityID); !hasTr {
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

func (s *Stage) ResolveInteractable(actorID, targetID ecs.EntityID, expectedAction string) error {
	if ecs.Has[DeathComponent](s.ECS, actorID) {
		return fmt.Errorf("%w: dead actor cannot interact", ErrNotInteractable)
	}
	ic, ok := ecs.Get[InteractableComponent](s.ECS, targetID)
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
	if dist > ic.Range+interactRangeTolerance || math.Abs(targetTr.Position.Y-actorTr.Position.Y) > MaxInteractElevationDelta {
		return fmt.Errorf("%w: target is out of range", ErrOutOfRange)
	}

	return nil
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

var spawnOriginLivingQuery = ecs.NewQuery(
	ecs.Comp[SpawnOriginComponent](),
).Without(
	ecs.Comp[DeathComponent](),
)

var respawnPendingQuery = ecs.NewQuery(
	ecs.Comp[RespawnComponent](),
)

func (s *Stage) CountLivingForSource(sourceIdx int) int32 {
	if s == nil || s.ECS == nil {
		return 0
	}
	var count int32
	for id := range spawnOriginLivingQuery.Iter(s.ECS) {
		if origin, ok := ecs.Get[SpawnOriginComponent](s.ECS, id); ok && origin.FromSpawnSource && origin.SourceIndex == sourceIdx {
			count++
		}
	}
	return count
}

func (s *Stage) CountPendingRespawnsForSource(sourceIdx int) int32 {
	if s == nil || s.ECS == nil {
		return 0
	}
	var count int32
	for id := range respawnPendingQuery.Iter(s.ECS) {
		if rc, ok := ecs.Get[RespawnComponent](s.ECS, id); ok && rc.SourceIndex == sourceIdx {
			count++
		}
	}
	return count
}

func (s *Stage) SpawnFromSource(sourceIdx int) (ecs.EntityID, error) {
	if sourceIdx < 0 || sourceIdx >= len(s.SpawnSources) {
		return uuid.Nil, fmt.Errorf("stage %s: spawn source index %d out of range", s.Slug, sourceIdx)
	}
	source := s.SpawnSources[sourceIdx]
	if source == nil || len(source.Locations) == 0 {
		return uuid.Nil, fmt.Errorf("stage %s: spawn source %d has no locations", s.Slug, sourceIdx)
	}
	archDef, ok := s.Archetypes[source.Archetype]
	if !ok {
		return uuid.Nil, fmt.Errorf("stage %s: unknown archetype %q for spawn source %d", s.Slug, source.Archetype, sourceIdx)
	}

	loc := source.Locations[rand.IntN(len(source.Locations))]
	spawnTr := NewTransform(s.RandomPointInRadius(loc, source.Radius))
	entityID := s.SpawnEntity(uuid.New(), source.Name, archDef.Kind, source.Archetype, spawnTr)
	ecs.Set(s.ECS, entityID, SpawnOriginComponent{
		Position:        loc,
		Radius:          source.Radius,
		FromSpawnSource: true,
		SourceIndex:     sourceIdx,
	})

	if err := applyComponents(s.ECS, entityID, archDef.Components, s.Appliers); err != nil {
		s.RemoveEntity(entityID)
		return uuid.Nil, fmt.Errorf(
			"populating stage %s: applying components for archetype %s: %w",
			s.Slug,
			archDef.ID,
			err,
		)
	}
	if err := applyComponents(s.ECS, entityID, source.Components, s.Appliers); err != nil {
		s.RemoveEntity(entityID)
		return uuid.Nil, fmt.Errorf(
			"populating stage %s: applying source components for entity %s: %w",
			s.Slug,
			archDef.ID,
			err,
		)
	}
	return entityID, nil
}

func (s *Stage) Populate() error {
	for idx, source := range s.SpawnSources {
		if source == nil || len(source.Locations) == 0 {
			continue
		}
		if _, ok := s.Archetypes[source.Archetype]; !ok {
			continue
		}
		for range source.Capacity {
			if _, err := s.SpawnFromSource(idx); err != nil {
				return err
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
