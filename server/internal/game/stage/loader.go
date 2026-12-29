package stage

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/LCmaster/freelands/server/internal/dialogue"
	"github.com/LCmaster/freelands/server/internal/game/ecs"
	"github.com/LCmaster/freelands/server/internal/game/spatial"
	"github.com/LCmaster/freelands/server/internal/item"
	"github.com/LCmaster/freelands/server/internal/progression"
	"github.com/google/uuid"
)

const dataSchemaVersion = 1

type TransformData struct {
	Position spatial.Vec3 `json:"position"`
	Rotation spatial.Vec3 `json:"rotation,omitempty"`
	Scale    spatial.Vec3 `json:"scale,omitempty"`
}

func (t TransformData) toTransform() spatial.Transform {
	scale := t.Scale
	if scale == (spatial.Vec3{}) {
		scale = spatial.Vec3{X: 1, Y: 1, Z: 1}
	}
	return spatial.Transform{
		Position: t.Position,
		Rotation: spatial.QuatFromEulerDegrees(t.Rotation),
		Scale:    scale,
	}
}

type SpawnPointData struct {
	Position spatial.Vec3 `json:"position"`
	Rotation spatial.Vec3 `json:"rotation,omitempty"`
}

func (s SpawnPointData) toTransform() spatial.Transform {
	return spatial.Transform{
		Position: s.Position,
		Rotation: spatial.QuatFromEulerDegrees(s.Rotation),
		Scale:    spatial.Vec3{X: 1, Y: 1, Z: 1},
	}
}

type SpawnSourceDefinition struct {
	ArchetypeID     string                     `json:"archetype_id"`
	Capacity        int32                      `json:"capacity"`
	MinCapacity     int32                      `json:"min_capacity,omitempty"`
	Radius          int32                      `json:"radius"`
	Name            string                     `json:"name"`
	RespawnInterval Duration                   `json:"respawn_interval"`
	Locations       []spatial.Vec3             `json:"locations,omitempty"`
	Components      map[string]json.RawMessage `json:"components,omitempty"`
}

type LootEntryDef struct {
	ItemID item.ItemDefinitionID `json:"item_id"`
	Chance float64               `json:"chance"`
	Min    int32                 `json:"min"`
	Max    int32                 `json:"max"`
}

type ArchetypeDef struct {
	ID                string                     `json:"id"`
	Name              string                     `json:"name"`
	Kind              EntityKind                 `json:"kind"`
	Category          string                     `json:"category,omitempty"`
	Model             string                     `json:"model,omitempty"`
	Thumbnail         string                     `json:"thumbnail,omitempty"`
	ProficiencyReward uint16                     `json:"proficiency_reward,omitempty"`
	Loot              []LootEntryDef             `json:"loot,omitempty"`
	Components        map[string]json.RawMessage `json:"components,omitempty"`
}

type ArchetypeCatalogFile struct {
	Version    int            `json:"version"`
	Archetypes []ArchetypeDef `json:"archetypes"`
}

type StageEntityDef struct {
	ID          string                     `json:"id"`
	Name        string                     `json:"name,omitempty"`
	Kind        EntityKind                 `json:"kind,omitempty"`
	ArchetypeID string                     `json:"archetype_id,omitempty"`
	ItemID      item.ItemDefinitionID      `json:"item_id,omitempty"`
	Quantity    int32                      `json:"quantity,omitempty"`
	ParentID    string                     `json:"parent_id,omitempty"`
	Transform   TransformData              `json:"transform"`
	SpawnPoint  string                     `json:"spawn_point,omitempty"`
	Components  map[string]json.RawMessage `json:"components,omitempty"`
}

type StageBoundsData struct {
	MinX float64 `json:"min_x"`
	MaxX float64 `json:"max_x"`
	MinZ float64 `json:"min_z"`
	MaxZ float64 `json:"max_z"`
}

func (b StageBoundsData) toBounds() spatial.Bounds {
	return spatial.Bounds{
		MinX: b.MinX,
		MaxX: b.MaxX,
		MinZ: b.MinZ,
		MaxZ: b.MaxZ,
	}
}

