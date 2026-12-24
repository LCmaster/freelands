package progression

import (
	"errors"
	"math"
	"testing"
)

func almostEq(t *testing.T, label string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-6 {
		t.Fatalf("%s = %.8f, want %.8f", label, got, want)
	}
}

func TestMasteryScalingMinMidMax(t *testing.T) {
	ha0, err := HeavyArmsDamageBonus(0)
	if err != nil {
		t.Fatal(err)
	}
	almostEq(t, "HeavyArms dmg 0", ha0, 0)

	haMid, _ := HeavyArmsDamageBonus(500)
	almostEq(t, "HeavyArms dmg 500", haMid, 0.40*(500.0/999.0))

	haMax, _ := HeavyArmsDamageBonus(999)
	almostEq(t, "HeavyArms dmg 999", haMax, 0.40)

	penMax, _ := HeavyArmsArmorPenetration(999)
	almostEq(t, "HeavyArms pen 999", penMax, 0.25)

	blMax, _ := BladesDamageBonus(999)
	almostEq(t, "Blades dmg 999", blMax, 0.30)

	blStamMax, _ := BladesStaminaCostMultiplier(999)
	almostEq(t, "Blades stamina 999", blStamMax, 0.75)

	unStamMax, _ := UnarmedStaminaCostMultiplier(999)
	almostEq(t, "Unarmed stamina 999", unStamMax, 0.75)

	stAmbush, _ := StealthAmbushDamageBonus(999)
	almostEq(t, "Stealth ambush 999", stAmbush, 0.35)

	mkDmg, _ := MarksmanshipDamageBonus(999)
	almostEq(t, "Marksmanship dmg 999", mkDmg, 0.30)

	wcTech, _ := WildcraftTechniqueEffectivenessBonus(999)
	almostEq(t, "Wildcraft tech 999", wcTech, 0.30)

	artPot, _ := ArtificePotencyBonus(999)
	almostEq(t, "Artifice potency 999", artPot, 0.35)

	arcPot, _ := ArcanaPotencyBonus(999)
	almostEq(t, "Arcana potency 999", arcPot, 0.35)

	arcCost, _ := ArcanaFocusCostMultiplier(999)
	almostEq(t, "Arcana focus 999", arcCost, 0.75)

	resPot, _ := RestorationHealingPotencyBonus(999)
	almostEq(t, "Restoration healing 999", resPot, 0.35)

	resCost, _ := RestorationFocusCostMultiplier(999)
	almostEq(t, "Restoration focus 999", resCost, 0.75)

	if _, err := MasteryRatio(1000); !errors.Is(err, ErrInvalidProficiency) {
		t.Fatalf("expected ErrInvalidProficiency for 1000, got %v", err)
	}
}

func TestAdditiveStackingAndArmorPenetration(t *testing.T) {
	// Might 20 (W=1.5) => +0.30; Heavy Arms 999 => +0.40; additive => 1.70 (not 1.30*1.40=1.82)
	mult := PhysicalWeaponDamageMultiplier(20, 1.5, 0.40)
	almostEq(t, "additive Might+HeavyArms", mult, 1.70)

	// Acuity 20 => +0.20; Arcana 999 => +0.35; additive => 1.55 (not 1.20*1.35=1.62)
	pot := AcuityPotencyMultiplier(20, 0.35)
	almostEq(t, "additive Acuity+Arcana", pot, 1.55)

	// Armor mitigation 40 with 25% penetration => 30 effective mitigation.
	eff := ApplyArmorPenetration(40, 0.25)
	almostEq(t, "armor penetration 25%", eff, 30.0)
	almostEq(t, "armor penetration clamped >1", ApplyArmorPenetration(40, 2.0), 0.0)
	almostEq(t, "armor penetration zero mit", ApplyArmorPenetration(0, 0.25), 0.0)
}

