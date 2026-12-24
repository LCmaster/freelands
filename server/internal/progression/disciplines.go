package progression

import "errors"

type Stratum uint8

const (
	Novice Stratum = iota
	Apprentice
	Adept
	Veteran
	Elite
)

const (
	NoviceMax      = 199
	ApprenticeMax  = 399
	AdeptMax       = 599
	VeteranMax     = 799
	EliteMax       = 999
	MaxProficiency = uint16(EliteMax)
)

var (
	ErrUnknownDiscipline  = errors.New("progression: unknown discipline")
	ErrInvalidProficiency = errors.New("progression: invalid proficiency")
)

func (s Stratum) String() string {
	switch s {
	case Novice:
		return "novice"
	case Apprentice:
		return "apprentice"
	case Adept:
		return "adept"
	case Veteran:
		return "veteran"
	case Elite:
		return "elite"
	default:
		return "unknown"
	}
}

func (s Stratum) SpecializationCapacity() uint16 {
	switch s {
	case Novice:
		return 30
	case Apprentice:
		return 55
	case Adept:
		return 75
	case Veteran:
		return 90
	case Elite:
		return 100
	default:
		return 0
	}
}

func StratumFor(proficiency uint16) (Stratum, error) {
	if proficiency > MaxProficiency {
		return 0, ErrInvalidProficiency
	}
	switch {
	case proficiency <= NoviceMax:
		return Novice, nil
	case proficiency <= ApprenticeMax:
		return Apprentice, nil
	case proficiency <= AdeptMax:
		return Adept, nil
	case proficiency <= VeteranMax:
		return Veteran, nil
	default:
		return Elite, nil
	}
}

type DisciplineID string

const (
	DisciplineHeavyArms    DisciplineID = "heavy_arms"
	DisciplineBlades       DisciplineID = "blades"
	DisciplineStealth      DisciplineID = "stealth"
	DisciplineMarksmanship DisciplineID = "marksmanship"
	DisciplineWildcraft    DisciplineID = "wildcraft"
	DisciplineArtifice     DisciplineID = "artifice"
	DisciplineArcana       DisciplineID = "arcana"
	DisciplineRestoration  DisciplineID = "restoration"
	DisciplineUnarmed      DisciplineID = "unarmed"
)

// disciplineRing stores the canonical closed clockwise ordering of all nine disciplines.
var disciplineRing = [9]DisciplineID{
	DisciplineHeavyArms,
	DisciplineBlades,
	DisciplineStealth,
	DisciplineMarksmanship,
	DisciplineWildcraft,
	DisciplineArtifice,
	DisciplineArcana,
	DisciplineRestoration,
	DisciplineUnarmed,
}

type DisciplineMeta struct {
	ID          DisciplineID `json:"id"`
	Name        string       `json:"name"`
	Description string       `json:"description"`
	LeftID      DisciplineID `json:"left_id"`
	RightID     DisciplineID `json:"right_id"`
}

var disciplineMeta = [9]DisciplineMeta{
	{
		ID:          DisciplineHeavyArms,
		Name:        "Heavy Arms",
		Description: "Heavy weapons, crushing force, and armor penetration.",
		LeftID:      DisciplineUnarmed,
		RightID:     DisciplineBlades,
	},
	{
		ID:          DisciplineBlades,
		Name:        "Blades",
		Description: "Balanced bladed weaponry, precision strikes, and stamina efficiency.",
		LeftID:      DisciplineHeavyArms,
		RightID:     DisciplineStealth,
	},
	{
		ID:          DisciplineStealth,
		Name:        "Stealth",
		Description: "Concealment, reduced detection, and ambush precision.",
		LeftID:      DisciplineBlades,
		RightID:     DisciplineMarksmanship,
	},
	{
		ID:          DisciplineMarksmanship,
		Name:        "Marksmanship",
		Description: "Ranged precision, bowcraft, and attack accuracy.",
		LeftID:      DisciplineStealth,
		RightID:     DisciplineWildcraft,
	},
	{
		ID:          DisciplineWildcraft,
		Name:        "Wildcraft",
		Description: "Gathering, foraging, tracking, and wilderness survival.",
		LeftID:      DisciplineMarksmanship,
		RightID:     DisciplineArtifice,
	},
	{
		ID:          DisciplineArtifice,
		Name:        "Artifice",
		Description: "Traps, alchemy, coatings, and equipment maintenance.",
		LeftID:      DisciplineWildcraft,
		RightID:     DisciplineArcana,
	},
	{
		ID:          DisciplineArcana,
		Name:        "Arcana",
		Description: "Spellcasting potency and focused arcane theory.",
		LeftID:      DisciplineArtifice,
		RightID:     DisciplineRestoration,
	},
	{
		ID:          DisciplineRestoration,
		Name:        "Restoration",
		Description: "Healing potency, cleansing, and sustained recovery.",
		LeftID:      DisciplineArcana,
		RightID:     DisciplineUnarmed,
	},
	{
		ID:          DisciplineUnarmed,
		Name:        "Unarmed",
		Description: "Bare-handed combat mastery and physical conditioning.",
		LeftID:      DisciplineRestoration,
		RightID:     DisciplineHeavyArms,
	},
}

