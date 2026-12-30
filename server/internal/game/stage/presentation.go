package stage

import (
	"errors"
	"fmt"
	"math"

	"github.com/LCmaster/freelands/server/internal/game/spatial"
)

const (
	defaultCameraNear    = 0.1
	defaultCameraFar     = 250.0
	defaultCameraMinZoom = 48.0
	defaultCameraMaxZoom = 96.0
)

// StagePresentationDef holds optional client presentation metadata authored in stage.json.
// Gameplay collision, traversal, and bounds remain independent of these rendering settings.
type StagePresentationDef struct {
	BackgroundColor    string              `json:"background_color,omitempty"`
	HideAuthoredShells *bool               `json:"hide_authored_shells,omitempty"`
	Camera             *StageCameraDef     `json:"camera,omitempty"`
	Lighting           *StageLightingDef   `json:"lighting,omitempty"`
	Atmosphere         *StageAtmosphereDef `json:"atmosphere,omitempty"`
}

type StageCameraDef struct {
	Offset       []float64 `json:"offset,omitempty"`
	ViewSpan     *float64  `json:"view_span,omitempty"`
	Near         *float64  `json:"near,omitempty"`
	Far          *float64  `json:"far,omitempty"`
	MinZoom      *float64  `json:"min_zoom,omitempty"`
	MaxZoom      *float64  `json:"max_zoom,omitempty"`
	ShadowExtent *float64  `json:"shadow_extent,omitempty"`
}

type StagePointLightDef struct {
	Position  []float64 `json:"position"`
	Color     string    `json:"color"`
	Intensity float64   `json:"intensity"`
	Distance  *float64  `json:"distance,omitempty"`
	Decay     *float64  `json:"decay,omitempty"`
}

type StageLightingDef struct {
	HemisphereSky        string               `json:"hemisphere_sky,omitempty"`
	HemisphereGround     string               `json:"hemisphere_ground,omitempty"`
	HemisphereIntensity  *float64             `json:"hemisphere_intensity,omitempty"`
	DirectionalColor     string               `json:"directional_color,omitempty"`
	DirectionalIntensity *float64             `json:"directional_intensity,omitempty"`
	DirectionalOffset    []float64            `json:"directional_offset,omitempty"`
	PointLights          []StagePointLightDef `json:"point_lights,omitempty"`
}

type StageBloomDef struct {
	Enabled   bool    `json:"enabled"`
	Threshold float64 `json:"threshold"`
	Strength  float64 `json:"strength"`
	Radius    float64 `json:"radius"`
}

type StageFogDef struct {
	Color string  `json:"color"`
	Near  float64 `json:"near"`
	Far   float64 `json:"far"`
}

type StageAtmosphereDef struct {
	ToneMappingExposure  *float64       `json:"tone_mapping_exposure,omitempty"`
	EnvironmentIntensity *float64       `json:"environment_intensity,omitempty"`
	Fog                  *StageFogDef   `json:"fog,omitempty"`
	Bloom                *StageBloomDef `json:"bloom,omitempty"`
}

func isFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func validateVec3(field string, v []float64, required bool) error {
	if len(v) == 0 {
		if required {
			return fmt.Errorf("%s must contain 3 numbers", field)
		}
		return nil
	}
	if len(v) != 3 {
		return fmt.Errorf("%s must contain 3 numbers (got %d)", field, len(v))
	}
	for i, c := range v {
		if !isFinite(c) {
			return fmt.Errorf("%s[%d] must be finite", field, i)
		}
	}
	return nil
}

