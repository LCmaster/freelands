package stage

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/LCmaster/freelands/server/internal/game/ecs"
	"github.com/LCmaster/freelands/server/internal/item"
	"github.com/LCmaster/freelands/server/internal/progression"
	"github.com/google/uuid"
)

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