type StageFile struct {
	Version          int                             `json:"version"`
	ID               string                          `json:"id"`
	Slug             string                          `json:"slug"`
	Name             string                          `json:"name"`
	Width            float32                         `json:"width,omitempty"`
	Height           float32                         `json:"height,omitempty"`
	Bounds           *StageBoundsData                `json:"bounds,omitempty"`
	VisualAsset      string                          `json:"visual_asset,omitempty"`
	CollisionAsset   string                          `json:"collision_asset,omitempty"`
	TraversalAsset   string                          `json:"traversal_asset,omitempty"`
	TraversalSeams   []spatial.TraversalSeamDef      `json:"traversal_seams,omitempty"`
	PointsOfInterest map[string]PointOfInterestDef   `json:"points_of_interest,omitempty"`
	PatrolRoutes     map[string]PatrolRouteDef       `json:"patrol_routes,omitempty"`
	SpawnPoints      map[SpawnPointID]SpawnPointData `json:"spawn_points,omitempty"`
	SpawnSources     []SpawnSourceDefinition         `json:"spawn_sources,omitempty"`
	Entities         []StageEntityDef                `json:"entities,omitempty"`
}

type Catalog struct {
	DataDir      string
	Archetypes   map[string]ArchetypeDef
	Stages       []*Stage
	stagesBySlug map[string]*Stage
	stagesByID   map[StageID]*Stage
}

func (c *Catalog) ResolveStage(slugOrID string) (*Stage, error) {
	if s, ok := c.stagesBySlug[slugOrID]; ok {
		return s, nil
	}
	if parsed, err := uuid.Parse(slugOrID); err == nil {
		if s, ok := c.stagesByID[StageID(parsed)]; ok {
			return s, nil
		}
	}
	return nil, fmt.Errorf("stage %q not found", slugOrID)
}

type componentApplier func(store *ecs.Store, id ecs.EntityID, raw json.RawMessage) error

func newComponentRegistry() map[string]componentApplier {
	reg := make(map[string]componentApplier)
	registerDataComponent[MovementComponent](reg)
	registerDataComponent[HealthComponent](reg)
	registerDataComponent[InteractableComponent](reg)
	registerDataComponent[DoorComponent](reg)
	registerDataComponent[LockComponent](reg)
	registerDataComponent[PortalComponent](reg)
	registerDataComponent[DialogueComponent](reg)
	registerDataComponent[AIBehaviorComponent](reg)
	registerDataComponent[AIStateComponent](reg)
	registerDataComponent[NPCRoutineComponent](reg)
	registerDataComponent[TargetComponent](reg)
	registerDataComponent[AttackableComponent](reg)
	registerDataComponent[AttackStatsComponent](reg)
	registerDataComponent[SpawnOriginComponent](reg)
	registerDataComponent[LootContainerComponent](reg)
	registerDataComponent[ContemplationComponent](reg)
	return reg
}

func registerDataComponent[T ecs.Component](reg map[string]componentApplier) {
	var zero T
	name := zero.ComponentName()
	reg[name] = func(store *ecs.Store, id ecs.EntityID, raw json.RawMessage) error {
		var comp T
		if err := decodeStrictJSON(raw, &comp); err != nil {
			return fmt.Errorf("component %q: %w", name, err)
		}
		ecs.Set(store, id, comp)
		return nil
	}
}

func ResolveDataDir(configured string) (string, error) {
	if configured == "" {
		return "", errors.New("data directory path cannot be empty")
	}
	if info, err := os.Stat(configured); err == nil && info.IsDir() {
		return filepath.Clean(configured), nil
	}
	if !filepath.IsAbs(configured) {
		parent := filepath.Join("..", configured)
		if info, err := os.Stat(parent); err == nil && info.IsDir() {
			return filepath.Clean(parent), nil
		}
	}
	return "", fmt.Errorf("data directory %q not found", configured)
}

