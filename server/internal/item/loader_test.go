package item

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadCatalog(t *testing.T) {
	cat, err := LoadCatalog("../../../data")
	if err != nil {
		t.Fatalf("LoadCatalog failed: %v", err)
	}

	if got := len(cat.ItemDefinitions); got != 6 {
		t.Fatalf("ItemDefinitions count = %d, want 6", got)
	}

	dagger, ok := cat.Get("/weapons/rusty_dagger")
	if !ok {
		t.Fatal("expected /weapons/rusty_dagger in catalog")
	}
	if dagger.ID != "/weapons/rusty_dagger" {
		t.Errorf("dagger.ID = %q, want %q", dagger.ID, "/weapons/rusty_dagger")
	}
	if dagger.Name != "Rusty Dagger" {
		t.Errorf("dagger.Name = %q, want %q", dagger.Name, "Rusty Dagger")
	}
	if dagger.Weight != 1000 {
		t.Errorf("dagger.Weight = %d, want 1000", dagger.Weight)
	}

	capDef, ok := cat.Get("/armor/leather_cap")
	if !ok {
		t.Fatal("expected /armor/leather_cap in catalog")
	}
	if capDef.ID != "/armor/leather_cap" {
		t.Errorf("capDef.ID = %q, want %q", capDef.ID, "/armor/leather_cap")
	}
	if capDef.Weight != 1200 {
		t.Errorf("capDef.Weight = %d, want 1200", capDef.Weight)
	}
}

func TestNilCatalogGet(t *testing.T) {
	var cat *Catalog
	if _, ok := cat.Get("/weapons/rusty_dagger"); ok {
		t.Fatal("expected nil catalog Get to return false")
	}
}

func TestLoadCatalogValidationErrors(t *testing.T) {
	tests := []struct {
		name    string
		content string
		wantErr string
	}{
		{
			name:    "empty item id",
			content: `{"version":1,"category":"weapons","items":[{"id":"","name":"Broken","weight":100,"slot":"main_hand"}]}`,
			wantErr: "item id cannot be empty",
		},
		{
			name:    "duplicate item id",
			content: `{"version":1,"category":"weapons","items":[{"id":"dup","name":"A","weight":100,"slot":"main_hand"},{"id":"dup","name":"B","weight":100,"slot":"main_hand"}]}`,
			wantErr: "duplicate item id",
		},
		{
			name:    "negative weight",
			content: `{"version":1,"category":"weapons","items":[{"id":"feather","name":"Feather","weight":-1,"slot":"none"}]}`,
			wantErr: "weight cannot be negative",
		},
		{
			name:    "unsupported version",
			content: `{"version":99,"category":"weapons","items":[]}`,
			wantErr: "unsupported version 99",
		},
		{
			name:    "unknown json field",
			content: `{"version":1,"category":"weapons","items":[{"id":"odd","name":"Odd","weight":10,"slot":"none","mystery":true}]}`,
			wantErr: "unknown field",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			itemsDir := filepath.Join(root, "items")
			if err := os.MkdirAll(itemsDir, 0o755); err != nil {
				t.Fatalf("MkdirAll failed: %v", err)
			}
			if err := os.WriteFile(filepath.Join(itemsDir, "weapons.json"), []byte(tc.content), 0o600); err != nil {
				t.Fatalf("WriteFile failed: %v", err)
			}

			_, err := LoadCatalog(root)
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.wantErr)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("expected error containing %q, got %v", tc.wantErr, err)
			}
		})
	}
}
