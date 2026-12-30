package spatial

import (
	"fmt"
	"math"

	"github.com/qmuntal/gltf"
	"github.com/qmuntal/gltf/modeler"
)

type CollisionShape uint8

const (
	CollisionShapeBox CollisionShape = iota + 1
	CollisionShapeCylinder
)

const collisionFootClearance = 0.15

type StaticCollider struct {
	Name        string
	Kind        string
	Shape       CollisionShape
	WorldPos    Vec3
	Rotation    Quat
	InvRotation Quat
	LocalCenter Vec3
	HalfExtents Vec3
	Radius      float64
	MinY        float64
	MaxY        float64
	MinX        float64
	MaxX        float64
	MinZ        float64
	MaxZ        float64
}

type CollisionWorld struct {
	Colliders []StaticCollider
	BoxCount  int
	CylCount  int
}

func LoadCollisionGLB(path string) (*CollisionWorld, error) {
	doc, err := gltf.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open collision glb %q: %w", path, err)
	}

	cw := &CollisionWorld{
		Colliders: make([]StaticCollider, 0, len(doc.Nodes)),
	}

	for _, node := range doc.Nodes {
		if node == nil || node.Mesh == nil {
			continue
		}
		meshIdx := *node.Mesh
		if meshIdx < 0 || meshIdx >= len(doc.Meshes) {
			return nil, fmt.Errorf("collision node %q references invalid mesh index %d", node.Name, meshIdx)
		}
		extras, ok := node.Extras.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("collision node %q missing glTF extras metadata", node.Name)
		}
		shapeStr, _ := extras["freelands_shape"].(string)
		kindStr, _ := extras["freelands_collision_kind"].(string)

		var shape CollisionShape
		switch shapeStr {
		case "box":
			shape = CollisionShapeBox
		case "cylinder":
			shape = CollisionShapeCylinder
		default:
			return nil, fmt.Errorf("collision node %q has unsupported freelands_shape %q", node.Name, shapeStr)
		}

		t := node.TranslationOrDefault()
		r := node.RotationOrDefault()
		s := node.ScaleOrDefault()
		worldPos := Vec3{X: t[0], Y: t[1], Z: t[2]}
		rot := Quat{X: r[0], Y: r[1], Z: r[2], W: r[3]}.Normalize()
		invRot := rot.Conjugate()
		scale := Vec3{X: s[0], Y: s[1], Z: s[2]}

		mesh := doc.Meshes[meshIdx]
		hasVerts := false
		minL := Vec3{X: math.Inf(1), Y: math.Inf(1), Z: math.Inf(1)}
		maxL := Vec3{X: math.Inf(-1), Y: math.Inf(-1), Z: math.Inf(-1)}

		for _, prim := range mesh.Primitives {
			posIdx, ok := prim.Attributes[gltf.POSITION]
			if !ok || posIdx < 0 || posIdx >= len(doc.Accessors) {
				continue
			}
			positions, err := modeler.ReadPosition(doc, doc.Accessors[posIdx], nil)
			if err != nil {
				return nil, fmt.Errorf("collision node %q read POSITION: %w", node.Name, err)
			}
			for _, p := range positions {
				hasVerts = true
				sx := float64(p[0]) * scale.X
				sy := float64(p[1]) * scale.Y
				sz := float64(p[2]) * scale.Z
				if sx < minL.X {
					minL.X = sx
				}
				if sy < minL.Y {
					minL.Y = sy
				}
				if sz < minL.Z {
					minL.Z = sz
				}
				if sx > maxL.X {
					maxL.X = sx
				}
				if sy > maxL.Y {
					maxL.Y = sy
				}
				if sz > maxL.Z {
					maxL.Z = sz
				}
			}
		}
		if !hasVerts {
			return nil, fmt.Errorf("collision node %q has no POSITION vertices", node.Name)
		}

		localCenter := Vec3{
			X: (minL.X + maxL.X) * 0.5,
			Y: (minL.Y + maxL.Y) * 0.5,
			Z: (minL.Z + maxL.Z) * 0.5,
		}
		half := Vec3{
			X: (maxL.X - minL.X) * 0.5,
			Y: (maxL.Y - minL.Y) * 0.5,
			Z: (maxL.Z - minL.Z) * 0.5,
		}

		col := StaticCollider{
			Name:        node.Name,
			Kind:        kindStr,
			Shape:       shape,
			WorldPos:    worldPos,
			Rotation:    rot,
			InvRotation: invRot,
			LocalCenter: localCenter,
			HalfExtents: half,
		}

		if shape == CollisionShapeCylinder {
			center := worldPos.Add(rot.RotateVec3(localCenter))
			col.WorldPos = center
			col.LocalCenter = Vec3{}
			col.Radius = math.Max(half.X, half.Z)
			col.MinY = center.Y - half.Y
			col.MaxY = center.Y + half.Y
			col.MinX = center.X - col.Radius
			col.MaxX = center.X + col.Radius
			col.MinZ = center.Z - col.Radius
			col.MaxZ = center.Z + col.Radius
			cw.CylCount++
		} else {
			minX, maxX := math.Inf(1), math.Inf(-1)
			minY, maxY := math.Inf(1), math.Inf(-1)
			minZ, maxZ := math.Inf(1), math.Inf(-1)
			for _, cx := range []float64{minL.X, maxL.X} {
				for _, cy := range []float64{minL.Y, maxL.Y} {
					for _, cz := range []float64{minL.Z, maxL.Z} {
						wp := worldPos.Add(rot.RotateVec3(Vec3{X: cx, Y: cy, Z: cz}))
						if wp.X < minX {
							minX = wp.X
						}
						if wp.X > maxX {
							maxX = wp.X
						}
						if wp.Y < minY {
							minY = wp.Y
						}
						if wp.Y > maxY {
							maxY = wp.Y
						}
						if wp.Z < minZ {
							minZ = wp.Z
						}
						if wp.Z > maxZ {
							maxZ = wp.Z
						}
					}
				}
			}
			col.MinX, col.MaxX = minX, maxX
			col.MinY, col.MaxY = minY, maxY
			col.MinZ, col.MaxZ = minZ, maxZ
			cw.BoxCount++
		}

		cw.Colliders = append(cw.Colliders, col)
	}

	return cw, nil
}

