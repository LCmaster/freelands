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
	DisciplineDefense      DisciplineID = "defense"
	DisciplineBlades       DisciplineID = "blades"
	DisciplineStealth      DisciplineID = "stealth"
	DisciplineMarksmanship DisciplineID = "marksmanship"
	DisciplineWildcraft    DisciplineID = "wildcraft"
	DisciplineArtifice     DisciplineID = "artifice"
	DisciplineArcana       DisciplineID = "arcana"
	DisciplineRestoration  DisciplineID = "restoration"
)

// disciplineRing stores the canonical closed clockwise ordering of all nine disciplines.
var disciplineRing = [9]DisciplineID{
	DisciplineHeavyArms,
	DisciplineDefense,
	DisciplineBlades,
	DisciplineStealth,
	DisciplineMarksmanship,
	DisciplineWildcraft,
	DisciplineArtifice,
	DisciplineArcana,
	DisciplineRestoration,
}

func AllDisciplines() [9]DisciplineID {
	return disciplineRing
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
	Defense      uint16 `json:"defense"`
	Blades       uint16 `json:"blades"`
	Stealth      uint16 `json:"stealth"`
	Marksmanship uint16 `json:"marksmanship"`
	Wildcraft    uint16 `json:"wildcraft"`
	Artifice     uint16 `json:"artifice"`
	Arcana       uint16 `json:"arcana"`
	Restoration  uint16 `json:"restoration"`
}

func (d *Disciplines) fieldPtr(id DisciplineID) (*uint16, error) {
	switch id {
	case DisciplineHeavyArms:
		return &d.HeavyArms, nil
	case DisciplineDefense:
		return &d.Defense, nil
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
	default:
		return nil, ErrUnknownDiscipline
	}
}

func (d Disciplines) IsValid() bool {
	return d.HeavyArms <= MaxProficiency &&
		d.Defense <= MaxProficiency &&
		d.Blades <= MaxProficiency &&
		d.Stealth <= MaxProficiency &&
		d.Marksmanship <= MaxProficiency &&
		d.Wildcraft <= MaxProficiency &&
		d.Artifice <= MaxProficiency &&
		d.Arcana <= MaxProficiency &&
		d.Restoration <= MaxProficiency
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
		d.Defense,
		d.Blades,
		d.Stealth,
		d.Marksmanship,
		d.Wildcraft,
		d.Artifice,
		d.Arcana,
		d.Restoration,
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
