package stage

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/LCmaster/freelands/server/internal/item"
	"github.com/google/uuid"
)

const dataSchemaVersion = 1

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
