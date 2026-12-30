package game

import (
	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/game/ecs"
	gameevents "github.com/LCmaster/freelands/server/internal/game/events"
	"github.com/LCmaster/freelands/server/internal/game/spatial"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/game/systems/npc"
	"github.com/LCmaster/freelands/server/internal/logger"
	"github.com/google/uuid"
)

func clearRespawnRequested(s *stage.Stage, entityID ecs.EntityID) {
	if s == nil || s.ECS == nil || entityID == uuid.Nil {
		return
	}
	if death, ok := ecs.Get[stage.DeathComponent](s.ECS, entityID); ok && death.RespawnRequested {
		death.RespawnRequested = false
		ecs.Set(s.ECS, entityID, *death)
	}
}

func (g *Game) handleEntityDied(evt stage.EntityDiedEvent) {
	stg, ok := g.stages[evt.StageID]
	if !ok {
		return
	}

	if g.sys.loot != nil {
		g.sys.loot.GenerateForCreature(stg, evt.EntityID)
	}
	for _, p := range stg.Players {
		if p != nil && p.EntityID == evt.EntityID {
			if sess, ok := g.sessions.getByPlayer(p.ID); ok {
				g.router.closeActiveDialogue(sess, npc.DialogueEndInterrupted)
			}
			if progCmp, ok := ecs.Get[stage.ProgressionComponent](stg.ECS, evt.EntityID); ok {
				changed := len(progCmp.State.ActiveSustained) > 0 || progCmp.State.QueuedTechnique != nil
				clear(progCmp.State.ActiveSustained)
				progCmp.State.QueuedTechnique = nil
				p.Progression = progCmp.State.Clone()
				if changed {
					g.publishProgressionForEntity(stg, evt.EntityID)
				}
			}
			break
		}
	}
	diedIDStr := evt.EntityID.String()
	for _, sess := range g.sessions.bySession {
		if sess != nil && sess.activeDialogue != nil && sess.stageID == stg.ID && sess.activeDialogue.NPCEntityID == diedIDStr {
			g.router.closeActiveDialogue(sess, npc.DialogueEndInvalidTarget)
		}
	}
	g.awardPlayerKillProficiency(stg, evt.KillerEntityID, evt.EntityID, evt.WeaponDiscipline, evt.ActionID)
	g.onEntityKilledForQuests(stg, evt)

	recipients := g.router.stageRecipients(stg, character.CharacterID{})
	if len(recipients) == 0 {
		return
	}

	g.bus.Publish(gameevents.EntityDied{
		Recipients: recipients,
		StageID:    uuid.UUID(evt.StageID),
		EntityID:   uuid.UUID(evt.EntityID),
		KillerID:   uuid.UUID(evt.KillerEntityID),
	})
}

func (g *Game) handlePlayerRespawn(evt stage.PlayerRespawnEvent) {
	if evt.FromStage == nil {
		return
	}
	currentStage, ok := g.stages[evt.FromStage.ID]
	if !ok || currentStage != evt.FromStage {
		clearRespawnRequested(evt.FromStage, evt.EntityID)
		return
	}

	sess, ok := g.sessions.getByPlayer(evt.CharacterID)
	if !ok || sess.player == nil || sess.state != sessionStateStageLoaded || sess.stageID != currentStage.ID || sess.player.EntityID != evt.EntityID {
		clearRespawnRequested(currentStage, evt.EntityID)
		return
	}

	destStage, ok := g.stages[evt.ToStageID]
	if !ok {
		g.logger.Error("Respawn destination stage not found",
			logger.String("character_id", evt.CharacterID.String()),
			logger.String("stage_id", evt.ToStageID.String()),
		)
		clearRespawnRequested(currentStage, evt.EntityID)
		return
	}

	spawn := evt.ToSpawnPoint
	if spawn == "" {
		spawn = stage.DefaultSpawnPoint
	}
	if _, ok := destStage.SpawnPoints[spawn]; !ok {
		g.logger.Error("Invalid respawn spawn point",
			logger.String("character_id", evt.CharacterID.String()),
			logger.String("stage", destStage.Name),
			logger.String("spawn", string(spawn)),
		)
		clearRespawnRequested(currentStage, evt.EntityID)
		return
	}

	if currentStage.ID == destStage.ID {
		g.relocateInStage(currentStage, sess, spawn)
		return
	}

	currentStage.Events.Emit(stage.StageTransitionEvent{
		FromStage:     currentStage,
		TargetID:      evt.EntityID,
		CharacterID:   evt.CharacterID,
		TargetStageID: destStage.ID,
		TargetSpawn:   spawn,
	})
}

