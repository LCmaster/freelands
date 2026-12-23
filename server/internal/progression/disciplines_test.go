package progression

import (
	"errors"
	"math"
	"testing"
)

func TestDisciplinesZeroValue(t *testing.T) {
	var d Disciplines
	if !d.IsValid() {
		t.Fatal("expected zero-value Disciplines to be valid")
	}
	if got, err := d.HighestStratum(); err != nil || got != Novice {
		t.Fatalf("HighestStratum() = (%v, %v), want (Novice, nil)", got, err)
	}
	if got, err := d.SpecializationCapacity(); err != nil || got != 30 {
		t.Fatalf("SpecializationCapacity() = (%d, %v), want (30, nil)", got, err)
	}
	for _, id := range AllDisciplines() {
		val, err := d.Get(id)
		if err != nil {
			t.Fatalf("Get(%q) unexpected error: %v", id, err)
		}
		if val != 0 {
			t.Fatalf("expected %q to start at 0, got %d", id, val)
		}
		st, err := d.Stratum(id)
		if err != nil {
			t.Fatalf("Stratum(%q) unexpected error: %v", id, err)
		}
		if st != Novice {
			t.Fatalf("expected %q stratum Novice, got %v", id, st)
		}
	}
}

func TestDisciplinesIsValidRejectsEachFieldAboveMax(t *testing.T) {
	all := AllDisciplines()
	for _, id := range all {
		var d Disciplines
		switch id {
		case DisciplineHeavyArms:
			d.HeavyArms = 1000
		case DisciplineBlades:
			d.Blades = 1000
		case DisciplineStealth:
			d.Stealth = 1000
		case DisciplineMarksmanship:
			d.Marksmanship = 1000
		case DisciplineWildcraft:
			d.Wildcraft = 1000
		case DisciplineArtifice:
			d.Artifice = 1000
		case DisciplineArcana:
			d.Arcana = 1000
		case DisciplineRestoration:
			d.Restoration = 1000
		case DisciplineUnarmed:
			d.Unarmed = 1000
		}
		if d.IsValid() {
			t.Fatalf("expected IsValid to reject %q = 1000", id)
		}
	}

	var maxValid Disciplines
	for _, id := range all {
		if err := maxValid.Set(id, MaxProficiency); err != nil {
			t.Fatalf("Set(%q, %d) failed: %v", id, MaxProficiency, err)
		}
	}
	if !maxValid.IsValid() {
		t.Fatal("expected Disciplines with all fields at 999 to be valid")
	}
}

func TestDisciplinesGetSet(t *testing.T) {
	var d Disciplines
	for i, id := range AllDisciplines() {
		want := uint16((i + 1) * 100)
		if err := d.Set(id, want); err != nil {
			t.Fatalf("Set(%q, %d) failed: %v", id, want, err)
		}
		got, err := d.Get(id)
		if err != nil {
			t.Fatalf("Get(%q) failed: %v", id, err)
		}
		if got != want {
			t.Fatalf("Get(%q) = %d, want %d", id, got, want)
		}
	}

	if err := d.Set(DisciplineBlades, 999); err != nil {
		t.Fatalf("expected Set to accept 999, got %v", err)
	}
	if err := d.Set(DisciplineBlades, 1000); !errors.Is(err, ErrInvalidProficiency) {
		t.Fatalf("expected ErrInvalidProficiency for 1000, got %v", err)
	}
	if got, _ := d.Get(DisciplineBlades); got != 999 {
		t.Fatalf("failed Set mutated Blades to %d, want 999", got)
	}

	if _, err := d.Get("defense"); !errors.Is(err, ErrUnknownDiscipline) {
		t.Fatalf("expected removed discipline 'defense' to return ErrUnknownDiscipline, got %v", err)
	}
	if err := d.Set("unknown", 10); !errors.Is(err, ErrUnknownDiscipline) {
		t.Fatalf("expected ErrUnknownDiscipline from Set, got %v", err)
	}
	if _, err := d.Stratum("unknown"); !errors.Is(err, ErrUnknownDiscipline) {
		t.Fatalf("expected ErrUnknownDiscipline from Stratum, got %v", err)
	}
}

