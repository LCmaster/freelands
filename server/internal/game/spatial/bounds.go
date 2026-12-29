package spatial

import "math"

// Bounds defines an explicit XZ world bounding rectangle.
type Bounds struct {
	MinX float64
	MaxX float64
	MinZ float64
	MaxZ float64
}

func (b Bounds) IsValid() bool {
	return b.MinX < b.MaxX && b.MinZ < b.MaxZ
}

func (b Bounds) Clamp(pos Vec3) Vec3 {
	if !b.IsValid() {
		return pos
	}
	pos.X = math.Max(b.MinX, math.Min(pos.X, b.MaxX))
	pos.Z = math.Max(b.MinZ, math.Min(pos.Z, b.MaxZ))
	return pos
}

func (b Bounds) Contains(pos Vec3) bool {
	if !b.IsValid() {
		return true
	}
	return pos.X >= b.MinX && pos.X <= b.MaxX && pos.Z >= b.MinZ && pos.Z <= b.MaxZ
}

func (b Bounds) Inset(margin float64) Bounds {
	if margin <= 0 || !b.IsValid() {
		return b
	}
	halfX := (b.MaxX - b.MinX) * 0.5
	halfZ := (b.MaxZ - b.MinZ) * 0.5
	mx := math.Min(margin, halfX)
	mz := math.Min(margin, halfZ)
	return Bounds{
		MinX: b.MinX + mx,
		MaxX: b.MaxX - mx,
		MinZ: b.MinZ + mz,
		MaxZ: b.MaxZ - mz,
	}
}