func (g *Game) relocateInStage(s *stage.Stage, sess *playerSession, spawn stage.SpawnPointID) {
	if s == nil || sess == nil || sess.player == nil {
		return
	}
	g.router.closeActiveDialogue(sess, npc.DialogueEndInterrupted)
	entityID := sess.player.EntityID
	if err := s.RespawnPlayer(sess.player, spawn); err != nil {
		g.logger.Error("Failed to respawn player in same stage",
			logger.String("character_id", sess.player.ID.String()),
			logger.String("stage", s.Name),
			logger.Err(err),
		)
		clearRespawnRequested(s, entityID)
		return
	}

	tr, ok := ecs.Get[spatial.Transform](s.ECS, entityID)
	if !ok {
		return
	}

	if recipients := g.router.stageRecipients(s, character.CharacterID{}); len(recipients) > 0 {
		g.bus.Publish(gameevents.PlayerRespawned{
			Recipients:  recipients,
			StageID:     uuid.UUID(s.ID),
			CharacterID: uuid.UUID(sess.player.ID),
			EntityID:    uuid.UUID(entityID),
			Position: gameevents.Vec3{
				X: tr.Position.X,
				Y: tr.Position.Y,
				Z: tr.Position.Z,
			},
			Rotation: gameevents.Quat{
				X: tr.Rotation.X,
				Y: tr.Rotation.Y,
				Z: tr.Rotation.Z,
				W: tr.Rotation.W,
			},
		})
	}
	publishPlayerResources(g.bus, s, sess, true, true)
}

func (g *Game) handleStageTransition(evt stage.StageTransitionEvent) {
	if evt.FromStage == nil {
		return
	}
	sess, ok := g.sessions.getByPlayer(evt.CharacterID)
	if !ok || sess.player == nil {
		clearRespawnRequested(evt.FromStage, evt.TargetID)
		return
	}
	if sess.state != sessionStateStageLoaded ||
		sess.stageID != evt.FromStage.ID ||
		sess.player.EntityID != evt.TargetID {
		clearRespawnRequested(evt.FromStage, evt.TargetID)
		return
	}

	destStage, ok := g.stages[evt.TargetStageID]
	if !ok {
		clearRespawnRequested(evt.FromStage, evt.TargetID)
		if sess.disconnectedAt.IsZero() {
			g.router.reject(sess.sessionID, "", gameevents.RejectionStageNotFound, "Destination stage does not exist.")
		}
		return
	}

	spawn := evt.TargetSpawn
	if spawn == "" {
		spawn = stage.DefaultSpawnPoint
	}
	if _, ok := destStage.SpawnPoints[spawn]; !ok {
		clearRespawnRequested(evt.FromStage, evt.TargetID)
		g.logger.Error("Invalid transition spawn point",
			logger.String("stage", destStage.Name),
			logger.String("spawn", string(spawn)),
		)
		return
	}

	if evt.FromStage.ID == destStage.ID {
		g.relocateInStage(evt.FromStage, sess, spawn)
		return
	}

	g.router.closeActiveDialogue(sess, npc.DialogueEndInterrupted)
	entityID := sess.player.EntityID
	recipients := g.router.stageRecipients(evt.FromStage, sess.player.ID)
	evt.FromStage.RemovePlayer(sess.player.ID)
	g.cleanupCombatForDepartedPlayer(evt.FromStage, entityID, recipients)
	if len(recipients) > 0 {
		g.bus.Publish(gameevents.PlayerLeftStage{
			Recipients:  recipients,
			StageID:     uuid.UUID(evt.FromStage.ID),
			CharacterID: uuid.UUID(sess.player.ID),
			EntityID:    uuid.UUID(entityID),
		})
	}

	sess.stageID = stage.StageID{}
	sess.pendingStageID = destStage.ID
	sess.pendingSpawn = spawn
	sess.state = sessionStateStageLoading

	if sess.disconnectedAt.IsZero() {
		g.bus.Publish(buildStageLoadAssigned(sess.sessionID, destStage))
	}

	g.logger.Info("Player transitioning stage",
		logger.String("character_id", sess.player.ID.String()),
		logger.String("from_stage", evt.FromStage.Name),
		logger.String("to_stage", destStage.Name),
	)
}

