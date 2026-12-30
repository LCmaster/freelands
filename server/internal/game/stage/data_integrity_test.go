package stage_test

import (
	"testing"

	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/dialogue"
	"github.com/LCmaster/freelands/server/internal/game/ecs"
	"github.com/LCmaster/freelands/server/internal/game/spatial"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/item"
	"github.com/LCmaster/freelands/server/internal/progression"
	"github.com/LCmaster/freelands/server/internal/quest"
)

// TestDataIntegrity cross-validates every catalog under data/ in one fast gate:
// items, merchants, dialogues, progression techniques, stages, quests, POIs,
// patrol routes, and NPC spawn walkability.
func TestDataIntegrity(t *testing.T) {
	const dataDir = "../../../../data"

	itemCat, err := item.LoadCatalog(dataDir)
	if err != nil {
		t.Fatalf("item.LoadCatalog: %v", err)
	}
	if _, err := item.LoadMerchantCatalog(dataDir, itemCat); err != nil {
		t.Fatalf("item.LoadMerchantCatalog: %v", err)
	}
	dialogueCat, err := dialogue.LoadCatalog(dataDir)
	if err != nil {
		t.Fatalf("dialogue.LoadCatalog: %v", err)
	}
	if _, err := progression.LoadCatalog(dataDir); err != nil {
		t.Fatalf("progression.LoadCatalog: %v", err)
	}
	if _, err := character.LoadAppearanceCatalog(dataDir); err != nil {
		t.Fatalf("character.LoadAppearanceCatalog: %v", err)
	}
	stageCat, err := stage.LoadCatalog(dataDir, itemCat)
	if err != nil {
		t.Fatalf("stage.LoadCatalog: %v", err)
	}
	if err := stage.ValidateDialogueReferences(stageCat, dialogueCat); err != nil {
		t.Fatalf("ValidateDialogueReferences: %v", err)
	}
	questCat, err := quest.LoadCatalog(dataDir, itemCat, func(archID string) bool {
		_, ok := stageCat.Archetypes[archID]
		return ok
	})
	if err != nil {
		t.Fatalf("quest.LoadCatalog: %v", err)
	}
	if err := dialogueCat.ValidateQuestReferences(func(id string) bool {
		_, ok := questCat.Get(quest.QuestID(id))
		return ok
	}); err != nil {
		t.Fatalf("ValidateQuestReferences: %v", err)
	}

	routineQuery := ecs.NewQuery(ecs.Comp[stage.NPCRoutineComponent]())
	for _, s := range stageCat.Stages {
		defSpawn, ok := s.SpawnPoints[stage.DefaultSpawnPoint]
		if !ok {
			t.Errorf("stage %q missing default spawn point", s.Slug)
		} else if !s.IsInBounds(defSpawn.Position) {
			t.Errorf("stage %q default spawn %+v out of bounds %+v", s.Slug, defSpawn.Position, s.Bounds)
		}

		if s.NavGrid == nil || s.Collision == nil {
			continue
		}
		if s.AI != nil {
			for poiID, poi := range s.AI.POIs {
				if blocked, _ := s.Collision.CheckCylinder(poi.Position, spatial.DefaultActorRadius, spatial.DefaultActorHeight); blocked {
					t.Errorf("stage %q POI %q at %+v clips static collider", s.Slug, poiID, poi.Position)
				}
			}
			for routeID, route := range s.AI.Routes {
				for i, stop := range route.Stops {
					if blocked, _ := s.Collision.CheckCylinder(stop.Position, spatial.DefaultActorRadius, spatial.DefaultActorHeight); blocked {
						t.Errorf("stage %q route %q stop[%d] at %+v clips static collider", s.Slug, routeID, i, stop.Position)
					}
				}
			}
		}
		for eid := range routineQuery.Iter(s.ECS) {
			tr, _ := ecs.Get[spatial.Transform](s.ECS, eid)
			ident, _ := ecs.Get[stage.IdentityComponent](s.ECS, eid)
			if blocked, _ := s.Collision.CheckCylinder(tr.Position, spatial.DefaultActorRadius, spatial.DefaultActorHeight); blocked {
				t.Errorf("stage %q NPC %s (%s) spawn %+v clips static collider", s.Slug, eid, ident.Name, tr.Position)
			}
			py := tr.Position.Y
			if _, _, ok := s.NavGrid.FindNearestWalkable(tr.Position.X, tr.Position.Z, &py, 0.75); !ok {
				t.Errorf("stage %q NPC %s (%s) spawn %+v has no walkable cell within 0.75m", s.Slug, eid, ident.Name, tr.Position)
			}
		}
	}
}
