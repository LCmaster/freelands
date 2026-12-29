package stage

import "time"

type ItemComponent struct {
	Entry ItemEntry
}

func (ItemComponent) ComponentName() string { return "item" }

type LootContainerComponent struct {
	Name           string      `json:"name"`
	Items          []ItemEntry `json:"items"`
	DespawnOnEmpty bool        `json:"despawn_on_empty,omitempty"`
	ExpiresAt      time.Time   `json:"-"`
}

func (LootContainerComponent) ComponentName() string { return "loot_container" }
