package progression

import (
	"errors"
	"fmt"
)

var ErrInvalidUnarmedEndpoints = errors.New("progression: invalid unarmed base damage endpoints")

const (
	MaxHeavyArmsDamageBonus     = 0.40
	MaxHeavyArmsArmorPen        = 0.25
	MaxBladesDamageBonus        = 0.30
	MaxBladesStaminaReduction   = 0.25
	MaxUnarmedStaminaReduction  = 0.25
	MaxStealthAmbushDamageBonus = 0.35
	MaxMarksmanshipDamageBonus  = 0.30
	MaxWildcraftTechBonus       = 0.30
	MaxArtificePotencyBonus     = 0.35
	MaxArcanaPotencyBonus       = 0.35
	MaxArcanaFocusReduction     = 0.25
	MaxRestorationHealingBonus  = 0.35
	MaxRestorationFocusRed      = 0.25
)

// MasteryRatio returns the linear mastery scaling ratio proficiency / 999.
func MasteryRatio(proficiency uint16) (float64, error) {
	if proficiency > MaxProficiency {
		return 0, ErrInvalidProficiency
	}
	return float64(proficiency) / float64(MaxProficiency), nil
}

func scaledBonus(proficiency uint16, maxBonus float64) (float64, error) {
	r, err := MasteryRatio(proficiency)
	if err != nil {
		return 0, err
	}
	return maxBonus * r, nil
}

func costMultiplier(proficiency uint16, maxReduction float64) (float64, error) {
	r, err := MasteryRatio(proficiency)
	if err != nil {
		return 0, err
	}
	return 1.0 - maxReduction*r, nil
}

func HeavyArmsDamageBonus(proficiency uint16) (float64, error) {
	return scaledBonus(proficiency, MaxHeavyArmsDamageBonus)
}

func HeavyArmsArmorPenetration(proficiency uint16) (float64, error) {
	return scaledBonus(proficiency, MaxHeavyArmsArmorPen)
}

func BladesDamageBonus(proficiency uint16) (float64, error) {
	return scaledBonus(proficiency, MaxBladesDamageBonus)
}

func BladesStaminaCostMultiplier(proficiency uint16) (float64, error) {
	return costMultiplier(proficiency, MaxBladesStaminaReduction)
}

// UnarmedBaseDamage linearly interpolates between finalized Novice and Elite endpoints.
// Callers must pass positive finalized endpoints; this package intentionally defines none.
func UnarmedBaseDamage(proficiency uint16, noviceBase, eliteBase float64) (float64, error) {
	r, err := MasteryRatio(proficiency)
	if err != nil {
		return 0, err
	}
	if noviceBase <= 0 || eliteBase < noviceBase {
		return 0, ErrInvalidUnarmedEndpoints
	}
	return noviceBase + (eliteBase-noviceBase)*r, nil
}

func UnarmedStaminaCostMultiplier(proficiency uint16) (float64, error) {
	return costMultiplier(proficiency, MaxUnarmedStaminaReduction)
}

func StealthAmbushDamageBonus(proficiency uint16) (float64, error) {
	return scaledBonus(proficiency, MaxStealthAmbushDamageBonus)
}

func MarksmanshipDamageBonus(proficiency uint16) (float64, error) {
	return scaledBonus(proficiency, MaxMarksmanshipDamageBonus)
}

func WildcraftTechniqueEffectivenessBonus(proficiency uint16) (float64, error) {
	return scaledBonus(proficiency, MaxWildcraftTechBonus)
}

func ArtificePotencyBonus(proficiency uint16) (float64, error) {
	return scaledBonus(proficiency, MaxArtificePotencyBonus)
}

func ArcanaPotencyBonus(proficiency uint16) (float64, error) {
	return scaledBonus(proficiency, MaxArcanaPotencyBonus)
}

func ArcanaFocusCostMultiplier(proficiency uint16) (float64, error) {
	return costMultiplier(proficiency, MaxArcanaFocusReduction)
}

