package protocol

const (
	ActionHandshake       = "session.handshake"
	ActionStageLoad       = "stage.load"
	ActionStageLoaded     = "stage.loaded"
	ActionSnapshot        = "snapshot"
	ActionPlayerMove      = "player.move"
	ActionPlayerJoined    = "player.joined"
	ActionPlayerLeft      = "player.left"
	ActionPlayerRespawned = "player.respawned"
	ActionPlayerResources = "player.resources"
	ActionEntityDied      = "entity.died"
	ActionChatMessage     = "chat.message"
	ActionDoorOpen        = "door.open"
	ActionDoorClose       = "door.close"
	ActionNPCTalk         = "npc.talk"
	ActionTargetAttack    = "target.attack"
	ActionAttackStarted   = "attack.started"
	ActionAttackExecuted  = "attack.executed"
	ActionAttackStopped   = "attack.stopped"
	ActionServerBroadcast = "server.broadcast"
	ActionError           = "error"
)
