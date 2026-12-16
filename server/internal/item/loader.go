package item

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const dataSchemaVersion = 1

type ItemCatalogFile struct {
	Version  int              `json:"version"`
	Category string           `json:"category"`
	ItemDef  []ItemDefinition `json:"items"`
}

type Catalog struct {
	DataDir         string
	ItemDefinitions map[ItemDefinitionID]ItemDefinition
}

func (c *Catalog) Get(id ItemDefinitionID) (ItemDefinition, bool) {
	if c == nil {
		return ItemDefinition{}, false
	}
	def, ok := c.ItemDefinitions[id]
	return def, ok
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

func LoadCatalog(configuredDir string) (*Catalog, error) {
	dataDir, err := ResolveDataDir(configuredDir)
	if err != nil {
		return nil, err
	}

	itemDefs, err := loadItemDefinitions(filepath.Join(dataDir, "items"))
	if err != nil {
		return nil, err
	}

	catalog := &Catalog{
		DataDir:         dataDir,
		ItemDefinitions: itemDefs,
	}

	return catalog, nil
}

func loadItemDefinitions(root string) (map[ItemDefinitionID]ItemDefinition, error) {
	out := make(map[ItemDefinitionID]ItemDefinition)
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if !d.IsDir() && strings.HasSuffix(path, ".json") {
			relative, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}

			// Canonical item definition IDs begin with a leading "/" followed by their
			// relative path under data/items/ (for example, "/weapons/rusty_dagger").
			namespace := "/" + strings.TrimSuffix(
				filepath.ToSlash(relative),
				filepath.Ext(relative),
			)

			raw, err := os.ReadFile(path)
			if err != nil {
				return fmt.Errorf("read item %q: %w", path, err)
			}

			var catalog ItemCatalogFile
			if err := decodeStrictJSON(raw, &catalog); err != nil {
				return fmt.Errorf("parse item %q: %w", path, err)
			}
			if catalog.Version != dataSchemaVersion {
				return fmt.Errorf("item %q: unsupported version %d", path, catalog.Version)
			}

			for _, itemDef := range catalog.ItemDef {
				if itemDef.ID == "" {
					return fmt.Errorf("item %q: item id cannot be empty", path)
				}
				fullID := ItemDefinitionID(namespace + "/" + string(itemDef.ID))
				if _, dup := out[fullID]; dup {
					return fmt.Errorf("item %q: duplicate item id %q", path, fullID)
				}
				if itemDef.Slot == "" {
					itemDef.Slot = EquipmentNoSlot
				}
				itemDef.ID = fullID
				if err := itemDef.Validate(); err != nil {
					return fmt.Errorf("item %q: %w", path, err)
				}
				out[fullID] = itemDef
			}
		}

		return nil
	})

	if err != nil {
		return nil, err
	}

	return out, nil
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