func (p *StagePresentationDef) Validate(bounds spatial.Bounds, hasVisualAsset bool) error {
	if p == nil {
		return nil
	}
	if p.Camera != nil {
		if err := validateVec3("presentation.camera.offset", p.Camera.Offset, false); err != nil {
			return err
		}
		if p.Camera.ViewSpan != nil && (!isFinite(*p.Camera.ViewSpan) || *p.Camera.ViewSpan <= 0) {
			return errors.New("presentation.camera.view_span must be finite and > 0")
		}
		if p.Camera.Near != nil && (!isFinite(*p.Camera.Near) || *p.Camera.Near <= 0) {
			return errors.New("presentation.camera.near must be finite and > 0")
		}
		if p.Camera.Far != nil && (!isFinite(*p.Camera.Far) || *p.Camera.Far <= 0) {
			return errors.New("presentation.camera.far must be finite and > 0")
		}
		effNear := defaultCameraNear
		if p.Camera.Near != nil {
			effNear = *p.Camera.Near
		}
		effFar := defaultCameraFar
		if hasVisualAsset {
			maxSpan := math.Max(bounds.MaxX-bounds.MinX, bounds.MaxZ-bounds.MinZ)
			effFar = math.Max(defaultCameraFar, math.Max(maxSpan*4, 600.0))
		}
		if p.Camera.Far != nil {
			effFar = *p.Camera.Far
		}
		if effFar <= effNear {
			return fmt.Errorf("presentation.camera effective far (%v) must be > near (%v)", effFar, effNear)
		}
		if p.Camera.MinZoom != nil && (!isFinite(*p.Camera.MinZoom) || *p.Camera.MinZoom <= 0) {
			return errors.New("presentation.camera.min_zoom must be finite and > 0")
		}
		if p.Camera.MaxZoom != nil && (!isFinite(*p.Camera.MaxZoom) || *p.Camera.MaxZoom <= 0) {
			return errors.New("presentation.camera.max_zoom must be finite and > 0")
		}
		effMinZoom := defaultCameraMinZoom
		if p.Camera.MinZoom != nil {
			effMinZoom = *p.Camera.MinZoom
		}
		effMaxZoom := defaultCameraMaxZoom
		if p.Camera.MaxZoom != nil {
			effMaxZoom = *p.Camera.MaxZoom
		}
		if effMinZoom > effMaxZoom {
			return fmt.Errorf("presentation.camera effective min_zoom (%v) must be <= max_zoom (%v)", effMinZoom, effMaxZoom)
		}
		if p.Camera.ShadowExtent != nil && (!isFinite(*p.Camera.ShadowExtent) || *p.Camera.ShadowExtent <= 0) {
			return errors.New("presentation.camera.shadow_extent must be finite and > 0")
		}
	}
	if p.Lighting != nil {
		if p.Lighting.HemisphereIntensity != nil && (!isFinite(*p.Lighting.HemisphereIntensity) || *p.Lighting.HemisphereIntensity < 0) {
			return errors.New("presentation.lighting.hemisphere_intensity must be finite and >= 0")
		}
		if p.Lighting.DirectionalIntensity != nil && (!isFinite(*p.Lighting.DirectionalIntensity) || *p.Lighting.DirectionalIntensity < 0) {
			return errors.New("presentation.lighting.directional_intensity must be finite and >= 0")
		}
		if err := validateVec3("presentation.lighting.directional_offset", p.Lighting.DirectionalOffset, false); err != nil {
			return err
		}
		for i, pl := range p.Lighting.PointLights {
			if err := validateVec3(fmt.Sprintf("presentation.lighting.point_lights[%d].position", i), pl.Position, true); err != nil {
				return err
			}
			if pl.Color == "" {
				return fmt.Errorf("presentation.lighting.point_lights[%d].color cannot be empty", i)
			}
			if !isFinite(pl.Intensity) || pl.Intensity < 0 {
				return fmt.Errorf("presentation.lighting.point_lights[%d].intensity must be finite and >= 0", i)
			}
			if pl.Distance != nil && (!isFinite(*pl.Distance) || *pl.Distance < 0) {
				return fmt.Errorf("presentation.lighting.point_lights[%d].distance must be finite and >= 0", i)
			}
			if pl.Decay != nil && (!isFinite(*pl.Decay) || *pl.Decay < 0) {
				return fmt.Errorf("presentation.lighting.point_lights[%d].decay must be finite and >= 0", i)
			}
		}
	}
	if p.Atmosphere != nil {
		if p.Atmosphere.ToneMappingExposure != nil && (!isFinite(*p.Atmosphere.ToneMappingExposure) || *p.Atmosphere.ToneMappingExposure <= 0) {
			return errors.New("presentation.atmosphere.tone_mapping_exposure must be finite and > 0")
		}
		if p.Atmosphere.EnvironmentIntensity != nil && (!isFinite(*p.Atmosphere.EnvironmentIntensity) || *p.Atmosphere.EnvironmentIntensity < 0) {
			return errors.New("presentation.atmosphere.environment_intensity must be finite and >= 0")
		}
		if p.Atmosphere.Fog != nil {
			if p.Atmosphere.Fog.Color == "" {
				return errors.New("presentation.atmosphere.fog.color cannot be empty")
			}
			if !isFinite(p.Atmosphere.Fog.Near) || !isFinite(p.Atmosphere.Fog.Far) || p.Atmosphere.Fog.Far <= p.Atmosphere.Fog.Near {
				return errors.New("presentation.atmosphere.fog must have finite near < far")
			}
		}
		if p.Atmosphere.Bloom != nil {
			if !isFinite(p.Atmosphere.Bloom.Threshold) || !isFinite(p.Atmosphere.Bloom.Strength) || !isFinite(p.Atmosphere.Bloom.Radius) {
				return errors.New("presentation.atmosphere.bloom values must be finite")
			}
		}
	}
	return nil
}
