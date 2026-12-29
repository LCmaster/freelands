package game

import (
	"time"

	"github.com/LCmaster/freelands/server/internal/game/ecs"
	gameevents "github.com/LCmaster/freelands/server/internal/game/events"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/logger"
	netevents "github.com/LCmaster/freelands/server/internal/network/events"
	"github.com/LCmaster/freelands/server/internal/progression"
	"github.com/LCmaster/freelands/server/internal/quest"
	"github.com/google/uuid"
)

func (g *Game) expireDisconnected(now time.Time) {
	for _, expired := range g.sessions.expired(now, defaultGracePeriod) {
		sess := g.sessions.removeBySession(expired.sessionID)
		if sess == nil {
			continue
		}

		g.removePlayerFromStage(sess)

		if sess.player != nil {
			g.logger.Info(
				"Disconnected player session expired",
				logger.String("character_id", sess.player.ID.String()),
			)
		}
	}
}

func (g *Game) findStageBySlug(slug string) *stage.Stage {
	for _, s := range g.stages {
		if s != nil && s.Slug == slug {
			return s
		}
	}
	return nil
}

func (g *Game) handleConnect(evt netevents.SessionConnected) {
	defStage, ok := g.stages[g.defaultStageID]
	if !ok {
		g.logger.Error("Default stage not found on session connect",
			logger.String("session_id", evt.SessionID.String()),
			logger.String("default_stage_id", g.defaultStageID.String()),
		)
		g.bus.Publish(gameevents.SessionRejected{
			SessionID: evt.SessionID,
			Code:      gameevents.RejectionStageNotFound,
			Message:   "Default stage is unavailable.",
		})
		return
	}

	targetStage := defStage
	targetSpawn := stage.DefaultSpawnPoint
	var carriedHealth stage.HealthComponent
	var carriedInv stage.InventoryComponent
	var carriedEq stage.EquipmentComponent
	var carriedProg progression.CharacterState
	var carriedQuests quest.CharacterState
	carriedDisc := evt.Character.Disciplines
	var carriedConsumableReadyAt time.Time
	hasCarriedItems := false
	hasCarriedProg := false
	hasCarriedQuests := false

	prev, hasPrev := g.sessions.getByPlayer(evt.Character.ID)
	canCarry := hasPrev && !prev.disconnectedAt.IsZero() && prev.player != nil &&
		(prev.state == sessionStateStageLoaded || prev.state == sessionStateStageLoading)

	if !canCarry {
		loadedInv, loadedEq, err := loadPlayerItemState(g.stores.items, g.catalogs.items, evt.Character)
		if err != nil {
			g.logger.Error("Failed to load character items on session connect",
				logger.String("session_id", evt.SessionID.String()),
				logger.String("character_id", evt.Character.ID.String()),
				logger.Err(err),
			)
			g.bus.Publish(gameevents.SessionRejected{
				SessionID: evt.SessionID,
				Code:      gameevents.RejectionInternal,
				Message:   "Failed to load character inventory.",
			})
			return
		}
		loadedProg, err := loadPlayerProgressionState(g.stores.progression, g.catalogs.progression, g.logger, evt.Character)
		if err != nil {
			g.logger.Error("Failed to load character progression on session connect",
				logger.String("session_id", evt.SessionID.String()),
				logger.String("character_id", evt.Character.ID.String()),
				logger.Err(err),
			)
			g.bus.Publish(gameevents.SessionRejected{
				SessionID: evt.SessionID,
				Code:      gameevents.RejectionInternal,
				Message:   "Failed to load character progression.",
			})
			return
		}
		loadedQuests, err := loadPlayerQuestState(g.stores.quests, g.catalogs.quests, g.logger, evt.Character)
		if err != nil {
			g.logger.Error("Failed to load character quests on session connect",
				logger.String("session_id", evt.SessionID.String()),
				logger.String("character_id", evt.Character.ID.String()),
				logger.Err(err),
			)
			g.bus.Publish(gameevents.SessionRejected{
				SessionID: evt.SessionID,
				Code:      gameevents.RejectionInternal,
				Message:   "Failed to load character quests.",
			})
			return
		}
		carriedInv = loadedInv
		carriedEq = loadedEq
		carriedProg = loadedProg
		carriedQuests = loadedQuests
		hasCarriedItems = true
		hasCarriedProg = true
		hasCarriedQuests = true
	}

	if hasPrev {
		if !prev.disconnectedAt.IsZero() {
			switch prev.state {
			case sessionStateStageLoaded:
				prevStageID := prev.stageID
				wasDead := false
				if prevStage, exists := g.stages[prevStageID]; exists && prev.player != nil {
					wasDead = ecs.Has[stage.DeathComponent](prevStage.ECS, prev.player.EntityID)
				}
				g.removePlayerFromStage(prev)
				if prev.player != nil {
					carriedInv = prev.player.Inventory.Clone()
					carriedEq = prev.player.Equipment.Clone()
					carriedProg = prev.player.Progression.Clone()
					carriedQuests = prev.player.Quests.Clone()
					carriedDisc = prev.player.Character.Disciplines
					carriedConsumableReadyAt = prev.player.ConsumableReadyAt
					hasCarriedItems = true
					hasCarriedProg = true
					hasCarriedQuests = true
				}
				if !wasDead && prev.player != nil && !prev.player.Health.IsDead() {
					if s, exists := g.stages[prevStageID]; exists {
						targetStage = s
						carriedHealth = prev.player.Health
					}
				} else if !g.respawnStageID.IsNil() {
					if rs, exists := g.stages[g.respawnStageID]; exists {
						targetStage = rs
					}
				}

			case sessionStateStageLoading:
				if s, exists := g.stages[prev.pendingStageID]; exists {
					targetStage = s
					if prev.pendingSpawn != "" {
						if _, validSpawn := s.SpawnPoints[prev.pendingSpawn]; validSpawn {
							targetSpawn = prev.pendingSpawn
						}
					}
					if prev.player != nil && !prev.player.Health.IsDead() {
						carriedHealth = prev.player.Health
					}
				}
				if prev.player != nil {
					carriedInv = prev.player.Inventory.Clone()
					carriedEq = prev.player.Equipment.Clone()
					carriedProg = prev.player.Progression.Clone()
					carriedQuests = prev.player.Quests.Clone()
					carriedDisc = prev.player.Character.Disciplines
					carriedConsumableReadyAt = prev.player.ConsumableReadyAt
					hasCarriedItems = true
					hasCarriedProg = true
					hasCarriedQuests = true
				}
			}
		} else {
			g.removePlayerFromStage(prev)
		}
	}

	if !hasCarriedItems {
		carriedInv = stage.NewInventory(stage.DefaultInventoryCapacity)
		carriedEq = stage.NewEquipment()
	}
	if !hasCarriedProg {
		carriedProg = progression.NewCharacterState()
	}
	if !hasCarriedQuests {
		carriedQuests = quest.NewCharacterState()
	}

	ch := evt.Character
	ch.Disciplines = carriedDisc

	sess := &playerSession{
		sessionID: evt.SessionID,
		player: &stage.Player{
			Character:         ch,
			Health:            carriedHealth,
			Inventory:         carriedInv,
			Equipment:         carriedEq,
			Progression:       carriedProg,
			Quests:            carriedQuests,
			ConsumableReadyAt: carriedConsumableReadyAt,
		},
		pendingStageID: targetStage.ID,
		pendingSpawn:   targetSpawn,
		state:          sessionStateStageLoading,
	}
	g.sessions.add(sess)

	g.bus.Publish(buildStageLoadAssigned(evt.SessionID, targetStage))

	g.logger.Info("Player connected to game",
		logger.String("character_id", sess.player.ID.String()),
		logger.String("player_name", sess.player.Name),
		logger.String("pending_stage", targetStage.Name),
	)
}