func LoadCatalog(configuredDir string, items *item.Catalog) (*Catalog, error) {
	dataDir, err := ResolveDataDir(configuredDir)
	if err != nil {
		return nil, err
	}

	reg := newComponentRegistry()

	archetypes, err := loadArchetypes(filepath.Join(dataDir, "archetypes"), items, reg)
	if err != nil {
		return nil, err
	}

	legacyPattern := filepath.Join(dataDir, "stages", "*.json")
	legacyPaths, err := filepath.Glob(legacyPattern)
	if err != nil {
		return nil, fmt.Errorf("glob stages %q: %w", legacyPattern, err)
	}
	folderPattern := filepath.Join(dataDir, "stages", "*", "stage.json")
	folderPaths, err := filepath.Glob(folderPattern)
	if err != nil {
		return nil, fmt.Errorf("glob folder stages %q: %w", folderPattern, err)
	}
	stagePaths := append(legacyPaths, folderPaths...)
	sort.Strings(stagePaths)
	if len(stagePaths) == 0 {
		return nil, fmt.Errorf("no stage files found in %q", filepath.Join(dataDir, "stages"))
	}

	catalog := &Catalog{
		DataDir:      dataDir,
		Archetypes:   archetypes,
		Stages:       make([]*Stage, 0, len(stagePaths)),
		stagesBySlug: make(map[string]*Stage, len(stagePaths)),
		stagesByID:   make(map[StageID]*Stage, len(stagePaths)),
	}

	for _, path := range stagePaths {
		stage, err := loadStageFile(path, archetypes, items, reg)
		if err != nil {
			return nil, fmt.Errorf("load stage %q: %w", path, err)
		}
		if _, dup := catalog.stagesBySlug[stage.Slug]; dup {
			return nil, fmt.Errorf("duplicate stage slug %q (%s)", stage.Slug, path)
		}
		if _, dup := catalog.stagesByID[stage.ID]; dup {
			return nil, fmt.Errorf("duplicate stage id %s (%s)", stage.ID, path)
		}
		catalog.Stages = append(catalog.Stages, stage)
		catalog.stagesBySlug[stage.Slug] = stage
		catalog.stagesByID[stage.ID] = stage
	}

	return catalog, nil
}

// ValidateDialogueReferences verifies that every archetype and entity carrying a
// DialogueComponent references a loaded dialogue definition.
func ValidateDialogueReferences(cat *Catalog, dialogues *dialogue.Catalog) error {
	if cat == nil {
		return nil
	}
	dialogueQuery := ecs.NewQuery(ecs.Comp[DialogueComponent]())
	for archID, arch := range cat.Archetypes {
		raw, ok := arch.Components["dialogue"]
		if !ok {
			continue
		}
		var dlg DialogueComponent
		if err := decodeStrictJSON(raw, &dlg); err != nil {
			return fmt.Errorf("archetype %q component \"dialogue\": %w", archID, err)
		}
		if strings.TrimSpace(dlg.DialogueID) == "" {
			return fmt.Errorf("archetype %q dialogue_id cannot be empty", archID)
		}
		if _, exists := dialogues.Get(dlg.DialogueID); !exists {
			return fmt.Errorf("archetype %q references unknown dialogue %q", archID, dlg.DialogueID)
		}
	}
	for _, s := range cat.Stages {
		if s == nil || s.ECS == nil {
			continue
		}
		for entityID := range dialogueQuery.Iter(s.ECS) {
			dlg, _ := ecs.Get[DialogueComponent](s.ECS, entityID)
			if strings.TrimSpace(dlg.DialogueID) == "" {
				return fmt.Errorf("stage %q entity %s dialogue_id cannot be empty", s.Slug, entityID)
			}
			if _, exists := dialogues.Get(dlg.DialogueID); !exists {
				return fmt.Errorf("stage %q entity %s references unknown dialogue %q", s.Slug, entityID, dlg.DialogueID)
			}
		}
	}
	return nil
}

func loadArchetypes(root string, items *item.Catalog, reg map[string]componentApplier) (map[string]ArchetypeDef, error) {
	out := make(map[string]ArchetypeDef)
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if !d.IsDir() && strings.HasSuffix(path, ".json") {
			relative, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}

			// Canonical archetype IDs begin with a leading "/" followed by their relative
			// path under data/archetypes/ (for example, "/creatures/wildlife/wolf").
			namespace := "/" + strings.TrimSuffix(
				filepath.ToSlash(relative),
				filepath.Ext(relative),
			)

			raw, err := os.ReadFile(path)
			if err != nil {
				return fmt.Errorf("read archetypes %q: %w", path, err)
			}

			var catalog ArchetypeCatalogFile
			if err := decodeStrictJSON(raw, &catalog); err != nil {
				return fmt.Errorf("parse archetypes %q: %w", path, err)
			}
			if catalog.Version != dataSchemaVersion {
				return fmt.Errorf("archetypes %q: unsupported version %d", path, catalog.Version)
			}

			scratchStore := ecs.NewStore()
			for _, arch := range catalog.Archetypes {
				if arch.ID == "" {
					return fmt.Errorf("archetypes %q: archetype id cannot be empty", path)
				}
				if _, dup := out[arch.ID]; dup {
					return fmt.Errorf("archetypes %q: duplicate archetype id %q", path, arch.ID)
				}
				if !isValidEntityKind(arch.Kind) {
					return fmt.Errorf("archetypes %q: archetype %q has invalid kind %q", path, arch.ID, arch.Kind)
				}
				scratchID := scratchStore.CreateEntity(uuid.New())
				if err := applyComponents(scratchStore, scratchID, arch.Components, reg); err != nil {
					return fmt.Errorf("archetypes %q: archetype %q: %w", path, arch.ID, err)
				}
				scratchStore.DestroyEntity(scratchID)
				if arch.ProficiencyReward > progression.MaxProficiency {
					return fmt.Errorf("archetypes %q: archetype %q proficiency_reward %d exceeds max %d", path, arch.ID, arch.ProficiencyReward, progression.MaxProficiency)
				}
				for _, lootEntry := range arch.Loot {
					if lootEntry.Chance <= 0 || lootEntry.Chance > 1 {
						return fmt.Errorf("archetypes %q: archetype %q loot %q invalid chance %v", path, arch.ID, lootEntry.ItemID, lootEntry.Chance)
					}
					if lootEntry.Min < 1 || lootEntry.Max < lootEntry.Min {
						return fmt.Errorf("archetypes %q: archetype %q loot %q invalid range [%d..%d]", path, arch.ID, lootEntry.ItemID, lootEntry.Min, lootEntry.Max)
					}
					if _, ok := items.Get(lootEntry.ItemID); !ok {
						return fmt.Errorf("archetypes %q: archetype %q references unknown loot item %q", path, arch.ID, lootEntry.ItemID)
					}
				}
				out[namespace+"/"+arch.ID] = arch
			}

		}

		return nil
	})

	if err != nil {
		return nil, err
	}

	return out, nil
}

