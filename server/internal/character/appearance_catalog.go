package character

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
)

const appearanceCatalogVersion = 1

var hexColorRE = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// AppearanceOption defines a selectable non-color option (body type, hairstyle).
type AppearanceOption struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// AppearanceOutfitOption defines an outfit option and which modular accessory toggles it supports.
type AppearanceOutfitOption struct {
	ID               string `json:"id"`
	Label            string `json:"label"`
	SupportsPauldron bool   `json:"supports_pauldron"`
	SupportsHood     bool   `json:"supports_hood"`
}

// AppearanceColorSwatch defines a selectable palette swatch.
type AppearanceColorSwatch struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Hex   string `json:"hex"`
}

// AppearanceCatalog is the authoritative, versioned definition of allowed character
// appearance options, palettes, default values, and optional reusable presets (e.g. for NPCs).
type AppearanceCatalog struct {
	Version      int                            `json:"version"`
	Default      CharacterAppearance            `json:"default"`
	Bodies       []AppearanceOption             `json:"bodies"`
	Outfits      []AppearanceOutfitOption       `json:"outfits"`
	Hairs        []AppearanceOption             `json:"hairs"`
	SkinColors   []AppearanceColorSwatch        `json:"skin_colors"`
	HairColors   []AppearanceColorSwatch        `json:"hair_colors"`
	OutfitColors []AppearanceColorSwatch        `json:"outfit_colors"`
	Presets      map[string]CharacterAppearance `json:"presets,omitempty"`

	bodySet        map[string]bool
	outfitByID     map[string]AppearanceOutfitOption
	hairSet        map[string]bool
	skinColorSet   map[string]bool
	hairColorSet   map[string]bool
	outfitColorSet map[string]bool
}

