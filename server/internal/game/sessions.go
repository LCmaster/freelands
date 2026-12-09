package game

import (
	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	netevents "github.com/LCmaster/freelands/server/internal/network/events"
)

type sessionState uint8

const (
	sessionStateStageLoading sessionState = iota + 1
	sessionStateStageLoaded
)

type playerSession struct {
	sessionID          netevents.SessionID
	player             *stage.Player
	stageID            stage.StageID
	pendingStageID     stage.StageID
	pendingSpawn       stage.SpawnPointID
	pendingReason      stage.StageTransitionReason
	pendingFromStageID stage.StageID
	state              sessionState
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
