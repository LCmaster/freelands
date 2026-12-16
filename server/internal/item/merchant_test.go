package item

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadMerchantCatalog(t *testing.T) {
	items, err := LoadCatalog("../../../data")
	if err != nil {
		t.Fatalf("LoadCatalog failed: %v", err)
	}
	shops, err := LoadMerchantCatalog("../../../data", items)
	if err != nil {
		t.Fatalf("LoadMerchantCatalog failed: %v", err)
	}
	def, ok := shops.Get("/characters/humanoids/merchants/shopkeeper")
	if !ok || len(def.Offers) != 6 {
		t.Fatalf("expected 6 outfitter shop offers, got ok=%v len=%d", ok, len(def.Offers))
	}
	innDef, ok := shops.Get("/characters/humanoids/inn/innkeeper")
	if !ok || len(innDef.Offers) != 3 {
		t.Fatalf("expected 3 innkeeper shop offers, got ok=%v len=%d", ok, len(innDef.Offers))
	}
}

func TestLoadMerchantCatalogValidationErrors(t *testing.T) {
	items := &Catalog{
		ItemDefinitions: map[ItemDefinitionID]ItemDefinition{
			"/materials/rat_tail": {
				ID:       "/materials/rat_tail",
				Name:     "Rat Tail",
				Type:     ItemTypeMaterial,
				Weight:   100,
				MaxStack: 20,
				Slot:     EquipmentNoSlot,
			},
		},
	}

	tests := []struct {
		name    string
		content string
		wantErr string
	}{
		{
			name:    "unknown item",
			content: `{"version":1,"merchant_archetype_id":"/npc/shop","items":[{"item_id":"/weapons/missing","price":10,"stock":-1}]}`,
			wantErr: "unknown item",
		},
		{
			name:    "negative price",
			content: `{"version":1,"merchant_archetype_id":"/npc/shop","items":[{"item_id":"/materials/rat_tail","price":-1,"stock":-1}]}`,
			wantErr: "price cannot be negative",
		},
		{
			name:    "invalid stock",
			content: `{"version":1,"merchant_archetype_id":"/npc/shop","items":[{"item_id":"/materials/rat_tail","price":5,"stock":-2}]}`,
			wantErr: "stock must be >= -1",
		},
		{
			name:    "duplicate offer",
			content: `{"version":1,"merchant_archetype_id":"/npc/shop","items":[{"item_id":"/materials/rat_tail","price":5,"stock":-1},{"item_id":"/materials/rat_tail","price":5,"stock":1}]}`,
			wantErr: "duplicate offer",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			shopsDir := filepath.Join(root, "shops")
			if err := os.MkdirAll(shopsDir, 0o755); err != nil {
				t.Fatalf("MkdirAll failed: %v", err)
			}
			if err := os.WriteFile(filepath.Join(shopsDir, "shop.json"), []byte(tc.content), 0o600); err != nil {
				t.Fatalf("WriteFile failed: %v", err)
			}
			_, err := LoadMerchantCatalog(root, items)
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("expected error containing %q, got %v", tc.wantErr, err)
			}
		})
	}
}
