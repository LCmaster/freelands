package item

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

type MerchantOfferDef struct {
	ItemID ItemDefinitionID `json:"item_id"`
	Price  int64            `json:"price"`
	Stock  int32            `json:"stock"`
}

type MerchantCatalogFile struct {
	Version             int                `json:"version"`
	MerchantArchetypeID string             `json:"merchant_archetype_id"`
	Greeting            string             `json:"greeting,omitempty"`
	Offers              []MerchantOfferDef `json:"items"`
}

type MerchantDefinition struct {
	ArchetypeID string
	Greeting    string
	Offers      []MerchantOfferDef
}

type MerchantCatalog struct {
	Definitions map[string]MerchantDefinition
}

func (c *MerchantCatalog) Get(archetypeID string) (MerchantDefinition, bool) {
	if c == nil {
		return MerchantDefinition{}, false
	}
	def, ok := c.Definitions[archetypeID]
	return def, ok
}

func LoadMerchantCatalog(configuredDir string, items *Catalog) (*MerchantCatalog, error) {
	dataDir, err := ResolveDataDir(configuredDir)
	if err != nil {
		return nil, err
	}

	shopsDir := filepath.Join(dataDir, "shops")
	defs := make(map[string]MerchantDefinition)
	if _, err := os.Stat(shopsDir); os.IsNotExist(err) {
		return &MerchantCatalog{Definitions: defs}, nil
	}

	err = filepath.WalkDir(shopsDir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() || !strings.HasSuffix(path, ".json") {
			return nil
		}

		raw, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("read shop %q: %w", path, err)
		}

		var file MerchantCatalogFile
		if err := decodeStrictJSON(raw, &file); err != nil {
			return fmt.Errorf("parse shop %q: %w", path, err)
		}
		if file.Version != dataSchemaVersion {
			return fmt.Errorf("shop %q: unsupported version %d", path, file.Version)
		}
		if strings.TrimSpace(file.MerchantArchetypeID) == "" {
			return fmt.Errorf("shop %q: merchant_archetype_id cannot be empty", path)
		}
		if _, dup := defs[file.MerchantArchetypeID]; dup {
			return fmt.Errorf("shop %q: duplicate merchant archetype %q", path, file.MerchantArchetypeID)
		}

		seenItems := make(map[ItemDefinitionID]struct{}, len(file.Offers))
		for _, offer := range file.Offers {
			if _, ok := items.Get(offer.ItemID); !ok {
				return fmt.Errorf("shop %q: offer references unknown item %q", path, offer.ItemID)
			}
			if offer.Price < 0 {
				return fmt.Errorf("shop %q: offer %q price cannot be negative (%d)", path, offer.ItemID, offer.Price)
			}
			if offer.Stock < -1 {
				return fmt.Errorf("shop %q: offer %q stock must be >= -1 (%d)", path, offer.ItemID, offer.Stock)
			}
			if _, dup := seenItems[offer.ItemID]; dup {
				return fmt.Errorf("shop %q: duplicate offer for item %q", path, offer.ItemID)
			}
			seenItems[offer.ItemID] = struct{}{}
		}

		offersCopy := make([]MerchantOfferDef, len(file.Offers))
		copy(offersCopy, file.Offers)
		defs[file.MerchantArchetypeID] = MerchantDefinition{
			ArchetypeID: file.MerchantArchetypeID,
			Greeting:    strings.TrimSpace(file.Greeting),
			Offers:      offersCopy,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	return &MerchantCatalog{Definitions: defs}, nil
}