type SeamID string

type SeamDef struct {
	ID            SeamID       `json:"id"`
	LeftID        DisciplineID `json:"left_id"`
	RightID       DisciplineID `json:"right_id"`
	ArchetypeName string       `json:"archetype_name"`
	Theme         string       `json:"theme"`
}

var canonicalSeams = [9]SeamDef{
	{
		ID:            "heavy_arms__blades",
		LeftID:        DisciplineHeavyArms,
		RightID:       DisciplineBlades,
		ArchetypeName: "Knight / Vanguard",
		Theme:         "Martial weapon mastery and frontline versatility",
	},
	{
		ID:            "blades__stealth",
		LeftID:        DisciplineBlades,
		RightID:       DisciplineStealth,
		ArchetypeName: "Assassin / Rogue",
		Theme:         "Precision strikes, ambushes, and mobility",
	},
	{
		ID:            "stealth__marksmanship",
		LeftID:        DisciplineStealth,
		RightID:       DisciplineMarksmanship,
		ArchetypeName: "Sniper / Stalker",
		Theme:         "Positioning and unseen ranged takedowns",
	},
	{
		ID:            "marksmanship__wildcraft",
		LeftID:        DisciplineMarksmanship,
		RightID:       DisciplineWildcraft,
		ArchetypeName: "Ranger / Hunter",
		Theme:         "Tracking, terrain mastery, and bowcraft",
	},
	{
		ID:            "wildcraft__artifice",
		LeftID:        DisciplineWildcraft,
		RightID:       DisciplineArtifice,
		ArchetypeName: "Trapper / Alchemist",
		Theme:         "Poisons, snares, and field concoctions",
	},
	{
		ID:            "artifice__arcana",
		LeftID:        DisciplineArtifice,
		RightID:       DisciplineArcana,
		ArchetypeName: "Spellwright / Enchanter",
		Theme:         "Runes, arcane devices, and infused gear",
	},
	{
		ID:            "arcana__restoration",
		LeftID:        DisciplineArcana,
		RightID:       DisciplineRestoration,
		ArchetypeName: "Sage / Mystic",
		Theme:         "Focused spellcasting, wards, and recovery",
	},
	{
		ID:            "restoration__unarmed",
		LeftID:        DisciplineRestoration,
		RightID:       DisciplineUnarmed,
		ArchetypeName: "Ascetic / Monk",
		Theme:         "Body discipline, endurance, and inner restoration",
	},
	{
		ID:            "unarmed__heavy_arms",
		LeftID:        DisciplineUnarmed,
		RightID:       DisciplineHeavyArms,
		ArchetypeName: "Brawler / Grappler",
		Theme:         "Raw close-quarters power and brutal impact",
	},
}

func AllDisciplines() [9]DisciplineID {
	return disciplineRing
}

func AllDisciplineMeta() [9]DisciplineMeta {
	return disciplineMeta
}

func AllSeams() [9]SeamDef {
	return canonicalSeams
}

func FindSeam(a, b DisciplineID) (SeamDef, bool) {
	for _, s := range canonicalSeams {
		if (s.LeftID == a && s.RightID == b) || (s.LeftID == b && s.RightID == a) {
			return s, true
		}
	}
	return SeamDef{}, false
}

func FindSeamByID(id SeamID) (SeamDef, bool) {
	for _, s := range canonicalSeams {
		if s.ID == id {
			return s, true
		}
	}
	return SeamDef{}, false
}

func disciplineIndex(id DisciplineID) (int, bool) {
	for i, d := range disciplineRing {
		if d == id {
			return i, true
		}
	}
	return -1, false
}

func IsValidDiscipline(id DisciplineID) bool {
	_, ok := disciplineIndex(id)
	return ok
}

