package quest

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/LCmaster/freelands/server/internal/item"
)

type Catalog struct {
	Definitions map[QuestID]Definition
}

func (c *Catalog) Get(id QuestID) (Definition, bool) {
	if c == nil {
		return Definition{}, false
	}
	def, ok := c.Definitions[id]
	return def, ok
}

func (c *Catalog) SortedDefinitions() []Definition {
	if c == nil || len(c.Definitions) == 0 {
		return nil
	}
	ids := make([]QuestID, 0, len(c.Definitions))
	for id := range c.Definitions {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	out := make([]Definition, len(ids))
	for i, id := range ids {
		out[i] = c.Definitions[id]
	}
	return out
}

func resolveDataDir(configured string) (string, error) {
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

func decodeStrictJSON(raw []byte, dst any) error {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return errors.New("JSON value cannot be empty or null")
	}
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return errors.New("unexpected trailing JSON content")
	}
	return nil
}

// LoadCatalog recursively loads and strictly validates all quest JSON files under `<dataDir>/quests/`.
func LoadCatalog(configuredDir string, items *item.Catalog, archetypeExists func(string) bool) (*Catalog, error) {
	dataDir, err := resolveDataDir(configuredDir)
	if err != nil {
		return nil, err
	}

	root := filepath.Join(dataDir, "quests")
	info, err := os.Stat(root)
	if err != nil {
		return nil, fmt.Errorf("stat %q: %w", root, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%q is not a directory", root)
	}

	var files []string
	if err := filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() || !strings.HasSuffix(path, ".json") {
			return nil
		}
		files = append(files, path)
		return nil
	}); err != nil {
		return nil, fmt.Errorf("walk %q: %w", root, err)
	}
	slices.Sort(files)

	defs := make(map[QuestID]Definition, len(files))
	for _, path := range files {
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read quest %q: %w", path, err)
		}
		var def Definition
		if err := decodeStrictJSON(raw, &def); err != nil {
			return nil, fmt.Errorf("parse quest %q: %w", path, err)
		}
		if err := def.Validate(items, archetypeExists); err != nil {
			return nil, fmt.Errorf("validate quest %q: %w", path, err)
		}
		if _, dup := defs[def.ID]; dup {
			return nil, fmt.Errorf("%w: duplicate quest id %q in %q", ErrInvalidQuest, def.ID, path)
		}
		defs[def.ID] = def
	}

	return &Catalog{Definitions: defs}, nil
}
