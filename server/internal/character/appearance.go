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

var defaultAppearanceCatalog = DefaultAppearanceCatalog()

func DefaultAppearance() CharacterAppearance {
	return defaultAppearanceCatalog.Default
}

func (a CharacterAppearance) Normalize() CharacterAppearance {
	return defaultAppearanceCatalog.Normalize(a)
}

func (a CharacterAppearance) IsValid() bool {
	return defaultAppearanceCatalog.IsValid(a)
}
