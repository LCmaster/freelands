package progression

// AwardTable configures authored, fixed proficiency awards per qualifying resolved action.
// All fields default to zero because exact progression pacing values are not yet finalized.
type AwardTable struct {
	WeaponHit    uint16
	UnarmedHit   uint16
	HealRestored uint16
}

type AwardResult struct {
	Discipline DisciplineID
	Gained     uint16
	NewValue   uint16
}

// AwardWeaponAttack grants a single fixed award for a resolved attack that dealt damage.
// Failed or zero-damage attacks do not qualify. Awards do not scale with damage dealt.
func AwardWeaponAttack(d *Disciplines, weaponDiscipline DisciplineID, dealtDamage int32, table AwardTable) (AwardResult, error) {
	if d == nil || dealtDamage <= 0 {
		return AwardResult{}, nil
	}
	if !IsValidDiscipline(weaponDiscipline) {
		return AwardResult{}, ErrUnknownDiscipline
	}
	amount := table.WeaponHit
	if weaponDiscipline == DisciplineUnarmed {
		amount = table.UnarmedHit
	}
	if amount == 0 {
		return AwardResult{}, nil
	}
	gained, err := d.Add(weaponDiscipline, amount)
	if err != nil {
		return AwardResult{}, err
	}
	newVal, _ := d.Get(weaponDiscipline)
	return AwardResult{
		Discipline: weaponDiscipline,
		Gained:     gained,
		NewValue:   newVal,
	}, nil
}

// AwardEffectiveHealing grants a single fixed award for a healing action that restored health.
// Healing that restores 0 health does not qualify. Awards do not scale with healing magnitude.
func AwardEffectiveHealing(d *Disciplines, restoredHealth int32, table AwardTable) (AwardResult, error) {
	if d == nil || restoredHealth <= 0 || table.HealRestored == 0 {
		return AwardResult{}, nil
	}
	gained, err := d.Add(DisciplineRestoration, table.HealRestored)
	if err != nil {
		return AwardResult{}, err
	}
	newVal, _ := d.Get(DisciplineRestoration)
	return AwardResult{
		Discipline: DisciplineRestoration,
		Gained:     gained,
		NewValue:   newVal,
	}, nil
}

// AwardCreatureKill grants a fixed proficiency reward for killing a creature using the given discipline.
func AwardCreatureKill(d *Disciplines, discipline DisciplineID, reward uint16) (AwardResult, error) {
	if d == nil || reward == 0 {
		return AwardResult{}, nil
	}
	if !IsValidDiscipline(discipline) {
		return AwardResult{}, ErrUnknownDiscipline
	}
	gained, err := d.Add(discipline, reward)
	if err != nil {
		return AwardResult{}, err
	}
	newVal, _ := d.Get(discipline)
	return AwardResult{
		Discipline: discipline,
		Gained:     gained,
		NewValue:   newVal,
	}, nil
}
