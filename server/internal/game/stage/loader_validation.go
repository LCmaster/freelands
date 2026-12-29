package stage

import (
	"fmt"
	"strings"
	"time"

	"github.com/LCmaster/freelands/server/internal/dialogue"
	"github.com/LCmaster/freelands/server/internal/game/ecs"
)

// ValidateDialogueReferences verifies that every archetype and entity carrying a
// DialogueComponent references a loaded dialogue definition.
func ValidateDialogueReferences(cat *Catalog, dialogues *dialogue.Catalog) error {
	if cat == nil {
		return nil
	}
	dialogueQuery := ecs.NewQuery(ecs.Comp[DialogueComponent]())
	for archID, arch := range cat.Archetypes {
		raw, ok := arch.Components["dialogue"]
		if !ok {
			continue
		}
		var dlg DialogueComponent
		if err := decodeStrictJSON(raw, &dlg); err != nil {
			return fmt.Errorf("archetype %q component \"dialogue\": %w", archID, err)
		}
		if strings.TrimSpace(dlg.DialogueID) == "" {
			return fmt.Errorf("archetype %q dialogue_id cannot be empty", archID)
		}
		if _, exists := dialogues.Get(dlg.DialogueID); !exists {
			return fmt.Errorf("archetype %q references unknown dialogue %q", archID, dlg.DialogueID)
		}
	}
	for _, s := range cat.Stages {
		if s == nil || s.ECS == nil {
			continue
		}
		for entityID := range dialogueQuery.Iter(s.ECS) {
			dlg, _ := ecs.Get[DialogueComponent](s.ECS, entityID)
			if strings.TrimSpace(dlg.DialogueID) == "" {
				return fmt.Errorf("stage %q entity %s dialogue_id cannot be empty", s.Slug, entityID)
			}
			if _, exists := dialogues.Get(dlg.DialogueID); !exists {
				return fmt.Errorf("stage %q entity %s references unknown dialogue %q", s.Slug, entityID, dlg.DialogueID)
			}
		}
	}
	return nil
}

func checkParentCycle(start ecs.EntityID, parents map[ecs.EntityID]ecs.EntityID) error {
	seen := map[ecs.EntityID]struct{}{start: {}}
	cur := start
	for {
		parent, ok := parents[cur]
		if !ok {
			return nil
		}
		if _, dup := seen[parent]; dup {
			return fmt.Errorf("hierarchy cycle detected involving entity %s", start)
		}
		seen[parent] = struct{}{}
		cur = parent
	}
}

func validateNPCRoutines(s *Stage) error {
	if s == nil || s.ECS == nil {
		return nil
	}
	q := ecs.NewQuery(ecs.Comp[NPCRoutineComponent]())
	for eid := range q.Iter(s.ECS) {
		rc, _ := ecs.Get[NPCRoutineComponent](s.ECS, eid)
		switch rc.Mode {
		case NPCRoutinePatrol:
			if s.AI == nil {
				return fmt.Errorf("entity %s npc_routine mode %q requires patrol_routes", eid, rc.Mode)
			}
			if _, ok := s.AI.Routes[rc.RouteID]; !ok {
				return fmt.Errorf("entity %s npc_routine references unknown route_id %q", eid, rc.RouteID)
			}
		case NPCRoutinePOIRoam:
			if len(s.AI.POIsMatchingTags(rc.AllowedTags)) == 0 {
				return fmt.Errorf("entity %s npc_routine mode %q matched no points_of_interest for tags %v", eid, rc.Mode, rc.AllowedTags)
			}
		case NPCRoutineLocalShift:
			if rc.HomeRadius < 0 || !isFiniteFloat(rc.HomeRadius) {
				return fmt.Errorf("entity %s npc_routine home_radius must be >= 0 (got %v)", eid, rc.HomeRadius)
			}
			matchedPOIs := len(s.AI.POIsMatchingTags(rc.AllowedTags))
			if rc.HomeRadius == 0 && (len(rc.AllowedTags) == 0 || matchedPOIs == 0) {
				return fmt.Errorf("entity %s npc_routine mode %q requires home_radius > 0 or matching allowed_tags", eid, rc.Mode)
			}
		case NPCRoutineAnchored:
			// valid
		default:
			return fmt.Errorf("entity %s npc_routine has invalid mode %q", eid, rc.Mode)
		}

		if time.Duration(rc.DwellMin) < 0 || time.Duration(rc.DwellMax) < 0 {
			return fmt.Errorf("entity %s npc_routine dwell durations cannot be negative", eid)
		}
		if time.Duration(rc.DwellMax) > 0 && time.Duration(rc.DwellMax) < time.Duration(rc.DwellMin) {
			return fmt.Errorf("entity %s npc_routine dwell_max (%s) cannot be less than dwell_min (%s)", eid, time.Duration(rc.DwellMax), time.Duration(rc.DwellMin))
		}
		if time.Duration(rc.PauseGrace) < 0 {
			return fmt.Errorf("entity %s npc_routine pause_grace cannot be negative", eid)
		}

		if rc.Mode != NPCRoutineAnchored {
			mc, hasMove := ecs.Get[MovementComponent](s.ECS, eid)
			if !hasMove || mc.Speed <= 0 {
				return fmt.Errorf("entity %s npc_routine mode %q requires movement component with speed > 0", eid, rc.Mode)
			}
		}
	}
	return nil
}
