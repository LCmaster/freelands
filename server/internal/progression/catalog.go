package progression

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const catalogSchemaVersion = 1

type techniqueCatalogFile struct {
	Version    int            `json:"version"`
	Discipline string         `json:"discipline"`
	Techniques []TechniqueDef `json:"techniques"`
}

func decodeStrictJSON(raw []byte, dst any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return fmt.Errorf("unexpected trailing JSON content")
	}
	return nil
}

// DefaultCatalog returns the canonical 9-discipline, 9-seam progression catalog
// with an empty technique registry.
func DefaultCatalog() *Catalog {
	cat := &Catalog{
		Disciplines: AllDisciplineMeta(),
		Seams:       AllSeams(),
		Techniques:  make(map[TechniqueID]TechniqueDef),
	}
	if err := cat.Validate(); err != nil {
		panic(fmt.Sprintf("invalid default progression catalog: %v", err))
	}
	return cat
}

func resolveDataDir(configured string) (string, error) {
	if configured == "" {
		return "", fmt.Errorf("data directory path cannot be empty")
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

// LoadCatalog recursively reads and strictly validates technique files under
// `<dataDir>/techniques/`.
//
// Canonical technique IDs are path-derived like `data/items/`:
//   - `<dataDir>/techniques/blades.json` with id `"quick_slash"` -> `"/blades/quick_slash"`
//   - `<dataDir>/techniques/seams/blades__stealth.json` with id `"hamstring"` -> `"/seams/blades__stealth/hamstring"`
func LoadCatalog(dataDir string) (*Catalog, error) {
	resolved, err := resolveDataDir(dataDir)
	if err != nil {
		return nil, err
	}
	root := filepath.Join(resolved, "techniques")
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

	techs := make(map[TechniqueID]TechniqueDef)
	for _, path := range files {
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return nil, fmt.Errorf("rel %q: %w", path, err)
		}
		relSlash := filepath.ToSlash(rel)
		namespace := "/" + strings.TrimSuffix(relSlash, ".json")

		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read %q: %w", path, err)
		}
		var tf techniqueCatalogFile
		if err := decodeStrictJSON(raw, &tf); err != nil {
			return nil, fmt.Errorf("parse %q: %w", path, err)
		}
		if tf.Version != catalogSchemaVersion {
			return nil, fmt.Errorf("%q: unsupported version %d", path, tf.Version)
		}
		if tf.Discipline == "" {
			return nil, fmt.Errorf("%w: %q: missing discipline header", ErrInvalidCatalog, path)
		}

		var headerDisciplines []DisciplineID
		var headerSeam SeamID
		if IsValidDiscipline(DisciplineID(tf.Discipline)) {
			expectedRel := tf.Discipline + ".json"
			if relSlash != expectedRel {
				return nil, fmt.Errorf("%w: %q: discipline %q must live at %q", ErrInvalidCatalog, path, tf.Discipline, expectedRel)
			}
			headerDisciplines = []DisciplineID{DisciplineID(tf.Discipline)}
		} else if seam, ok := FindSeamByID(SeamID(tf.Discipline)); ok {
			expectedRel := "seams/" + string(seam.ID) + ".json"
			if relSlash != expectedRel {
				return nil, fmt.Errorf("%w: %q: seam %q must live at %q", ErrInvalidCatalog, path, tf.Discipline, expectedRel)
			}
			headerDisciplines = []DisciplineID{seam.LeftID, seam.RightID}
			headerSeam = seam.ID
		} else {
			return nil, fmt.Errorf("%w: %q: unknown discipline or seam %q", ErrInvalidCatalog, path, tf.Discipline)
		}

		for _, t := range tf.Techniques {
			if t.ID == "" {
				return nil, fmt.Errorf("%w: %q: technique id cannot be empty", ErrInvalidCatalog, path)
			}
			if strings.Contains(string(t.ID), "/") {
				return nil, fmt.Errorf("%w: %q: local technique id %q must not contain '/'", ErrInvalidCatalog, path, t.ID)
			}
			fullID := TechniqueID(namespace + "/" + string(t.ID))
			if _, dup := techs[fullID]; dup {
				return nil, fmt.Errorf("%w: %q: duplicate technique id %q", ErrInvalidCatalog, path, fullID)
			}

			if len(t.DisciplineIDs) == 0 {
				t.DisciplineIDs = slices.Clone(headerDisciplines)
			} else if !slices.Equal(t.DisciplineIDs, headerDisciplines) {
				return nil, fmt.Errorf("%w: %q: technique %q discipline_ids %v do not match header %v", ErrInvalidCatalog, path, t.ID, t.DisciplineIDs, headerDisciplines)
			}
			if t.SeamID == "" {
				t.SeamID = headerSeam
			} else if t.SeamID != headerSeam {
				return nil, fmt.Errorf("%w: %q: technique %q seam_id %q does not match header %q", ErrInvalidCatalog, path, t.ID, t.SeamID, headerSeam)
			}

			if t.Stratum == 0 {
				if len(t.Requirements) > 0 {
					var maxReq uint16
					for _, r := range t.Requirements {
						if r.MinProficiency > maxReq {
							maxReq = r.MinProficiency
						}
					}
					st, err := StratumFor(maxReq)
					if err != nil {
						return nil, fmt.Errorf("%w: %q: technique %q: %v", ErrInvalidCatalog, path, t.ID, err)
					}
					t.Stratum = st
				} else {
					t.Stratum = Novice
				}
			}

			if t.Requirements == nil {
				t.Requirements = []DisciplineRequirement{}
			}
			if t.Allocations == nil {
				t.Allocations = []DisciplineAllocation{}
			}
			if t.PrerequisiteTechniqueIDs == nil {
				t.PrerequisiteTechniqueIDs = []TechniqueID{}
			}
			if t.RelatedTechniqueIDs == nil {
				t.RelatedTechniqueIDs = []TechniqueID{}
			}
			t.ID = fullID
			t.EffectDefined = t.Effect != nil
			techs[fullID] = t
		}
	}

	cat := &Catalog{
		Disciplines: AllDisciplineMeta(),
		Seams:       AllSeams(),
		Techniques:  techs,
	}
	if err := cat.Validate(); err != nil {
		return nil, err
	}
	return cat, nil
}