func buildStageLoadAssigned(sessionID uuid.UUID, s *stage.Stage) gameevents.StageLoadAssigned {
	evt := gameevents.StageLoadAssigned{
		SessionID:    sessionID,
		StageID:      uuid.UUID(s.ID),
		StageName:    s.Name,
		StageSlug:    s.Slug,
		VisualAsset:  s.VisualAsset,
		Presentation: mapStagePresentationView(s.Presentation),
	}
	if s.Bounds.IsValid() {
		evt.Bounds = &gameevents.StageBoundsView{
			MinX: s.Bounds.MinX,
			MaxX: s.Bounds.MaxX,
			MinZ: s.Bounds.MinZ,
			MaxZ: s.Bounds.MaxZ,
		}
	}
	return evt
}

func cloneFloat64Ptr(p *float64) *float64 {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func cloneFloat64Slice(s []float64) []float64 {
	if len(s) == 0 {
		return nil
	}
	out := make([]float64, len(s))
	copy(out, s)
	return out
}

func mapStagePresentationView(def *stage.StagePresentationDef) *gameevents.StagePresentationView {
	if def == nil {
		return nil
	}
	view := &gameevents.StagePresentationView{
		BackgroundColor: def.BackgroundColor,
	}
	if def.HideAuthoredShells != nil {
		v := *def.HideAuthoredShells
		view.HideAuthoredShells = &v
	}
	if def.Camera != nil {
		view.Camera = &gameevents.StageCameraView{
			Offset:       cloneFloat64Slice(def.Camera.Offset),
			ViewSpan:     cloneFloat64Ptr(def.Camera.ViewSpan),
			Near:         cloneFloat64Ptr(def.Camera.Near),
			Far:          cloneFloat64Ptr(def.Camera.Far),
			MinZoom:      cloneFloat64Ptr(def.Camera.MinZoom),
			MaxZoom:      cloneFloat64Ptr(def.Camera.MaxZoom),
			ShadowExtent: cloneFloat64Ptr(def.Camera.ShadowExtent),
		}
	}
	if def.Lighting != nil {
		lv := &gameevents.StageLightingView{
			HemisphereSky:        def.Lighting.HemisphereSky,
			HemisphereGround:     def.Lighting.HemisphereGround,
			HemisphereIntensity:  cloneFloat64Ptr(def.Lighting.HemisphereIntensity),
			DirectionalColor:     def.Lighting.DirectionalColor,
			DirectionalIntensity: cloneFloat64Ptr(def.Lighting.DirectionalIntensity),
			DirectionalOffset:    cloneFloat64Slice(def.Lighting.DirectionalOffset),
		}
		if len(def.Lighting.PointLights) > 0 {
			lv.PointLights = make([]gameevents.StagePointLightView, len(def.Lighting.PointLights))
			for i, pl := range def.Lighting.PointLights {
				lv.PointLights[i] = gameevents.StagePointLightView{
					Position:  cloneFloat64Slice(pl.Position),
					Color:     pl.Color,
					Intensity: pl.Intensity,
					Distance:  cloneFloat64Ptr(pl.Distance),
					Decay:     cloneFloat64Ptr(pl.Decay),
				}
			}
		}
		view.Lighting = lv
	}
	if def.Atmosphere != nil {
		av := &gameevents.StageAtmosphereView{
			ToneMappingExposure:  cloneFloat64Ptr(def.Atmosphere.ToneMappingExposure),
			EnvironmentIntensity: cloneFloat64Ptr(def.Atmosphere.EnvironmentIntensity),
		}
		if def.Atmosphere.Fog != nil {
			av.Fog = &gameevents.StageFogView{
				Color: def.Atmosphere.Fog.Color,
				Near:  def.Atmosphere.Fog.Near,
				Far:   def.Atmosphere.Fog.Far,
			}
		}
		if def.Atmosphere.Bloom != nil {
			av.Bloom = &gameevents.StageBloomView{
				Enabled:   def.Atmosphere.Bloom.Enabled,
				Threshold: def.Atmosphere.Bloom.Threshold,
				Strength:  def.Atmosphere.Bloom.Strength,
				Radius:    def.Atmosphere.Bloom.Radius,
			}
		}
		view.Atmosphere = av
	}
	return view
}
