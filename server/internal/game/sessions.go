package game

import (
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/network"
)

type sessionState uint8

const (
	sessionStateStageLoading sessionState = iota + 1
	sessionStateStageLoaded
)

type playerSession struct {
	clientID       network.ClientID
	player         *stage.Player
	stageID        stage.StageID
	pendingStageID stage.StageID
	pendingSpawn   stage.SpawnPointID
	state          sessionState
}

type sessionRegistry struct {
	byClient map[network.ClientID]*playerSession
	byPlayer map[stage.PlayerID]*playerSession
}

func newSessionRegistry() *sessionRegistry {
	return &sessionRegistry{
		byClient: make(map[network.ClientID]*playerSession),
		byPlayer: make(map[stage.PlayerID]*playerSession),
	}
}

func (r *sessionRegistry) add(sess *playerSession) (evicted *playerSession) {
	if prev, ok := r.byPlayer[sess.player.ID]; ok {
		delete(r.byClient, prev.clientID)
		evicted = prev
	}
	r.byClient[sess.clientID] = sess
	r.byPlayer[sess.player.ID] = sess
	return evicted
}

// removeByClient only deletes byPlayer if it still points to the removed session
// so a late OnDisconnect for a kicked client cannot evict its replacement.
func (r *sessionRegistry) removeByClient(id network.ClientID) *playerSession {
	sess, ok := r.byClient[id]
	if !ok {
		return nil
	}
	delete(r.byClient, id)
	if r.byPlayer[sess.player.ID] == sess {
		delete(r.byPlayer, sess.player.ID)
	}
	return sess
}

func (r *sessionRegistry) getByClient(id network.ClientID) (*playerSession, bool) {
	sess, ok := r.byClient[id]
	return sess, ok
}

func (r *sessionRegistry) getByPlayer(id stage.PlayerID) (*playerSession, bool) {
	sess, ok := r.byPlayer[id]
	return sess, ok
}
