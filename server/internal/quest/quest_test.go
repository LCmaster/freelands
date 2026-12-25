package quest

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/LCmaster/freelands/server/internal/item"
)

func TestLoadCatalogFromDataDir(t *testing.T) {
	items, err := item.LoadCatalog("../../../data")
	if err != nil {
		t.Fatalf("item.LoadCatalog failed: %v", err)
	}
	archExists := func(id string) bool {
		return id == "/creatures/wildlife/wolf" ||
			id == "/creatures/wildlife/rat" ||
			id == "/creatures/wildlife/rabbit" ||
			id == "/characters/humanoids/inn/innkeeper"
	}
	cat, err := LoadCatalog("../../../data", items, archExists)
	if err != nil {
		t.Fatalf("LoadCatalog failed: %v", err)
	}
	for _, id := range []QuestID{"forest_wolf_cull", "pelt_shipment", "inn_cellar_rats"} {
		def, ok := cat.Get(id)
		if !ok {
			t.Fatalf("expected quest %q in catalog", id)
		}
		if def.Repeatable {
			t.Fatalf("expected quest %q to be one-time (repeatable: false)", id)
		}
	}
	rats, _ := cat.Get("inn_cellar_rats")
	if rats.TurnInTargetID != "/characters/humanoids/inn/innkeeper" {
		t.Fatalf("expected inn_cellar_rats turn_in_target_id innkeeper, got %q", rats.TurnInTargetID)
	}
}

func TestLoadCatalogValidationErrors(t *testing.T) {
	items := &item.Catalog{
		ItemDefinitions: map[item.ItemDefinitionID]item.ItemDefinition{
			"/materials/wolf_pelt": {
				ID:       "/materials/wolf_pelt",
				Name:     "Wolf Pelt",
				Type:     item.ItemTypeMaterial,
				MaxStack: 10,
				Slot:     item.EquipmentNoSlot,
			},
			"/currency/gold_coin": {
				ID:       "/currency/gold_coin",
				Name:     "Gold Coin",
				Type:     item.ItemTypeCurrency,
				MaxStack: 1000,
				Slot:     item.EquipmentNoSlot,
			},
		},
	}
	archExists := func(id string) bool {
		return id == "/creatures/wildlife/wolf" || id == "/characters/humanoids/guards/town_guard"
	}

	tests := []struct {
		name  string
		files map[string]string
		isErr bool
	}{
		{
			name: "duplicate quest id across files",
			files: map[string]string{
				"a.json": `{"id":"dup","title":"A","description":"Desc","repeatable":false,"objectives":[{"id":"o1","type":"interact","target_id":"/characters/humanoids/guards/town_guard","required_count":1}],"rewards":[]}`,
				"b.json": `{"id":"dup","title":"B","description":"Desc","repeatable":false,"objectives":[{"id":"o1","type":"interact","target_id":"/characters/humanoids/guards/town_guard","required_count":1}],"rewards":[]}`,
			},
			isErr: true,
		},
		{
			name: "missing archetype reference on kill objective",
			files: map[string]string{
				"a.json": `{"id":"q","title":"Q","description":"Desc","repeatable":false,"objectives":[{"id":"k","type":"kill","target_archetype_id":"/creatures/dragon","required_count":1}],"rewards":[]}`,
			},
			isErr: true,
		},
		{
			name: "missing target_id on interact objective",
			files: map[string]string{
				"a.json": `{"id":"q","title":"Q","description":"Desc","repeatable":false,"objectives":[{"id":"i","type":"interact","target_id":"/characters/humanoids/missing","required_count":1}],"rewards":[]}`,
			},
			isErr: true,
		},
		{
			name: "missing turn_in_target_id on quest definition",
			files: map[string]string{
				"a.json": `{"id":"q","title":"Q","description":"Desc","repeatable":false,"turn_in_target_id":"/characters/humanoids/missing","objectives":[{"id":"i","type":"interact","target_id":"/characters/humanoids/guards/town_guard","required_count":1}],"rewards":[]}`,
			},
			isErr: true,
		},
		{
			name: "missing item reference on collect objective",
			files: map[string]string{
				"a.json": `{"id":"q","title":"Q","description":"Desc","repeatable":false,"objectives":[{"id":"c","type":"collect","item_def_id":"/materials/missing","required_count":1}],"rewards":[]}`,
			},
			isErr: true,
		},
		{
			name: "missing item reference on reward",
			files: map[string]string{
				"a.json": `{"id":"q","title":"Q","description":"Desc","repeatable":false,"objectives":[{"id":"i","type":"interact","target_id":"/characters/humanoids/guards/town_guard","required_count":1}],"rewards":[{"item_def_id":"/items/missing","quantity":1}]}`,
			},
			isErr: true,
		},
		{
			name: "non-positive required_count",
			files: map[string]string{
				"a.json": `{"id":"q","title":"Q","description":"Desc","repeatable":false,"objectives":[{"id":"i","type":"interact","target_id":"/characters/humanoids/guards/town_guard","required_count":0}],"rewards":[]}`,
			},
			isErr: true,
		},
		{
			name: "non-positive reward quantity",
			files: map[string]string{
				"a.json": `{"id":"q","title":"Q","description":"Desc","repeatable":false,"objectives":[{"id":"i","type":"interact","target_id":"/characters/humanoids/guards/town_guard","required_count":1}],"rewards":[{"item_def_id":"/currency/gold_coin","quantity":0}]}`,
			},
			isErr: true,
		},
		{
			name: "mismatched field on kill objective",
			files: map[string]string{
				"a.json": `{"id":"q","title":"Q","description":"Desc","repeatable":false,"objectives":[{"id":"k","type":"kill","target_archetype_id":"/creatures/wildlife/wolf","item_def_id":"/materials/wolf_pelt","required_count":1}],"rewards":[]}`,
			},
			isErr: true,
		},
		{
			name: "unknown objective type",
			files: map[string]string{
				"a.json": `{"id":"q","title":"Q","description":"Desc","repeatable":false,"objectives":[{"id":"x","type":"escort","target_id":"/characters/humanoids/guards/town_guard","required_count":1}],"rewards":[]}`,
			},
			isErr: true,
		},
		{
			name: "unknown JSON field rejected",
			files: map[string]string{
				"a.json": `{"id":"q","extra":true,"title":"Q","description":"Desc","repeatable":false,"objectives":[{"id":"i","type":"interact","target_id":"/characters/humanoids/guards/town_guard","required_count":1}],"rewards":[]}`,
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			questDir := filepath.Join(root, "quests")
			if err := os.MkdirAll(questDir, 0o755); err != nil {
				t.Fatal(err)
			}
			for name, body := range tc.files {
				if err := os.WriteFile(filepath.Join(questDir, name), []byte(body), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			_, err := LoadCatalog(root, items, archExists)
			if err == nil {
				t.Fatal("expected error, got nil")
			}
			if tc.isErr && !errors.Is(err, ErrInvalidQuest) {
				t.Fatalf("expected ErrInvalidQuest, got %v", err)
			}
		})
	}
}