func TestDisciplinesAdd(t *testing.T) {
	var d Disciplines

	gained, err := d.Add(DisciplineArcana, 150)
	if err != nil || gained != 150 {
		t.Fatalf("Add(150) = (%d, %v), want (150, nil)", gained, err)
	}

	gained, err = d.Add(DisciplineArcana, 900)
	if err != nil || gained != 849 {
		t.Fatalf("Add(900) from 150 = (%d, %v), want (849, nil)", gained, err)
	}
	if got, _ := d.Get(DisciplineArcana); got != MaxProficiency {
		t.Fatalf("Arcana = %d, want %d", got, MaxProficiency)
	}

	gained, err = d.Add(DisciplineArcana, 50)
	if err != nil || gained != 0 {
		t.Fatalf("Add(50) at max = (%d, %v), want (0, nil)", gained, err)
	}

	gained, err = d.Add(DisciplineUnarmed, math.MaxUint16)
	if err != nil || gained != MaxProficiency {
		t.Fatalf("Add(MaxUint16) from 0 = (%d, %v), want (%d, nil)", gained, err, MaxProficiency)
	}
	if got, _ := d.Get(DisciplineUnarmed); got != MaxProficiency {
		t.Fatalf("Unarmed = %d, want %d", got, MaxProficiency)
	}

	if err := d.Set(DisciplineStealth, 500); err != nil {
		t.Fatalf("Set(Stealth, 500) failed: %v", err)
	}
	gained, err = d.Add(DisciplineStealth, math.MaxUint16)
	if err != nil || gained != 499 {
		t.Fatalf("Add(MaxUint16) from 500 = (%d, %v), want (499, nil)", gained, err)
	}

	if _, err := d.Add("unknown", 10); !errors.Is(err, ErrUnknownDiscipline) {
		t.Fatalf("expected ErrUnknownDiscipline from Add, got %v", err)
	}

	invalid := Disciplines{Blades: 1000}
	if _, err := invalid.Add(DisciplineBlades, 1); !errors.Is(err, ErrInvalidProficiency) {
		t.Fatalf("expected ErrInvalidProficiency from Add on invalid value, got %v", err)
	}
}

func TestStratumAndSpecializationCapacity(t *testing.T) {
	cases := []struct {
		prof     uint16
		stratum  Stratum
		name     string
		capacity uint16
	}{
		{0, Novice, "novice", 30},
		{199, Novice, "novice", 30},
		{200, Apprentice, "apprentice", 55},
		{399, Apprentice, "apprentice", 55},
		{400, Adept, "adept", 75},
		{599, Adept, "adept", 75},
		{600, Veteran, "veteran", 90},
		{799, Veteran, "veteran", 90},
		{800, Elite, "elite", 100},
		{999, Elite, "elite", 100},
	}

	for _, tc := range cases {
		gotStratum, err := StratumFor(tc.prof)
		if err != nil || gotStratum != tc.stratum {
			t.Fatalf("StratumFor(%d) = (%v, %v), want (%v, nil)", tc.prof, gotStratum, err, tc.stratum)
		}
		if gotStratum.String() != tc.name {
			t.Fatalf("Stratum(%v).String() = %q, want %q", gotStratum, gotStratum.String(), tc.name)
		}
		if gotCap := gotStratum.SpecializationCapacity(); gotCap != tc.capacity {
			t.Fatalf("Stratum(%v).SpecializationCapacity() = %d, want %d", gotStratum, gotCap, tc.capacity)
		}

		var d Disciplines
		if err := d.Set(DisciplineWildcraft, tc.prof); err != nil {
			t.Fatalf("Set failed: %v", err)
		}
		if got, err := d.HighestStratum(); err != nil || got != tc.stratum {
			t.Fatalf("HighestStratum(%d) = (%v, %v), want (%v, nil)", tc.prof, got, err, tc.stratum)
		}
		if got, err := d.SpecializationCapacity(); err != nil || got != tc.capacity {
			t.Fatalf("SpecializationCapacity(%d) = (%d, %v), want (%d, nil)", tc.prof, got, err, tc.capacity)
		}
	}

	if _, err := StratumFor(MaxProficiency + 1); !errors.Is(err, ErrInvalidProficiency) {
		t.Fatalf("expected ErrInvalidProficiency from StratumFor(%d), got %v", MaxProficiency+1, err)
	}
	invalid := Disciplines{Arcana: MaxProficiency + 1}
	if _, err := invalid.Stratum(DisciplineArcana); !errors.Is(err, ErrInvalidProficiency) {
		t.Fatalf("expected ErrInvalidProficiency from Stratum, got %v", err)
	}
	if _, err := invalid.HighestStratum(); !errors.Is(err, ErrInvalidProficiency) {
		t.Fatalf("expected ErrInvalidProficiency from HighestStratum, got %v", err)
	}
	if _, err := invalid.SpecializationCapacity(); !errors.Is(err, ErrInvalidProficiency) {
		t.Fatalf("expected ErrInvalidProficiency from SpecializationCapacity, got %v", err)
	}
}