// CheckCylinder tests whether a vertical actor cylinder centered at (pos.X, pos.Z)
// spanning [pos.Y+0.15, pos.Y+height] overlaps any static collider.
func (cw *CollisionWorld) CheckCylinder(pos Vec3, radius, height float64) (bool, Vec3) {
	if cw == nil || len(cw.Colliders) == 0 {
		return false, Vec3{}
	}
	footY := pos.Y + collisionFootClearance
	headY := pos.Y + height

	for i := range cw.Colliders {
		c := &cw.Colliders[i]
		if c.MaxY <= footY || c.MinY >= headY {
			continue
		}
		if pos.X+radius < c.MinX || pos.X-radius > c.MaxX || pos.Z+radius < c.MinZ || pos.Z-radius > c.MaxZ {
			continue
		}

		if c.Shape == CollisionShapeCylinder {
			dx := pos.X - c.WorldPos.X
			dz := pos.Z - c.WorldPos.Z
			distSq := dx*dx + dz*dz
			minDist := radius + c.Radius
			if distSq < minDist*minDist {
				dist := math.Sqrt(distSq)
				if dist < 1e-6 {
					return true, Vec3{X: 1}
				}
				return true, Vec3{X: dx / dist, Z: dz / dist}
			}
			continue
		}

		rel := pos.Sub(c.WorldPos)
		loc := c.InvRotation.RotateVec3(rel).Sub(c.LocalCenter)
		clampedX := math.Max(-c.HalfExtents.X, math.Min(loc.X, c.HalfExtents.X))
		clampedZ := math.Max(-c.HalfExtents.Z, math.Min(loc.Z, c.HalfExtents.Z))
		dx := loc.X - clampedX
		dz := loc.Z - clampedZ
		distSq := dx*dx + dz*dz
		if distSq >= radius*radius {
			continue
		}

		var localNormal Vec3
		if distSq > 1e-12 {
			dist := math.Sqrt(distSq)
			localNormal = Vec3{X: dx / dist, Z: dz / dist}
		} else {
			// Inside box core: push out along nearest horizontal face.
			penX := c.HalfExtents.X - math.Abs(loc.X)
			penZ := c.HalfExtents.Z - math.Abs(loc.Z)
			if penX < penZ {
				if loc.X >= 0 {
					localNormal = Vec3{X: 1}
				} else {
					localNormal = Vec3{X: -1}
				}
			} else {
				if loc.Z >= 0 {
					localNormal = Vec3{Z: 1}
				} else {
					localNormal = Vec3{Z: -1}
				}
			}
		}
		worldNormal := c.Rotation.RotateVec3(localNormal)
		worldNormal.Y = 0
		if worldNormal.LengthSq() < 1e-12 {
			return true, Vec3{X: 1}
		}
		return true, worldNormal.Normalize()
	}

	return false, Vec3{}
}

// SegmentClear returns true if moving an actor cylinder along a -> b in <= 0.25m
// substeps encounters no static colliders.
func (cw *CollisionWorld) SegmentClear(a, b Vec3, radius, height float64) bool {
	if cw == nil || len(cw.Colliders) == 0 {
		return true
	}
	dist := a.DistanceTo(b)
	steps := int(math.Ceil(dist / 0.05))
	if steps < 1 {
		steps = 1
	}
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		p := Vec3{
			X: a.X + (b.X-a.X)*t,
			Y: a.Y + (b.Y-a.Y)*t,
			Z: a.Z + (b.Z-a.Z)*t,
		}
		if blocked, _ := cw.CheckCylinder(p, radius, height); blocked {
			return false
		}
	}
	return true
}
