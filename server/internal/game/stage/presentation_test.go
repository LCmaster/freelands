package stage

import (
	"testing"

	"github.com/LCmaster/freelands/server/internal/game/spatial"
)

func floatPtr(v float64) *float64 { return &v }

func TestStagePresentationValidateEffectiveBounds(t *testing.T) {
	smallBounds := spatial.Bounds{MinX: 0, MaxX: 40, MinZ: 0, MaxZ: 40}

	tests := []struct {
		name           string
		def            StagePresentationDef
		bounds         spatial.Bounds
		hasVisualAsset bool
		wantErr        bool
	}{
		{
			name:    "near exceeds fallback far on non-visual stage",
			def:     StagePresentationDef{Camera: &StageCameraDef{Near: floatPtr(300)}},
			bounds:  smallBounds,
			wantErr: true,
		},
		{
			name:    "far below fallback near",
			def:     StagePresentationDef{Camera: &StageCameraDef{Far: floatPtr(0.05)}},
			bounds:  smallBounds,
			wantErr: true,
		},
		{
			name:    "min_zoom exceeds fallback max_zoom",
			def:     StagePresentationDef{Camera: &StageCameraDef{MinZoom: floatPtr(100)}},
			bounds:  smallBounds,
			wantErr: true,
		},
		{
			name:    "max_zoom below fallback min_zoom",
			def:     StagePresentationDef{Camera: &StageCameraDef{MaxZoom: floatPtr(40)}},
			bounds:  smallBounds,
			wantErr: true,
		},
		{
			name:           "near 300 allowed when visual asset raises effective far to 600",
			def:            StagePresentationDef{Camera: &StageCameraDef{Near: floatPtr(300)}},
			bounds:         smallBounds,
			hasVisualAsset: true,
			wantErr:        false,
		},
		{
			name:    "explicit valid pair overrides defaults cleanly",
			def:     StagePresentationDef{Camera: &StageCameraDef{Near: floatPtr(1), Far: floatPtr(10), MinZoom: floatPtr(2), MaxZoom: floatPtr(5)}},
			bounds:  smallBounds,
			wantErr: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.def.Validate(tc.bounds, tc.hasVisualAsset)
			if (err != nil) != tc.wantErr {
				t.Fatalf("Validate() err = %v, wantErr = %v", err, tc.wantErr)
			}
		})
	}
}
