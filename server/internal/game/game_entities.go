package game

type EntityKind string

const (
	EntityPlayer   EntityKind = "player"
	EntityNPC      EntityKind = "npc"
	EntityCreature EntityKind = "creature"
	EntityObject   EntityKind = "object"
	EntityLocation EntityKind = "location"
)