// DefaultAppearanceCatalog returns the built-in fallback catalog matching data/characters/appearance.json.
func DefaultAppearanceCatalog() *AppearanceCatalog {
	cat := &AppearanceCatalog{
		Version: appearanceCatalogVersion,
		Default: CharacterAppearance{
			Body:        "male",
			SkinColor:   "warm",
			Hair:        "simple_parted",
			HairColor:   "chestnut",
			Beard:       false,
			Outfit:      "ranger",
			OutfitColor: "cobalt",
			AccentColor: "umber",
			Pauldron:    true,
			Hood:        false,
		},
		Bodies: []AppearanceOption{
			{ID: "male", Label: "Male"},
			{ID: "female", Label: "Female"},
		},
		Outfits: []AppearanceOutfitOption{
			{ID: "peasant", Label: "Peasant", SupportsPauldron: false, SupportsHood: false},
			{ID: "ranger", Label: "Ranger", SupportsPauldron: true, SupportsHood: true},
		},
		Hairs: []AppearanceOption{
			{ID: "none", Label: "Bald"},
			{ID: "simple_parted", Label: "Parted"},
			{ID: "long", Label: "Long"},
			{ID: "buns", Label: "Buns"},
			{ID: "buzzed", Label: "Buzzed"},
			{ID: "buzzed_female", Label: "Short"},
		},
		SkinColors: []AppearanceColorSwatch{
			{ID: "fair", Label: "Fair", Hex: "#ffe6d6"},
			{ID: "warm", Label: "Warm", Hex: "#f2c5a6"},
			{ID: "olive", Label: "Olive", Hex: "#d9a982"},
			{ID: "tan", Label: "Tan", Hex: "#b8825a"},
			{ID: "brown", Label: "Brown", Hex: "#8a5a3c"},
			{ID: "deep", Label: "Deep", Hex: "#5a3825"},
		},
		HairColors: []AppearanceColorSwatch{
			{ID: "chestnut", Label: "Chestnut", Hex: "#6e3b1e"},
			{ID: "dark_brown", Label: "Dark Brown", Hex: "#362115"},
			{ID: "black", Label: "Black", Hex: "#1d1b1e"},
			{ID: "golden_blonde", Label: "Blonde", Hex: "#e6b65a"},
			{ID: "auburn", Label: "Auburn", Hex: "#96361b"},
			{ID: "copper_red", Label: "Copper", Hex: "#c45326"},
			{ID: "silver_grey", Label: "Silver", Hex: "#b3b8c2"},
			{ID: "platinum", Label: "Platinum", Hex: "#e2d8be"},
		},
		OutfitColors: []AppearanceColorSwatch{
			{ID: "forest", Label: "Forest", Hex: "#3f6e44"},
			{ID: "cobalt", Label: "Cobalt", Hex: "#3d5f94"},
			{ID: "crimson", Label: "Crimson", Hex: "#8f3232"},
			{ID: "slate", Label: "Slate", Hex: "#555c66"},
			{ID: "ochre", Label: "Ochre", Hex: "#b88635"},
			{ID: "umber", Label: "Umber", Hex: "#6b4c35"},
			{ID: "violet", Label: "Violet", Hex: "#5e467a"},
			{ID: "linen", Label: "Linen", Hex: "#cfc2aa"},
		},
		Presets: map[string]CharacterAppearance{},
	}
	if err := cat.buildAndValidate(); err != nil {
		panic(fmt.Sprintf("invalid default appearance catalog: %v", err))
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

// LoadAppearanceCatalog reads and strictly validates <dataDir>/characters/appearance.json.
func LoadAppearanceCatalog(dataDir string) (*AppearanceCatalog, error) {
	resolved, err := resolveDataDir(dataDir)
	if err != nil {
		return nil, err
	}
	path := filepath.Join(resolved, "characters", "appearance.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read %q: %w", path, err)
	}
	var cat AppearanceCatalog
	if err := decodeStrictJSON(raw, &cat); err != nil {
		return nil, fmt.Errorf("parse %q: %w", path, err)
	}
	if cat.Presets == nil {
		cat.Presets = map[string]CharacterAppearance{}
	}
	if err := cat.buildAndValidate(); err != nil {
		return nil, fmt.Errorf("validate %q: %w", path, err)
	}
	return &cat, nil
}

func buildOptionSet(field string, opts []AppearanceOption) (map[string]bool, error) {
	if len(opts) == 0 {
		return nil, fmt.Errorf("%s cannot be empty", field)
	}
	set := make(map[string]bool, len(opts))
	for _, opt := range opts {
		if opt.ID == "" || opt.Label == "" {
			return nil, fmt.Errorf("%s entry requires non-empty id and label", field)
		}
		if set[opt.ID] {
			return nil, fmt.Errorf("duplicate %s id %q", field, opt.ID)
		}
		set[opt.ID] = true
	}
	return set, nil
}

func buildSwatchSet(field string, swatches []AppearanceColorSwatch) (map[string]bool, error) {
	if len(swatches) == 0 {
		return nil, fmt.Errorf("%s cannot be empty", field)
	}
	set := make(map[string]bool, len(swatches))
	for _, sw := range swatches {
		if sw.ID == "" || sw.Label == "" {
			return nil, fmt.Errorf("%s entry requires non-empty id and label", field)
		}
		if !hexColorRE.MatchString(sw.Hex) {
			return nil, fmt.Errorf("%s entry %q has invalid hex color %q", field, sw.ID, sw.Hex)
		}
		if set[sw.ID] {
			return nil, fmt.Errorf("duplicate %s id %q", field, sw.ID)
		}
		set[sw.ID] = true
	}
	return set, nil
}

func (c *AppearanceCatalog) buildAndValidate() error {
	if c.Version != appearanceCatalogVersion {
		return fmt.Errorf("unsupported version %d (expected %d)", c.Version, appearanceCatalogVersion)
	}
	var err error
	if c.bodySet, err = buildOptionSet("bodies", c.Bodies); err != nil {
		return err
	}
	if len(c.Outfits) == 0 {
		return fmt.Errorf("outfits cannot be empty")
	}
	c.outfitByID = make(map[string]AppearanceOutfitOption, len(c.Outfits))
	for _, o := range c.Outfits {
		if o.ID == "" || o.Label == "" {
			return fmt.Errorf("outfits entry requires non-empty id and label")
		}
		if _, exists := c.outfitByID[o.ID]; exists {
			return fmt.Errorf("duplicate outfits id %q", o.ID)
		}
		c.outfitByID[o.ID] = o
	}
	if c.hairSet, err = buildOptionSet("hairs", c.Hairs); err != nil {
		return err
	}
	if c.skinColorSet, err = buildSwatchSet("skin_colors", c.SkinColors); err != nil {
		return err
	}
	if c.hairColorSet, err = buildSwatchSet("hair_colors", c.HairColors); err != nil {
		return err
	}
	if c.outfitColorSet, err = buildSwatchSet("outfit_colors", c.OutfitColors); err != nil {
		return err
	}
	if !c.isValid(c.Default) {
		return fmt.Errorf("default appearance %+v is invalid", c.Default)
	}
	for id, preset := range c.Presets {
		if id == "" {
			return fmt.Errorf("preset id cannot be empty")
		}
		if !c.isValid(preset) {
			return fmt.Errorf("preset %q appearance %+v is invalid", id, preset)
		}
	}
	return nil
}

func (c *AppearanceCatalog) isValid(a CharacterAppearance) bool {
	outfit, ok := c.outfitByID[a.Outfit]
	if !ok {
		return false
	}
	if a.Pauldron && !outfit.SupportsPauldron {
		return false
	}
	if a.Hood && !outfit.SupportsHood {
		return false
	}
	return c.bodySet[a.Body] &&
		c.skinColorSet[a.SkinColor] &&
		c.hairSet[a.Hair] &&
		c.hairColorSet[a.HairColor] &&
		c.outfitColorSet[a.OutfitColor] &&
		c.outfitColorSet[a.AccentColor]
}

// IsValid reports whether every field and accessory toggle of a is valid in this catalog.
func (c *AppearanceCatalog) IsValid(a CharacterAppearance) bool {
	if c == nil {
		return defaultAppearanceCatalog.isValid(a)
	}
	return c.isValid(a)
}

// Normalize replaces any invalid or missing field with the catalog's default and strips unsupported accessories.
func (c *AppearanceCatalog) Normalize(a CharacterAppearance) CharacterAppearance {
	if c == nil {
		return defaultAppearanceCatalog.Normalize(a)
	}
	def := c.Default
	if !c.bodySet[a.Body] {
		a.Body = def.Body
	}
	if !c.skinColorSet[a.SkinColor] {
		a.SkinColor = def.SkinColor
	}
	if !c.hairSet[a.Hair] {
		a.Hair = def.Hair
	}
	if !c.hairColorSet[a.HairColor] {
		a.HairColor = def.HairColor
	}
	outfit, ok := c.outfitByID[a.Outfit]
	if !ok {
		a.Outfit = def.Outfit
		outfit = c.outfitByID[a.Outfit]
	}
	if !c.outfitColorSet[a.OutfitColor] {
		a.OutfitColor = def.OutfitColor
	}
	if !c.outfitColorSet[a.AccentColor] {
		a.AccentColor = def.AccentColor
	}
	if !outfit.SupportsPauldron {
		a.Pauldron = false
	}
	if !outfit.SupportsHood {
		a.Hood = false
	}
	return a
}
