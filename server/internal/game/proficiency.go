package game

import (
	"context"

	"github.com/LCmaster/freelands/server/internal/game/ecs"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/logger"
	"github.com/LCmaster/freelands/server/internal/progression"
	"github.com/google/uuid"
)

func (g *Game) awardPlayerHealProficiency(s *stage.Stage, player *stage.Player, restoredHealth int32) {
	if g.catalogs.awardTable.HealRestored == 0 || restoredHealth <= 0 || player == nil {
		return
	}
	discCmp, ok := ecs.Get[stage.DisciplinesComponent](s.ECS, player.EntityID)
	if !ok {
		return
	}
	res, err := progression.AwardEffectiveHealing(&discCmp.Disciplines, restoredHealth, g.catalogs.awardTable)
	if err != nil || res.Gained == 0 {
		return
	}
	g.applyPlayerDisciplineAward(s, player, discCmp)
}

func (g *Game) markActionAwarded(actorID ecs.EntityID, disc progression.DisciplineID, actionID uuid.UUID) bool {
	if actionID == uuid.Nil {
		return true
	}
	if g.awardedActions == nil {
		g.awardedActions = make(map[proficiencyAwardKey]struct{})
	}
	key := proficiencyAwardKey{actorID: actorID, discipline: disc, actionID: actionID}
	if _, exists := g.awardedActions[key]; exists {
		return false
	}
	if len(g.awardedActions) >= maxTrackedAwardActions {
		clear(g.awardedActions)
	}
	g.awardedActions[key] = struct{}{}
	return true
}

func (g *Game) hasCreatureKillReward(s *stage.Stage, entityID ecs.EntityID) bool {
	if s == nil || s.ECS == nil || entityID == uuid.Nil {
		return false
	}
	ident, ok := ecs.Get[stage.IdentityComponent](s.ECS, entityID)
	if !ok || ident.Kind != stage.EntityCreature || ident.ArchetypeID == "" {
		return false
	}
	arch, ok := s.Archetypes[ident.ArchetypeID]
	return ok && arch.ProficiencyReward > 0
}

func (g *Game) applyPlayerDisciplineAward(s *stage.Stage, player *stage.Player, discCmp *stage.DisciplinesComponent) {
	player.Character.Disciplines = discCmp.Disciplines
	if g.sys.attack != nil {
		g.sys.attack.RefreshActiveAttackStats(s, player.EntityID)
	}
	if g.stores.characters != nil {
		if err := g.stores.characters.UpdateDisciplines(context.Background(), player.ID, discCmp.Disciplines); err != nil {
			g.logger.Error("Failed to persist awarded discipline proficiency",
				logger.String("character_id", player.ID.String()),
				logger.Err(err),
			)
		}
	}
	if sess, ok := g.sessions.getByPlayer(player.ID); ok {
		publishPlayerProgression(g.bus, s, sess, g.catalogs.progression, false, g.catalogs.unarmedNoviceBase, g.catalogs.unarmedEliteBase)
	}
}

func (g *Game) awardPlayerAttackProficiency(s *stage.Stage, attackerID ecs.EntityID, weaponDisc progression.DisciplineID, dealtDamage int32, actionID uuid.UUID) {
	if g.catalogs.awardTable.WeaponHit == 0 && g.catalogs.awardTable.UnarmedHit == 0 {
		return
	}
	var player *stage.Player
	for _, p := range s.Players {
		if p != nil && p.EntityID == attackerID {
			player = p
			break
		}
	}
	if player == nil {
		return
	}
	discCmp, ok := ecs.Get[stage.DisciplinesComponent](s.ECS, attackerID)
	if !ok {
		return
	}
	if !g.markActionAwarded(attackerID, weaponDisc, actionID) {
		return
	}
	res, err := progression.AwardWeaponAttack(&discCmp.Disciplines, weaponDisc, dealtDamage, g.catalogs.awardTable)
	if err != nil || res.Gained == 0 {
		return
	}
	g.applyPlayerDisciplineAward(s, player, discCmp)
}

func (g *Game) awardPlayerKillProficiency(s *stage.Stage, killerID, victimID ecs.EntityID, weaponDisc progression.DisciplineID, actionID uuid.UUID) {
	if s == nil || s.ECS == nil || killerID == uuid.Nil || victimID == uuid.Nil {
		return
	}
	ident, ok := ecs.Get[stage.IdentityComponent](s.ECS, victimID)
	if !ok || ident.Kind != stage.EntityCreature || ident.ArchetypeID == "" {
		return
	}
	arch, ok := s.Archetypes[ident.ArchetypeID]
	if !ok || arch.ProficiencyReward == 0 {
		return
	}
	var player *stage.Player
	for _, p := range s.Players {
		if p != nil && p.EntityID == killerID {
			player = p
			break
		}
	}
	if player == nil {
		return
	}
	discCmp, ok := ecs.Get[stage.DisciplinesComponent](s.ECS, killerID)
	if !ok {
		return
	}
	if weaponDisc == "" {
		weaponDisc = resolveEquippedWeaponDiscipline(s, killerID)
	}
	if !g.markActionAwarded(killerID, weaponDisc, actionID) {
		return
	}
	res, err := progression.AwardCreatureKill(&discCmp.Disciplines, weaponDisc, arch.ProficiencyReward)
	if err != nil || res.Gained == 0 {
		return
	}
	g.applyPlayerDisciplineAward(s, player, discCmp)
}