func TestUnarmedBaseDamageEndpoints(t *testing.T) {
	dmg0, err := UnarmedBaseDamage(0, 5, 25)
	if err != nil {
		t.Fatal(err)
	}
	almostEq(t, "unarmed base 0", dmg0, 5)

	dmgMax, err := UnarmedBaseDamage(999, 5, 25)
	if err != nil {
		t.Fatal(err)
	}
	almostEq(t, "unarmed base 999", dmgMax, 25)

	if _, err := UnarmedBaseDamage(0, 0, 25); !errors.Is(err, ErrInvalidUnarmedEndpoints) {
		t.Fatalf("expected ErrInvalidUnarmedEndpoints for zero novice endpoint, got %v", err)
	}
	if _, err := UnarmedBaseDamage(0, 20, 10); !errors.Is(err, ErrInvalidUnarmedEndpoints) {
		t.Fatalf("expected ErrInvalidUnarmedEndpoints for elite < novice, got %v", err)
	}
}

func TestDisciplineMasterySummaryFlags(t *testing.T) {
	for _, id := range AllDisciplines() {
		view, err := DisciplineMasterySummary(id, 500)
		if err != nil {
			t.Fatalf("DisciplineMasterySummary(%q) failed: %v", id, err)
		}
		if view.DisciplineID != id {
			t.Fatalf("got discipline id %q, want %q", view.DisciplineID, id)
		}
	}

	unarmed, _ := DisciplineMasterySummary(DisciplineUnarmed, 500)
	if !unarmed.Primary.EndpointsPending || unarmed.Primary.CurrentPercent != nil {
		t.Fatalf("expected Unarmed primary mastery to mark EndpointsPending without invented numbers: %+v", unarmed.Primary)
	}
	unarmedCfg0, err := DisciplineMasterySummaryWithUnarmed(DisciplineUnarmed, 0, 8, 20)
	if err != nil {
		t.Fatalf("DisciplineMasterySummaryWithUnarmed(0) failed: %v", err)
	}
	if unarmedCfg0.Primary.EndpointsPending || unarmedCfg0.Primary.Label != "Unarmed base damage (8.0 / 20.0)" {
		t.Fatalf("unexpected Unarmed configured view at 0: %+v", unarmedCfg0.Primary)
	}
	unarmedCfgMid, _ := DisciplineMasterySummaryWithUnarmed(DisciplineUnarmed, 500, 8, 20)
	wantMid := 8.0 + 12.0*(500.0/999.0)
	if unarmedCfgMid.Primary.EndpointsPending || unarmedCfgMid.Primary.Label != "Unarmed base damage (14.0 / 20.0)" {
		t.Fatalf("unexpected Unarmed configured view at 500 (expected %.1f): %+v", wantMid, unarmedCfgMid.Primary)
	}
	unarmedCfgMax, _ := DisciplineMasterySummaryWithUnarmed(DisciplineUnarmed, 999, 8, 20)
	if unarmedCfgMax.Primary.EndpointsPending || unarmedCfgMax.Primary.Label != "Unarmed base damage (20.0 / 20.0)" {
		t.Fatalf("unexpected Unarmed configured view at 999: %+v", unarmedCfgMax.Primary)
	}
	stealth, _ := DisciplineMasterySummary(DisciplineStealth, 500)
	if !stealth.Primary.Qualitative || stealth.Primary.CurrentPercent != nil {
		t.Fatalf("expected Stealth primary mastery to be qualitative: %+v", stealth.Primary)
	}
	marks, _ := DisciplineMasterySummary(DisciplineMarksmanship, 500)
	if !marks.Secondary.Qualitative {
		t.Fatalf("expected Marksmanship secondary mastery to be qualitative: %+v", marks.Secondary)
	}
	wild, _ := DisciplineMasterySummary(DisciplineWildcraft, 500)
	if !wild.Primary.Qualitative {
		t.Fatalf("expected Wildcraft primary mastery to be qualitative: %+v", wild.Primary)
	}
	art, _ := DisciplineMasterySummary(DisciplineArtifice, 500)
	if !art.Secondary.Qualitative {
		t.Fatalf("expected Artifice secondary mastery to be qualitative: %+v", art.Secondary)
	}
}
