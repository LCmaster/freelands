package game

import (
	"time"

	"github.com/LCmaster/freelands/server/internal/character"
	gameevents "github.com/LCmaster/freelands/server/internal/game/events"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/game/systems/npc"
	netevents "github.com/LCmaster/freelands/server/internal/network/events"
)

type sessionState uint8

const (
	sessionStateStageLoading sessionState = iota + 1
	sessionStateStageLoaded
)

type playerSession struct {
	sessionID                  netevents.SessionID
	player                     *stage.Player
	stageID                    stage.StageID
	pendingStageID             stage.StageID
	pendingSpawn               stage.SpawnPointID
	state                      sessionState
	disconnectedAt             time.Time
	hasSentResources           bool
	lastSentStamina            gameevents.ResourceView
	hasSentFocus               bool
	lastSentFocus              gameevents.ResourceView
	hasSentContemplation       bool
	lastAtPlaceOfContemplation bool
	activeDialogue             *npc.ActiveDialogueSession
}

type sessionRegistry struct {
	bySession map[netevents.SessionID]*playerSession
	byPlayer  map[character.CharacterID]*playerSession
}

func newSessionRegistry() *sessionRegistry {
	return &sessionRegistry{
		bySession: make(map[netevents.SessionID]*playerSession),
		byPlayer:  make(map[character.CharacterID]*playerSession),
	}
}

func (r *sessionRegistry) add(sess *playerSession) (evicted *playerSession) {
	if prev, ok := r.byPlayer[sess.player.ID]; ok {
		delete(r.bySession, prev.sessionID)
		evicted = prev
	}
	r.bySession[sess.sessionID] = sess
	r.byPlayer[sess.player.ID] = sess
	return evicted
}

func (r *sessionRegistry) markDisconnected(id netevents.SessionID, at time.Time) *playerSession {
	sess, ok := r.getBySession(id)
	if !ok {
		return nil
	}

	if !sess.disconnectedAt.IsZero() {
		return sess
	}

	sess.disconnectedAt = at
	return sess
}

// removeBySession only deletes byPlayer if it still points to the removed session
// so a late SessionDisconnected for a kicked client cannot evict its replacement.
func (r *sessionRegistry) removeBySession(id netevents.SessionID) *playerSession {
	sess, ok := r.bySession[id]
	if !ok {
		return nil
	}
	delete(r.bySession, id)
	if r.byPlayer[sess.player.ID] == sess {
		delete(r.byPlayer, sess.player.ID)
	}
	return sess
}

func (r *sessionRegistry) getBySession(id netevents.SessionID) (*playerSession, bool) {
	sess, ok := r.bySession[id]
	return sess, ok
}

func (r *sessionRegistry) getByPlayer(id character.CharacterID) (*playerSession, bool) {
	sess, ok := r.byPlayer[id]
	return sess, ok
}

func (r *sessionRegistry) expired(now time.Time, gracePeriod time.Duration) []*playerSession {
	var expired []*playerSession

	for _, sess := range r.bySession {
		if sess.disconnectedAt.IsZero() {
			continue
		}

		if now.After(sess.disconnectedAt.Add(gracePeriod)) {
			expired = append(expired, sess)
		}
	}

	return expired
}