func loadStageFile(path string, archetypes map[string]ArchetypeDef, items *item.Catalog, reg map[string]componentApplier) (*Stage, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var sf StageFile
	if err := decodeStrictJSON(raw, &sf); err != nil {
		return nil, err
	}
	if sf.Version != dataSchemaVersion {
		return nil, fmt.Errorf("unsupported version %d", sf.Version)
	}
	parsedID, err := uuid.Parse(sf.ID)
	if err != nil || parsedID == uuid.Nil {
		return nil, fmt.Errorf("invalid stage id %q", sf.ID)
	}
	if sf.Slug == "" {
		return nil, errors.New("stage slug cannot be empty")
	}
	if sf.Name == "" {
		return nil, errors.New("stage name cannot be empty")
	}
	var bounds spatial.Bounds
	width := sf.Width
	height := sf.Height
	if sf.Bounds != nil {
		bounds = sf.Bounds.toBounds()
		if !bounds.IsValid() {
			return nil, fmt.Errorf("stage bounds must satisfy min_x < max_x and min_z < max_z (got %+v)", *sf.Bounds)
		}
		width = float32(bounds.MaxX - bounds.MinX)
		height = float32(bounds.MaxZ - bounds.MinZ)
	} else {
		if sf.Width <= 0 || sf.Height <= 0 {
			return nil, fmt.Errorf("stage dimensions must be > 0 (got %.2fx%.2f)", sf.Width, sf.Height)
		}
		bounds = spatial.Bounds{
			MinX: 0,
			MaxX: float64(sf.Width),
			MinZ: 0,
			MaxZ: float64(sf.Height),
		}
	}

	stage := New(StageID(parsedID), sf.Slug, sf.Name, width, height, archetypes, reg)
	stage.Bounds = bounds
	stage.VisualAsset = sf.VisualAsset
	stage.AssetDir = filepath.Dir(path)
	stage.ItemCatalog = items

	if sf.CollisionAsset != "" {
		colPath, err := resolveStageAssetPath(stage.AssetDir, sf.CollisionAsset)
		if err != nil {
			return nil, fmt.Errorf("collision_asset: %w", err)
		}
		colWorld, err := spatial.LoadCollisionGLB(colPath)
		if err != nil {
			return nil, err
		}
		stage.Collision = colWorld
	}

	if sf.TraversalAsset != "" {
		trvPath, err := resolveStageAssetPath(stage.AssetDir, sf.TraversalAsset)
		if err != nil {
			return nil, fmt.Errorf("traversal_asset: %w", err)
		}
		trvWorld, err := spatial.LoadTraversalGLB(trvPath, sf.TraversalSeams)
		if err != nil {
			return nil, err
		}
		stage.Traversal = trvWorld
		stage.NavGrid = spatial.BuildNavGrid(stage.Traversal, stage.Collision)
	}
	aiWorld, err := BuildAIWorld(sf.PointsOfInterest, sf.PatrolRoutes, stage.NavGrid, stage.Bounds)
	if err != nil {
		return nil, err
	}
	stage.AI = aiWorld
	for spID, sp := range sf.SpawnPoints {
		if spID == "" {
			return nil, errors.New("spawn point id cannot be empty")
		}
		stage.SetSpawnPoint(spID, sp.toTransform())
	}
	for _, ssDef := range sf.SpawnSources {
		if ssDef.Capacity < 0 || ssDef.MinCapacity < 0 || ssDef.MinCapacity > ssDef.Capacity {
			return nil, fmt.Errorf("invalid spawn source %q capacities (capacity=%d, min_capacity=%d)", ssDef.ArchetypeID, ssDef.Capacity, ssDef.MinCapacity)
		}
		stage.SetSpawnSource(ssDef)
	}

	entityIDs := make(map[ecs.EntityID]struct{}, len(sf.Entities))
	parents := make(map[ecs.EntityID]ecs.EntityID)

	for _, ent := range sf.Entities {
		eid, err := uuid.Parse(ent.ID)
		if err != nil || eid == uuid.Nil {
			return nil, fmt.Errorf("invalid entity id %q", ent.ID)
		}
		if _, dup := entityIDs[eid]; dup {
			return nil, fmt.Errorf("duplicate entity id %s", eid)
		}
		entityIDs[eid] = struct{}{}

		if ent.ArchetypeID != "" && ent.ItemID != "" {
			return nil, fmt.Errorf("entity %s cannot specify both archetype_id and item_id", eid)
		}
		if ent.Quantity < 0 {
			return nil, fmt.Errorf("entity %s quantity cannot be negative", eid)
		}
		if ent.Quantity > 0 && ent.ItemID == "" {
			return nil, fmt.Errorf("entity %s quantity requires item_id", eid)
		}

		if ent.ItemID != "" {
			itemDef, ok := items.Get(ent.ItemID)
			if !ok {
				return nil, fmt.Errorf("entity %s references unknown item %q", eid, ent.ItemID)
			}
			if ent.Kind != "" && ent.Kind != EntityItem {
				return nil, fmt.Errorf("entity %s with item_id must have kind %q, got %q", eid, EntityItem, ent.Kind)
			}
			if itemDef.IsStackable() {
				if ent.Quantity > itemDef.MaxStack {
					return nil, fmt.Errorf("entity %s stack quantity %d exceeds max_stack %d", eid, ent.Quantity, itemDef.MaxStack)
				}
			} else if ent.Quantity > 1 {
				return nil, fmt.Errorf("entity %s non-stackable item %q cannot have quantity %d", eid, ent.ItemID, ent.Quantity)
			}
			stage.SpawnItem(eid, ent.Name, itemDef, ent.Quantity, ent.Transform.toTransform())
		} else {
			var arch ArchetypeDef
			hasArch := false
			if ent.ArchetypeID != "" {
				var ok bool
				arch, ok = archetypes[ent.ArchetypeID]
				if !ok {
					return nil, fmt.Errorf("entity %s references unknown archetype %q", eid, ent.ArchetypeID)
				}
				hasArch = true
			}

			kind := ent.Kind
			if kind == "" && hasArch {
				kind = arch.Kind
			}
			if !isValidEntityKind(kind) {
				return nil, fmt.Errorf("entity %s has invalid or missing kind %q", eid, kind)
			}
			if kind == EntityItem {
				return nil, fmt.Errorf("entity %s with kind %q requires item_id", eid, EntityItem)
			}

			if kind == "npc" {
				npc := &NPC{
					ID:          NewNPCID(),
					EntityID:    eid,
					ArchetypeID: ent.ArchetypeID,
					Name:        ent.Name,
				}
				stage.AddNPC(npc, ent.Transform.toTransform())
			} else {
				stage.SpawnEntity(eid, ent.Name, kind, ent.ArchetypeID, ent.Transform.toTransform())
			}

			if hasArch {
				if err := applyComponents(stage.ECS, eid, arch.Components, reg); err != nil {
					return nil, fmt.Errorf("entity %s archetype %q: %w", eid, ent.ArchetypeID, err)
				}
			}
		}
		if err := applyComponents(stage.ECS, eid, ent.Components, reg); err != nil {
			return nil, fmt.Errorf("entity %s: %w", eid, err)
		}
		if lc, hasLC := ecs.Get[LootContainerComponent](stage.ECS, eid); hasLC {
			for i := range lc.Items {
				entry := &lc.Items[i]
				if entry.IsEmpty() {
					continue
				}
				def, ok := items.Get(entry.DefinitionID)
				if !ok {
					return nil, fmt.Errorf("entity %s loot_container references unknown item %q", eid, entry.DefinitionID)
				}
				if entry.Quantity <= 0 {
					entry.Quantity = 1
				}
				if def.IsStackable() {
					if entry.Quantity > def.MaxStack {
						return nil, fmt.Errorf("entity %s loot_container item %q quantity %d exceeds max_stack %d", eid, entry.DefinitionID, entry.Quantity, def.MaxStack)
					}
					entry.InstanceID = item.ItemID{}
				} else {
					if entry.Quantity != 1 {
						return nil, fmt.Errorf("entity %s loot_container non-stackable item %q must have quantity 1", eid, entry.DefinitionID)
					}
					if entry.InstanceID.IsNil() {
						entry.InstanceID = item.NewItemID()
					}
				}
			}
		}

		if ent.ParentID != "" {
			pid, err := uuid.Parse(ent.ParentID)
			if err != nil || pid == uuid.Nil {
				return nil, fmt.Errorf("entity %s has invalid parent_id %q", eid, ent.ParentID)
			}
			if pid == eid {
				return nil, fmt.Errorf("entity %s cannot parent itself", eid)
			}
			parents[eid] = pid
		}
	}

	for childID, parentID := range parents {
		if _, ok := entityIDs[parentID]; !ok {
			return nil, fmt.Errorf("entity %s references unknown parent_id %s", childID, parentID)
		}
		if err := checkParentCycle(childID, parents); err != nil {
			return nil, err
		}
		stage.SetParent(childID, parentID)
	}

	if err := stage.Populate(); err != nil {
		return nil, err
	}
	if err := validateNPCRoutines(stage); err != nil {
		return nil, err
	}

	return stage, nil
}

