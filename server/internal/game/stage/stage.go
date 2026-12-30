package stage

import (
	"encoding/json"
	"math"
	"time"

	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/game/ecs"
	"github.com/LCmaster/freelands/server/internal/game/spatial"
	"github.com/LCmaster/freelands/server/internal/item"
	"github.com/LCmaster/freelands/server/internal/progression"
	"github.com/LCmaster/freelands/server/internal/quest"
	"github.com/google/uuid"
)

type StageID uuid.UUID
type ArchetypeID string
type SpawnPointID string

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
	Locations       []spatial.Vec3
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

type Stage struct {
	ID           StageID
	Slug         string
	Name         string
	Width        float32
	Height       float32
	Bounds       spatial.Bounds
	VisualAsset  string
	Presentation *StagePresentationDef
	AssetDir     string
	Collision    *spatial.CollisionWorld
	Traversal    *spatial.TraversalWorld
	NavGrid      *spatial.NavGrid
	AI           *AIWorld
	NPCs         map[NPCID]*NPC
	Players      map[character.CharacterID]*Player
	SpawnPoints  map[SpawnPointID]spatial.Transform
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
	var bounds spatial.Bounds
	if width > 0 && height > 0 {
		bounds = spatial.Bounds{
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
		SpawnPoints:  make(map[SpawnPointID]spatial.Transform),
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

func (s *Stage) ClampPosition(pos spatial.Vec3) spatial.Vec3 {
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

func (s *Stage) IsInBounds(pos spatial.Vec3) bool {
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
