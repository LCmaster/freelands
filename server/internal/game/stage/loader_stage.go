package stage

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/LCmaster/freelands/server/internal/game/ecs"
	"github.com/LCmaster/freelands/server/internal/game/spatial"
	"github.com/LCmaster/freelands/server/internal/item"
	"github.com/google/uuid"
)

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
	Presentation     *StagePresentationDef           `json:"presentation,omitempty"`
	CollisionAsset   string                          `json:"collision_asset,omitempty"`
	TraversalAsset   string                          `json:"traversal_asset,omitempty"`
	TraversalSeams   []spatial.TraversalSeamDef      `json:"traversal_seams,omitempty"`
	PointsOfInterest map[string]PointOfInterestDef   `json:"points_of_interest,omitempty"`
	PatrolRoutes     map[string]PatrolRouteDef       `json:"patrol_routes,omitempty"`
	SpawnPoints      map[SpawnPointID]SpawnPointData `json:"spawn_points,omitempty"`
	SpawnSources     []SpawnSourceDefinition         `json:"spawn_sources,omitempty"`
	Entities         []StageEntityDef                `json:"entities,omitempty"`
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

	if err := sf.Presentation.Validate(bounds, sf.VisualAsset != ""); err != nil {
		return nil, err
	}
	stage := New(StageID(parsedID), sf.Slug, sf.Name, width, height, archetypes, reg)
	stage.Bounds = bounds
	stage.VisualAsset = sf.VisualAsset
	stage.Presentation = sf.Presentation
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