func checkParentCycle(start ecs.EntityID, parents map[ecs.EntityID]ecs.EntityID) error {
	seen := map[ecs.EntityID]struct{}{start: {}}
	cur := start
	for {
		parent, ok := parents[cur]
		if !ok {
			return nil
		}
		if _, dup := seen[parent]; dup {
			return fmt.Errorf("hierarchy cycle detected involving entity %s", start)
		}
		seen[parent] = struct{}{}
		cur = parent
	}
}

func applyComponents(store *ecs.Store, id ecs.EntityID, comps map[string]json.RawMessage, reg map[string]componentApplier) error {
	for name, raw := range comps {
		apply, ok := reg[name]
		if !ok {
			return fmt.Errorf("unknown component %q", name)
		}
		if err := apply(store, id, raw); err != nil {
			return err
		}
		if name == "dialogue" {
			if dlg, ok := ecs.Get[DialogueComponent](store, id); ok && strings.TrimSpace(dlg.DialogueID) == "" {
				return fmt.Errorf("component %q: dialogue_id cannot be empty", name)
			}
		}
	}
	return nil
}

func isValidEntityKind(kind EntityKind) bool {
	switch kind {
	case EntityPlayer, EntityNPC, EntityCreature, EntityObject, EntityLocation, EntityItem:
		return true
	default:
		return false
	}
}

