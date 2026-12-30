package character

import "errors"

const MaxCharactersPerAccount = 3

var (
	ErrInvalidAppearance = errors.New("character: invalid appearance")
	ErrTooManyCharacters = errors.New("character: maximum character slots reached")
)

type CharacterAppearance struct {
	Body        string `json:"body"`
	SkinColor   string `json:"skin_color"`
	Hair        string `json:"hair"`
	HairColor   string `json:"hair_color"`
	Beard       bool   `json:"beard"`
	Outfit      string `json:"outfit"`
	OutfitColor string `json:"outfit_color"`
	AccentColor string `json:"accent_color"`
	Pauldron    bool   `json:"pauldron"`
	Hood        bool   `json:"hood"`
}

var (
	validBodies = map[string]bool{
		"male":   true,
		"female": true,
	}
	validSkinColors = map[string]bool{
		"fair":  true,
		"warm":  true,
		"olive": true,
		"tan":   true,
		"brown": true,
		"deep":  true,
	}
	validHairs = map[string]bool{
		"none":          true,
		"simple_parted": true,
		"long":          true,
		"buns":          true,
		"buzzed":        true,
		"buzzed_female": true,
	}
	validHairColors = map[string]bool{
		"chestnut":      true,
		"dark_brown":    true,
		"black":         true,
		"golden_blonde": true,
		"auburn":        true,
		"copper_red":    true,
		"silver_grey":   true,
		"platinum":      true,
	}
	validOutfits = map[string]bool{
		"peasant": true,
		"ranger":  true,
	}
	validOutfitColors = map[string]bool{
		"forest":  true,
		"cobalt":  true,
		"crimson": true,
		"slate":   true,
		"ochre":   true,
		"umber":   true,
		"violet":  true,
		"linen":   true,
	}
)

func DefaultAppearance() CharacterAppearance {
	return CharacterAppearance{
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
	}
}

func (a CharacterAppearance) Normalize() CharacterAppearance {
	def := DefaultAppearance()
	if !validBodies[a.Body] {
		a.Body = def.Body
	}
	if !validSkinColors[a.SkinColor] {
		a.SkinColor = def.SkinColor
	}
	if !validHairs[a.Hair] {
		a.Hair = def.Hair
	}
	if !validHairColors[a.HairColor] {
		a.HairColor = def.HairColor
	}
	if !validOutfits[a.Outfit] {
		a.Outfit = def.Outfit
	}
	if !validOutfitColors[a.OutfitColor] {
		a.OutfitColor = def.OutfitColor
	}
	if !validOutfitColors[a.AccentColor] {
		a.AccentColor = def.AccentColor
	}
	return a
}

func (a CharacterAppearance) IsValid() bool {
	return validBodies[a.Body] &&
		validSkinColors[a.SkinColor] &&
		validHairs[a.Hair] &&
		validHairColors[a.HairColor] &&
		validOutfits[a.Outfit] &&
		validOutfitColors[a.OutfitColor] &&
		validOutfitColors[a.AccentColor]
}