func (g *Game) handleDisconnect(sessionID netevents.SessionID) {
	if g.isStopRequested() || g.rt.faulted.Load() {
		sess := g.sessions.removeBySession(sessionID)
		if sess != nil {
			sess.activeDialogue = nil
		}
		g.removePlayerFromStage(sess)
		return
	}

	sess := g.sessions.markDisconnected(sessionID, time.Now())
	if sess == nil {
		return
	}
	// Clear ephemeral dialogue immediately on disconnect; never rely on grace-period entity removal.
	sess.activeDialogue = nil
	if sess.player != nil {
		g.bestEffortSavePlayer(g.stages[sess.stageID], sess.player)
	}
	g.logger.Info(
		"Player session disconnected",
		logger.String("character_id", sess.player.ID.String()),
	)
}

func (g *Game) removePlayerFromStage(sess *playerSession) {
	if sess == nil || sess.player == nil || sess.state != sessionStateStageLoaded {
		return
	}
	sess.activeDialogue = nil

	s, ok := g.stages[sess.stageID]
	if !ok {
		sess.stageID = stage.StageID{}
		return
	}

	player, exists := s.Players[sess.player.ID]
	if !exists {
		sess.stageID = stage.StageID{}
		return
	}

	entityID := player.EntityID
	recipients := g.router.stageRecipients(s, sess.player.ID)

	s.RemovePlayer(sess.player.ID)
	g.bestEffortSavePlayer(nil, sess.player)
	g.cleanupCombatForDepartedPlayer(s, entityID, recipients)
	sess.stageID = stage.StageID{}

	if len(recipients) > 0 {
		g.bus.Publish(gameevents.PlayerLeftStage{
			Recipients:  recipients,
			StageID:     uuid.UUID(s.ID),
			CharacterID: uuid.UUID(sess.player.ID),
			EntityID:    uuid.UUID(entityID),
		})
	}

	g.logger.Info("Player removed from stage",
		logger.String("character_id", sess.player.ID.String()),
		logger.String("stage", s.Name),
		logger.Int("stage_players", s.PlayerCount()),
	)
}

func (g *Game) cleanupCombatForDepartedPlayer(s *stage.Stage, departedID ecs.EntityID, recipients []uuid.UUID) {
	if s == nil || departedID == uuid.Nil {
		return
	}
	if g.sys.npcRoutine != nil {
		g.sys.npcRoutine.ReleaseAllForPlayer(s, departedID)
	}
	if g.sys.attack == nil {
		return
	}
	stopped := g.sys.attack.ClearTarget(s, departedID)
	for _, attackerID := range stopped {
		if g.sys.ai != nil {
			g.sys.ai.OnCombatEnded(s, attackerID)
		}
		if len(recipients) > 0 && g.bus != nil {
			g.bus.Publish(gameevents.AttackStopped{
				Recipients: recipients,
				StageID:    uuid.UUID(s.ID),
				AttackerID: uuid.UUID(attackerID),
				TargetID:   uuid.UUID(departedID),
			})
		}
	}
}