func resolveStageAssetPath(stageDir, relPath string) (string, error) {
	if filepath.IsAbs(relPath) {
		return "", fmt.Errorf("asset path %q must be relative to stage directory", relPath)
	}
	absDir, err := filepath.Abs(stageDir)
	if err != nil {
		return "", err
	}
	candidate := filepath.Clean(filepath.Join(absDir, relPath))
	rel, err := filepath.Rel(absDir, candidate)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("asset path %q escapes stage directory", relPath)
	}
	return candidate, nil
}

func decodeStrictJSON(data []byte, dst any) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return errors.New("JSON value cannot be empty or null")
	}
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	var trailing any
	if err := dec.Decode(&trailing); err != io.EOF {
		return errors.New("unexpected trailing JSON data")
	}
	return nil
}

type Duration time.Duration

func (d Duration) MarshalJSON() ([]byte, error) {
	return json.Marshal(time.Duration(d).String())
}

func (d *Duration) UnmarshalJSON(b []byte) error {
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	switch value := v.(type) {
	case float64:
		// Handle standard numeric nanoseconds
		*d = Duration(time.Duration(value))
		return nil
	case string:
		// Handle human-readable strings like "5s", "2m30s"
		tmp, err := time.ParseDuration(value)
		if err != nil {
			return err
		}
		*d = Duration(tmp)
		return nil
	default:
		return errors.New("invalid duration")
	}
}