func RestorationHealingPotencyBonus(proficiency uint16) (float64, error) {
	return scaledBonus(proficiency, MaxRestorationHealingBonus)
}

func RestorationFocusCostMultiplier(proficiency uint16) (float64, error) {
	return costMultiplier(proficiency, MaxRestorationFocusRed)
}

// PhysicalWeaponDamageMultiplier stacks Heavy Arms / Blades / Marksmanship damage mastery
// additively with Might scaling: 1 + W*0.02*(Might-10) + masteryBonus.
func PhysicalWeaponDamageMultiplier(might int32, mightScaling, masteryBonus float64) float64 {
	return 1.0 + mightScaling*0.02*float64(might-10) + masteryBonus
}

// AcuityPotencyMultiplier stacks Artifice, Arcana, or Restoration potency mastery
// additively with Acuity potency scaling: 1 + 0.02*(Acuity-10) + masteryBonus.
func AcuityPotencyMultiplier(acuity int32, masteryBonus float64) float64 {
	return 1.0 + 0.02*float64(acuity-10) + masteryBonus
}

// ApplyArmorPenetration reduces effective armor mitigation by penetration (clamped to [0, 1]).
// Armor penetration affects armor effectiveness, never hit accuracy.
func ApplyArmorPenetration(mitigation int32, penetration float64) float64 {
	if mitigation <= 0 {
		return 0
	}
	if penetration < 0 {
		penetration = 0
	} else if penetration > 1 {
		penetration = 1
	}
	return float64(mitigation) * (1.0 - penetration)
}

type MasteryEffectView struct {
	Label            string   `json:"label"`
	Qualitative      bool     `json:"qualitative,omitempty"`
	EndpointsPending bool     `json:"endpoints_pending,omitempty"`
	CurrentPercent   *float64 `json:"current_percent,omitempty"`
	MaxPercent       *float64 `json:"max_percent,omitempty"`
}

type DisciplineMasteryView struct {
	DisciplineID DisciplineID      `json:"discipline_id"`
	Primary      MasteryEffectView `json:"primary"`
	Secondary    MasteryEffectView `json:"secondary"`
}

func pct(value float64) *float64 {
	v := value * 100.0
	return &v
}

func DisciplineMasterySummary(id DisciplineID, proficiency uint16) (DisciplineMasteryView, error) {
	return DisciplineMasterySummaryWithUnarmed(id, proficiency, 0, 0)
}

