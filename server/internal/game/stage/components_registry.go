package stage

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/LCmaster/freelands/server/internal/game/ecs"
)

type componentApplier func(store *ecs.Store, id ecs.EntityID, raw json.RawMessage) error

func newComponentRegistry() map[string]componentApplier {
	reg := make(map[string]componentApplier)
	registerDataComponent[MovementComponent](reg)
	registerDataComponent[HealthComponent](reg)
	registerDataComponent[InteractableComponent](reg)
	registerDataComponent[DoorComponent](reg)
	registerDataComponent[LockComponent](reg)
	registerDataComponent[PortalComponent](reg)
	registerDataComponent[DialogueComponent](reg)
	registerDataComponent[AIBehaviorComponent](reg)
	registerDataComponent[AIStateComponent](reg)
	registerDataComponent[NPCRoutineComponent](reg)
	registerDataComponent[TargetComponent](reg)
	registerDataComponent[AttackableComponent](reg)
	registerDataComponent[AttackStatsComponent](reg)
	registerDataComponent[SpawnOriginComponent](reg)
	registerDataComponent[LootContainerComponent](reg)
	registerDataComponent[ContemplationComponent](reg)
	return reg
}

func registerDataComponent[T ecs.Component](reg map[string]componentApplier) {
	var zero T
	name := zero.ComponentName()
	reg[name] = func(store *ecs.Store, id ecs.EntityID, raw json.RawMessage) error {
		var comp T
		if err := decodeStrictJSON(raw, &comp); err != nil {
			return fmt.Errorf("component %q: %w", name, err)
		}
		ecs.Set(store, id, comp)
		return nil
	}
}

func applyComponents(store *ecs.Store, id ecs.EntityID, comps map[string]json.RawMessage, reg map[string]componentApplier) error {
	for name, raw := range comps {
		apply, ok := reg[name]
		if !ok {
			return fmt.Errorf("unknown component %q", name)
		}
		if err := apply(store, id, raw); err != nil {
			return err
		}
		if name == "dialogue" {
			if dlg, ok := ecs.Get[DialogueComponent](store, id); ok && strings.TrimSpace(dlg.DialogueID) == "" {
				return fmt.Errorf("component %q: dialogue_id cannot be empty", name)
			}
		}
	}
	return nil
}