func Left(id DisciplineID) (DisciplineID, error) {
	idx, ok := disciplineIndex(id)
	if !ok {
		return "", ErrUnknownDiscipline
	}
	return disciplineRing[(idx+len(disciplineRing)-1)%len(disciplineRing)], nil
}

func Right(id DisciplineID) (DisciplineID, error) {
	idx, ok := disciplineIndex(id)
	if !ok {
		return "", ErrUnknownDiscipline
	}
	return disciplineRing[(idx+1)%len(disciplineRing)], nil
}

func AreAdjacent(a, b DisciplineID) bool {
	left, err := Left(a)
	if err != nil {
		return false
	}
	right, err := Right(a)
	if err != nil {
		return false
	}
	return b == left || b == right
}

type Disciplines struct {
	HeavyArms    uint16 `json:"heavy_arms"`
	Blades       uint16 `json:"blades"`
	Stealth      uint16 `json:"stealth"`
	Marksmanship uint16 `json:"marksmanship"`
	Wildcraft    uint16 `json:"wildcraft"`
	Artifice     uint16 `json:"artifice"`
	Arcana       uint16 `json:"arcana"`
	Restoration  uint16 `json:"restoration"`
	Unarmed      uint16 `json:"unarmed"`
}

func (d *Disciplines) fieldPtr(id DisciplineID) (*uint16, error) {
	switch id {
	case DisciplineHeavyArms:
		return &d.HeavyArms, nil
	case DisciplineBlades:
		return &d.Blades, nil
	case DisciplineStealth:
		return &d.Stealth, nil
	case DisciplineMarksmanship:
		return &d.Marksmanship, nil
	case DisciplineWildcraft:
		return &d.Wildcraft, nil
	case DisciplineArtifice:
		return &d.Artifice, nil
	case DisciplineArcana:
		return &d.Arcana, nil
	case DisciplineRestoration:
		return &d.Restoration, nil
	case DisciplineUnarmed:
		return &d.Unarmed, nil
	default:
		return nil, ErrUnknownDiscipline
	}
}

func (d Disciplines) IsValid() bool {
	return d.HeavyArms <= MaxProficiency &&
		d.Blades <= MaxProficiency &&
		d.Stealth <= MaxProficiency &&
		d.Marksmanship <= MaxProficiency &&
		d.Wildcraft <= MaxProficiency &&
		d.Artifice <= MaxProficiency &&
		d.Arcana <= MaxProficiency &&
		d.Restoration <= MaxProficiency &&
		d.Unarmed <= MaxProficiency
}

func (d Disciplines) Get(id DisciplineID) (uint16, error) {
	ptr, err := (&d).fieldPtr(id)
	if err != nil {
		return 0, err
	}
	return *ptr, nil
}

func (d *Disciplines) Set(id DisciplineID, value uint16) error {
	ptr, err := d.fieldPtr(id)
	if err != nil {
		return err
	}
	if value > MaxProficiency {
		return ErrInvalidProficiency
	}
	*ptr = value
	return nil
}

func (d *Disciplines) Add(id DisciplineID, delta uint16) (uint16, error) {
	ptr, err := d.fieldPtr(id)
	if err != nil {
		return 0, err
	}
	cur := *ptr
	if cur > MaxProficiency {
		return 0, ErrInvalidProficiency
	}
	if cur == MaxProficiency {
		return 0, nil
	}
	remaining := MaxProficiency - cur
	if delta >= remaining {
		*ptr = MaxProficiency
		return remaining, nil
	}
	*ptr = cur + delta
	return delta, nil
}

func (d Disciplines) Stratum(id DisciplineID) (Stratum, error) {
	val, err := d.Get(id)
	if err != nil {
		return 0, err
	}
	return StratumFor(val)
}

func (d Disciplines) HighestStratum() (Stratum, error) {
	maxVal := d.HeavyArms
	for _, v := range [...]uint16{
		d.Blades,
		d.Stealth,
		d.Marksmanship,
		d.Wildcraft,
		d.Artifice,
		d.Arcana,
		d.Restoration,
		d.Unarmed,
	} {
		if v > maxVal {
			maxVal = v
		}
	}
	return StratumFor(maxVal)
}

func (d Disciplines) SpecializationCapacity() (uint16, error) {
	st, err := d.HighestStratum()
	if err != nil {
		return 0, err
	}
	return st.SpecializationCapacity(), nil
}