func TestRingAdjacencyAndSeams(t *testing.T) {
	ring := AllDisciplines()
	want := [9]DisciplineID{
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
	if ring != want {
		t.Fatalf("AllDisciplines() = %v, want %v", ring, want)
	}

	for i, id := range ring {
		if !IsValidDiscipline(id) {
			t.Fatalf("expected %q to be valid", id)
		}
		wantLeft := ring[(i+len(ring)-1)%len(ring)]
		wantRight := ring[(i+1)%len(ring)]

		gotLeft, err := Left(id)
		if err != nil || gotLeft != wantLeft {
			t.Fatalf("Left(%q) = (%q, %v), want (%q, nil)", id, gotLeft, err, wantLeft)
		}
		gotRight, err := Right(id)
		if err != nil || gotRight != wantRight {
			t.Fatalf("Right(%q) = (%q, %v), want (%q, nil)", id, gotRight, err, wantRight)
		}

		meta := AllDisciplineMeta()[i]
		if meta.ID != id || meta.LeftID != wantLeft || meta.RightID != wantRight {
			t.Fatalf("AllDisciplineMeta()[%d] mismatch: %+v", i, meta)
		}

		if !AreAdjacent(id, wantLeft) || !AreAdjacent(wantLeft, id) {
			t.Fatalf("expected %q and %q to be symmetrically adjacent", id, wantLeft)
		}
		if !AreAdjacent(id, wantRight) || !AreAdjacent(wantRight, id) {
			t.Fatalf("expected %q and %q to be symmetrically adjacent", id, wantRight)
		}
		if AreAdjacent(id, id) {
			t.Fatalf("expected %q not to be adjacent to itself", id)
		}
		if _, ok := FindSeam(id, wantRight); !ok {
			t.Fatalf("expected seam between %q and %q", id, wantRight)
		}

		for j, other := range ring {
			if other == id || other == wantLeft || other == wantRight {
				continue
			}
			if AreAdjacent(id, other) || AreAdjacent(other, id) {
				t.Fatalf("expected ring[%d]=%q and ring[%d]=%q not to be adjacent", i, id, j, other)
			}
			if _, ok := FindSeam(id, other); ok {
				t.Fatalf("expected no seam between non-adjacent %q and %q", id, other)
			}
		}
	}

	if IsValidDiscipline("defense") {
		t.Fatal("expected removed discipline 'defense' to be invalid")
	}
	if _, err := Left("unknown"); !errors.Is(err, ErrUnknownDiscipline) {
		t.Fatalf("expected ErrUnknownDiscipline from Left, got %v", err)
	}
	if _, err := Right("unknown"); !errors.Is(err, ErrUnknownDiscipline) {
		t.Fatalf("expected ErrUnknownDiscipline from Right, got %v", err)
	}
	if AreAdjacent("unknown", DisciplineBlades) || AreAdjacent(DisciplineBlades, "unknown") {
		t.Fatal("expected AreAdjacent to return false for unknown discipline")
	}
}
