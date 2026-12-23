package progression

import (
	"errors"
	"testing"
)

func TestProficiencyAwards(t *testing.T) {
	var d Disciplines
	zeroTable := AwardTable{}

	// Default zero table awards nothing.
	res, err := AwardWeaponAttack(&d, DisciplineBlades, 12, zeroTable)
	if err != nil || res.Gained != 0 || d.Blades != 0 {
		t.Fatalf("zero table AwardWeaponAttack = (%+v, %v), blades=%d", res, err, d.Blades)
	}

	table := AwardTable{WeaponHit: 5, UnarmedHit: 4, HealRestored: 6}

	// Zero-damage / ineffective attack does not qualify.
	res, err = AwardWeaponAttack(&d, DisciplineBlades, 0, table)
	if err != nil || res.Gained != 0 || d.Blades != 0 {
		t.Fatalf("zero-damage AwardWeaponAttack = (%+v, %v), blades=%d", res, err, d.Blades)
	}

	// Damage magnitude does not scale award; fixed per resolved action.
	resSmall, err := AwardWeaponAttack(&d, DisciplineBlades, 1, table)
	if err != nil || resSmall.Gained != 5 || resSmall.NewValue != 5 {
		t.Fatalf("small hit AwardWeaponAttack = (%+v, %v)", resSmall, err)
	}
	resLarge, err := AwardWeaponAttack(&d, DisciplineBlades, 500, table)
	if err != nil || resLarge.Gained != 5 || resLarge.NewValue != 10 {
		t.Fatalf("large hit AwardWeaponAttack = (%+v, %v)", resLarge, err)
	}

	// Unarmed uses its own configured award.
	resUnarmed, err := AwardWeaponAttack(&d, DisciplineUnarmed, 8, table)
	if err != nil || resUnarmed.Gained != 4 || d.Unarmed != 4 {
		t.Fatalf("unarmed AwardWeaponAttack = (%+v, %v)", resUnarmed, err)
	}

	// Removed discipline rejected.
	if _, err := AwardWeaponAttack(&d, "defense", 5, table); !errors.Is(err, ErrUnknownDiscipline) {
		t.Fatalf("expected ErrUnknownDiscipline, got %v", err)
	}

	// Healing awards only when health is actually restored.
	resHeal0, err := AwardEffectiveHealing(&d, 0, table)
	if err != nil || resHeal0.Gained != 0 || d.Restoration != 0 {
		t.Fatalf("zero heal AwardEffectiveHealing = (%+v, %v)", resHeal0, err)
	}
	resHeal, err := AwardEffectiveHealing(&d, 40, table)
	if err != nil || resHeal.Gained != 6 || d.Restoration != 6 {
		t.Fatalf("effective heal AwardEffectiveHealing = (%+v, %v)", resHeal, err)
	}
}

func TestAwardCreatureKill(t *testing.T) {
	var d Disciplines

	// Zero reward awards nothing.
	res, err := AwardCreatureKill(&d, DisciplineBlades, 0)
	if err != nil || res.Gained != 0 || d.Blades != 0 {
		t.Fatalf("zero reward AwardCreatureKill = (%+v, %v), blades=%d", res, err, d.Blades)
	}

	// Rabbit (1), rat (2), wolf (3).
	for _, tc := range []struct {
		reward uint16
		want   uint16
	}{
		{reward: 1, want: 1},
		{reward: 2, want: 3},
		{reward: 3, want: 6},
	} {
		res, err := AwardCreatureKill(&d, DisciplineBlades, tc.reward)
		if err != nil || res.Gained != tc.reward || res.NewValue != tc.want || d.Blades != tc.want {
			t.Fatalf("AwardCreatureKill(%d) = (%+v, %v), blades=%d, want %d", tc.reward, res, err, d.Blades, tc.want)
		}
	}

	// Caps cleanly at MaxProficiency.
	d.Unarmed = MaxProficiency - 1
	res, err = AwardCreatureKill(&d, DisciplineUnarmed, 3)
	if err != nil || res.Gained != 1 || res.NewValue != MaxProficiency || d.Unarmed != MaxProficiency {
		t.Fatalf("capped AwardCreatureKill = (%+v, %v), unarmed=%d", res, err, d.Unarmed)
	}

	// Removed/unknown discipline rejected.
	if _, err := AwardCreatureKill(&d, "defense", 2); !errors.Is(err, ErrUnknownDiscipline) {
		t.Fatalf("expected ErrUnknownDiscipline, got %v", err)
	}
}