func DisciplineMasterySummaryWithUnarmed(id DisciplineID, proficiency uint16, unarmedNoviceBase, unarmedEliteBase float64) (DisciplineMasteryView, error) {
	r, err := MasteryRatio(proficiency)
	if err != nil {
		return DisciplineMasteryView{}, err
	}
	switch id {
	case DisciplineHeavyArms:
		return DisciplineMasteryView{
			DisciplineID: id,
			Primary: MasteryEffectView{
				Label:          "Heavy weapon damage",
				CurrentPercent: pct(MaxHeavyArmsDamageBonus * r),
				MaxPercent:     pct(MaxHeavyArmsDamageBonus),
			},
			Secondary: MasteryEffectView{
				Label:          "Armor penetration",
				CurrentPercent: pct(MaxHeavyArmsArmorPen * r),
				MaxPercent:     pct(MaxHeavyArmsArmorPen),
			},
		}, nil
	case DisciplineBlades:
		return DisciplineMasteryView{
			DisciplineID: id,
			Primary: MasteryEffectView{
				Label:          "Blade damage",
				CurrentPercent: pct(MaxBladesDamageBonus * r),
				MaxPercent:     pct(MaxBladesDamageBonus),
			},
			Secondary: MasteryEffectView{
				Label:          "Blade technique stamina cost",
				CurrentPercent: pct(-MaxBladesStaminaReduction * r),
				MaxPercent:     pct(-MaxBladesStaminaReduction),
			},
		}, nil
	case DisciplineUnarmed:
		primary := MasteryEffectView{
			Label:            "Proficiency-scaled unarmed base damage",
			EndpointsPending: true,
		}
		if unarmedNoviceBase > 0 && unarmedEliteBase >= unarmedNoviceBase {
			if cur, err := UnarmedBaseDamage(proficiency, unarmedNoviceBase, unarmedEliteBase); err == nil {
				primary = MasteryEffectView{
					Label:            fmt.Sprintf("Unarmed base damage (%.1f / %.1f)", cur, unarmedEliteBase),
					EndpointsPending: false,
				}
			}
		}
		return DisciplineMasteryView{
			DisciplineID: id,
			Primary:      primary,
			Secondary: MasteryEffectView{
				Label:          "Unarmed technique stamina cost",
				CurrentPercent: pct(-MaxUnarmedStaminaReduction * r),
				MaxPercent:     pct(-MaxUnarmedStaminaReduction),
			},
		}, nil
	case DisciplineStealth:
		return DisciplineMasteryView{
			DisciplineID: id,
			Primary: MasteryEffectView{
				Label:       "Reduced detection likelihood",
				Qualitative: true,
			},
			Secondary: MasteryEffectView{
				Label:          "Ambush damage from concealment",
				CurrentPercent: pct(MaxStealthAmbushDamageBonus * r),
				MaxPercent:     pct(MaxStealthAmbushDamageBonus),
			},
		}, nil
	case DisciplineMarksmanship:
		return DisciplineMasteryView{
			DisciplineID: id,
			Primary: MasteryEffectView{
				Label:          "Ranged weapon damage",
				CurrentPercent: pct(MaxMarksmanshipDamageBonus * r),
				MaxPercent:     pct(MaxMarksmanshipDamageBonus),
			},
			Secondary: MasteryEffectView{
				Label:       "Improved ranged attack accuracy",
				Qualitative: true,
			},
		}, nil
	case DisciplineWildcraft:
		return DisciplineMasteryView{
			DisciplineID: id,
			Primary: MasteryEffectView{
				Label:       "Improved gathering and foraging outcomes",
				Qualitative: true,
			},
			Secondary: MasteryEffectView{
				Label:          "Wilderness technique effectiveness",
				CurrentPercent: pct(MaxWildcraftTechBonus * r),
				MaxPercent:     pct(MaxWildcraftTechBonus),
			},
		}, nil
	case DisciplineArtifice:
		return DisciplineMasteryView{
			DisciplineID: id,
			Primary: MasteryEffectView{
				Label:          "Trap and alchemical item potency",
				CurrentPercent: pct(MaxArtificePotencyBonus * r),
				MaxPercent:     pct(MaxArtificePotencyBonus),
			},
			Secondary: MasteryEffectView{
				Label:       "Improved repair and coating efficiency",
				Qualitative: true,
			},
		}, nil
	case DisciplineArcana:
		return DisciplineMasteryView{
			DisciplineID: id,
			Primary: MasteryEffectView{
				Label:          "Spell potency",
				CurrentPercent: pct(MaxArcanaPotencyBonus * r),
				MaxPercent:     pct(MaxArcanaPotencyBonus),
			},
			Secondary: MasteryEffectView{
				Label:          "Arcane spell Focus cost",
				CurrentPercent: pct(-MaxArcanaFocusReduction * r),
				MaxPercent:     pct(-MaxArcanaFocusReduction),
			},
		}, nil
	case DisciplineRestoration:
		return DisciplineMasteryView{
			DisciplineID: id,
			Primary: MasteryEffectView{
				Label:          "Healing potency",
				CurrentPercent: pct(MaxRestorationHealingBonus * r),
				MaxPercent:     pct(MaxRestorationHealingBonus),
			},
			Secondary: MasteryEffectView{
				Label:          "Restoration technique Focus cost",
				CurrentPercent: pct(-MaxRestorationFocusRed * r),
				MaxPercent:     pct(-MaxRestorationFocusRed),
			},
		}, nil
	default:
		return DisciplineMasteryView{}, ErrUnknownDiscipline
	}
}
