package game

import (
	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/game/ecs"
	gameevents "github.com/LCmaster/freelands/server/internal/game/events"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/game/systems/npc"
	"github.com/google/uuid"
)

func (g *Game) sessionByEntity(s *stage.Stage, entityID ecs.EntityID) *playerSession {
	for _, p := range s.Players {
		if p != nil && p.EntityID == entityID {
			if sess, ok := g.sessions.getByPlayer(p.ID); ok && sess.disconnectedAt.IsZero() {
				return sess
			}
			return nil
		}
	}
	return nil
}

func (g *Game) publishProgressionForEntity(s *stage.Stage, entityID ecs.EntityID) {
	if sess := g.sessionByEntity(s, entityID); sess != nil {
		publishPlayerProgression(g.bus, s, sess, g.catalogs.progression, false, g.catalogs.unarmedNoviceBase, g.catalogs.unarmedEliteBase)
	}
}

func (g *Game) publishResourcesForEntity(s *stage.Stage, entityID ecs.EntityID, reliable bool) {
	if sess := g.sessionByEntity(s, entityID); sess != nil {
		publishPlayerResources(g.bus, s, sess, reliable, false)
	}
}

func (g *Game) validateActiveDialogues() {
	if g.sys.dialogue == nil {
		return
	}
	for _, sess := range g.sessions.bySession {
		if sess == nil || sess.player == nil || sess.activeDialogue == nil {
			continue
		}
		if !sess.disconnectedAt.IsZero() || sess.state != sessionStateStageLoaded {
			sess.activeDialogue = nil
			continue
		}
		s, ok := g.stages[sess.stageID]
		if !ok {
			g.router.closeActiveDialogue(sess, npc.DialogueEndInvalidTarget)
			continue
		}
		if reason, valid := g.sys.dialogue.ValidateActive(s, sess.player.EntityID, sess.activeDialogue); !valid {
			g.router.closeActiveDialogue(sess, reason)
		}
	}
}

func (g *Game) syncContemplationZones() {
	for _, s := range g.stages {
		if !s.IsActive() {
			continue
		}
		for _, p := range s.Players {
			if p == nil || p.EntityID == uuid.Nil {
				continue
			}
			sess, ok := g.sessions.getByPlayer(p.ID)
			if !ok || !sess.disconnectedAt.IsZero() {
				continue
			}
			atSpot := stage.IsAtPlaceOfContemplation(s, p.EntityID)
			if !sess.hasSentContemplation || sess.lastAtPlaceOfContemplation != atSpot {
				publishPlayerProgression(g.bus, s, sess, g.catalogs.progression, false, g.catalogs.unarmedNoviceBase, g.catalogs.unarmedEliteBase)
			}
		}
	}
}

func (g *Game) broadcastSnapshots() {
	for _, s := range g.stages {
		if !s.IsActive() {
			continue
		}
		recipients := g.router.stageRecipients(s, character.CharacterID{})
		if len(recipients) == 0 {
			continue
		}
		g.bus.Publish(gameevents.StageSnapshotUpdated{
			Recipients: recipients,
			StageID:    uuid.UUID(s.ID),
			Tick:       g.tick,
			Entities:   buildStageEntitiesWithCatalog(s, g.catalogs.appearance),
			Initial:    false,
		})

		for pid := range s.Players {
			if sess, ok := g.sessions.getByPlayer(pid); ok &&
				sess.state == sessionStateStageLoaded &&
				sess.stageID == s.ID &&
				sess.disconnectedAt.IsZero() {
				publishPlayerResources(g.bus, s, sess, false, false)
			}
		}
	}
}
