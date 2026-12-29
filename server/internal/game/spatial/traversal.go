package spatial

import (
	"fmt"
	"math"
	"sort"

	"github.com/qmuntal/gltf"
	"github.com/qmuntal/gltf/modeler"
)

const (
	traversalGridCellSize = 4.0
	traversalBaryEpsilon  = 1e-4
)

type gridKey struct {
	X int
	Z int
}

type quantVert struct {
	X int64
	Y int64
	Z int64
}

func quantizeVert(v Vec3) quantVert {
	return quantVert{
		X: int64(math.Round(v.X * 1000)),
		Y: int64(math.Round(v.Y * 1000)),
		Z: int64(math.Round(v.Z * 1000)),
	}
}

type Tri3 struct {
	A    Vec3
	B    Vec3
	C    Vec3
	MinX float64
	MaxX float64
	MinZ float64
	MaxZ float64
}

func newTri3(a, b, c Vec3) Tri3 {
	return Tri3{
		A:    a,
		B:    b,
		C:    c,
		MinX: math.Min(a.X, math.Min(b.X, c.X)),
		MaxX: math.Max(a.X, math.Max(b.X, c.X)),
		MinZ: math.Min(a.Z, math.Min(b.Z, c.Z)),
		MaxZ: math.Max(a.Z, math.Max(b.Z, c.Z)),
	}
}

func (t *Tri3) sampleY(x, z float64) (float64, bool) {
	if x < t.MinX-traversalBaryEpsilon || x > t.MaxX+traversalBaryEpsilon ||
		z < t.MinZ-traversalBaryEpsilon || z > t.MaxZ+traversalBaryEpsilon {
		return 0, false
	}
	v0x, v0z := t.C.X-t.A.X, t.C.Z-t.A.Z
	v1x, v1z := t.B.X-t.A.X, t.B.Z-t.A.Z
	v2x, v2z := x-t.A.X, z-t.A.Z

	dot00 := v0x*v0x + v0z*v0z
	dot01 := v0x*v1x + v0z*v1z
	dot02 := v0x*v2x + v0z*v2z
	dot11 := v1x*v1x + v1z*v1z
	dot12 := v1x*v2x + v1z*v2z

	denom := dot00*dot11 - dot01*dot01
	if math.Abs(denom) < 1e-12 {
		return 0, false
	}
	inv := 1.0 / denom
	u := (dot11*dot02 - dot01*dot12) * inv
	v := (dot00*dot12 - dot01*dot02) * inv
	if u >= -traversalBaryEpsilon && v >= -traversalBaryEpsilon && u+v <= 1.0+traversalBaryEpsilon {
		w := 1.0 - u - v
		return w*t.A.Y + v*t.B.Y + u*t.C.Y, true
	}
	return 0, false
}

type TraversalSurface struct {
	ID          int
	Name        string
	SurfaceType string
	Triangles   []Tri3
	MinX        float64
	MaxX        float64
	MinZ        float64
	MaxZ        float64
	MinY        float64
	MaxY        float64
	cellSize    float64
	grid        map[gridKey][]int
}

type TraversalSeamDef struct {
	Source      string `json:"source"`
	Destination string `json:"destination"`
}

type TraversalSeam struct {
	SurfaceA int
	SurfaceB int
	P0       Vec3
	P1       Vec3
}

type TraversalWorld struct {
	Surfaces    []TraversalSurface
	Seams       []TraversalSeam
	byName      map[string]int
	seamsBySurf map[int][]int
}

func (tw *TraversalWorld) SurfaceID(name string) (int, bool) {
	if tw == nil {
		return -1, false
	}
	id, ok := tw.byName[name]
	return id, ok
}

// NewFlatTraversalWorld builds a single flat rectangular traversal surface (used by tests and flat stages).
func NewFlatTraversalWorld(name string, minX, maxX, minZ, maxZ, y float64) *TraversalWorld {
	tris := []Tri3{
		newTri3(Vec3{X: minX, Y: y, Z: minZ}, Vec3{X: minX, Y: y, Z: maxZ}, Vec3{X: maxX, Y: y, Z: maxZ}),
		newTri3(Vec3{X: minX, Y: y, Z: minZ}, Vec3{X: maxX, Y: y, Z: maxZ}, Vec3{X: maxX, Y: y, Z: minZ}),
	}
	grid := make(map[gridKey][]int)
	for ti, tri := range tris {
		x0 := int(math.Floor(tri.MinX / traversalGridCellSize))
		x1 := int(math.Floor(tri.MaxX / traversalGridCellSize))
		z0 := int(math.Floor(tri.MinZ / traversalGridCellSize))
		z1 := int(math.Floor(tri.MaxZ / traversalGridCellSize))
		for gz := z0; gz <= z1; gz++ {
			for gx := x0; gx <= x1; gx++ {
				k := gridKey{X: gx, Z: gz}
				grid[k] = append(grid[k], ti)
			}
		}
	}
	return &TraversalWorld{
		Surfaces: []TraversalSurface{
			{
				ID:        0,
				Name:      name,
				MinX:      minX,
				MaxX:      maxX,
				MinZ:      minZ,
				MaxZ:      maxZ,
				MinY:      y,
				MaxY:      y,
				Triangles: tris,
				cellSize:  traversalGridCellSize,
				grid:      grid,
			},
		},
		byName: map[string]int{name: 0},
	}
}

func LoadTraversalGLB(path string, declaredSeams []TraversalSeamDef) (*TraversalWorld, error) {
	doc, err := gltf.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open traversal glb %q: %w", path, err)
	}

	tw := &TraversalWorld{
		Surfaces:    make([]TraversalSurface, 0, len(doc.Nodes)),
		byName:      make(map[string]int, len(doc.Nodes)),
		seamsBySurf: make(map[int][]int),
	}
	vertSets := make([]map[quantVert]Vec3, 0, len(doc.Nodes))

	for _, node := range doc.Nodes {
		if node == nil || node.Mesh == nil {
			continue
		}
		if extras, ok := node.Extras.(map[string]any); ok {
			if w, hasW := extras["freelands_walkable"].(bool); hasW && !w {
				continue
			}
		}
		meshIdx := *node.Mesh
		if meshIdx < 0 || meshIdx >= len(doc.Meshes) {
			return nil, fmt.Errorf("traversal node %q references invalid mesh index %d", node.Name, meshIdx)
		}

		surfType := ""
		if extras, ok := node.Extras.(map[string]any); ok {
			surfType, _ = extras["freelands_surface_type"].(string)
		}

		t := node.TranslationOrDefault()
		r := node.RotationOrDefault()
		s := node.ScaleOrDefault()
		worldPos := Vec3{X: t[0], Y: t[1], Z: t[2]}
		rot := Quat{X: r[0], Y: r[1], Z: r[2], W: r[3]}.Normalize()
		scale := Vec3{X: s[0], Y: s[1], Z: s[2]}

		mesh := doc.Meshes[meshIdx]
		surf := TraversalSurface{
			ID:          len(tw.Surfaces),
			Name:        node.Name,
			SurfaceType: surfType,
			MinX:        math.Inf(1),
			MaxX:        math.Inf(-1),
			MinZ:        math.Inf(1),
			MaxZ:        math.Inf(-1),
			MinY:        math.Inf(1),
			MaxY:        math.Inf(-1),
			cellSize:    traversalGridCellSize,
			grid:        make(map[gridKey][]int),
		}
		qverts := make(map[quantVert]Vec3)

		for _, prim := range mesh.Primitives {
			posIdx, ok := prim.Attributes[gltf.POSITION]
			if !ok || posIdx < 0 || posIdx >= len(doc.Accessors) {
				continue
			}
			rawPos, err := modeler.ReadPosition(doc, doc.Accessors[posIdx], nil)
			if err != nil {
				return nil, fmt.Errorf("traversal node %q read POSITION: %w", node.Name, err)
			}
			worldVerts := make([]Vec3, len(rawPos))
			for i, p := range rawPos {
				sv := Vec3{X: float64(p[0]) * scale.X, Y: float64(p[1]) * scale.Y, Z: float64(p[2]) * scale.Z}
				wv := worldPos.Add(rot.RotateVec3(sv))
				worldVerts[i] = wv
				qverts[quantizeVert(wv)] = wv
				if wv.X < surf.MinX {
					surf.MinX = wv.X
				}
				if wv.X > surf.MaxX {
					surf.MaxX = wv.X
				}
				if wv.Y < surf.MinY {
					surf.MinY = wv.Y
				}
				if wv.Y > surf.MaxY {
					surf.MaxY = wv.Y
				}
				if wv.Z < surf.MinZ {
					surf.MinZ = wv.Z
				}
				if wv.Z > surf.MaxZ {
					surf.MaxZ = wv.Z
				}
			}

			var indices []uint32
			if prim.Indices != nil {
				indIdx := *prim.Indices
				if indIdx < 0 || indIdx >= len(doc.Accessors) {
					return nil, fmt.Errorf("traversal node %q invalid indices accessor %d", node.Name, indIdx)
				}
				indices, err = modeler.ReadIndices(doc, doc.Accessors[indIdx], nil)
				if err != nil {
					return nil, fmt.Errorf("traversal node %q read indices: %w", node.Name, err)
				}
			} else {
				indices = make([]uint32, len(worldVerts))
				for i := range indices {
					indices[i] = uint32(i)
				}
			}

			for i := 0; i+2 < len(indices); i += 3 {
				a := worldVerts[indices[i]]
				b := worldVerts[indices[i+1]]
				c := worldVerts[indices[i+2]]
				// Skip degenerate zero-area XZ triangles.
				area2 := math.Abs((b.X-a.X)*(c.Z-a.Z) - (c.X-a.X)*(b.Z-a.Z))
				if area2 < 1e-8 {
					continue
				}
				triIdx := len(surf.Triangles)
				tri := newTri3(a, b, c)
				surf.Triangles = append(surf.Triangles, tri)

				gx0 := int(math.Floor(tri.MinX / surf.cellSize))
				gx1 := int(math.Floor(tri.MaxX / surf.cellSize))
				gz0 := int(math.Floor(tri.MinZ / surf.cellSize))
				gz1 := int(math.Floor(tri.MaxZ / surf.cellSize))
				for gx := gx0; gx <= gx1; gx++ {
					for gz := gz0; gz <= gz1; gz++ {
						k := gridKey{X: gx, Z: gz}
						surf.grid[k] = append(surf.grid[k], triIdx)
					}
				}
			}
		}

		if len(surf.Triangles) == 0 {
			return nil, fmt.Errorf("traversal node %q has no valid triangles", node.Name)
		}
		if _, dup := tw.byName[surf.Name]; dup {
			return nil, fmt.Errorf("duplicate traversal surface name %q", surf.Name)
		}
		tw.byName[surf.Name] = surf.ID
		tw.Surfaces = append(tw.Surfaces, surf)
		vertSets = append(vertSets, qverts)
	}

	// Derive exact 1mm shared-vertex seams between distinct surfaces (never proximity-inferred).
	derivedByPair := make(map[[2]int]TraversalSeam)
	for i := 0; i < len(tw.Surfaces); i++ {
		for j := i + 1; j < len(tw.Surfaces); j++ {
			var shared []Vec3
			for qk, wp := range vertSets[i] {
				if _, ok := vertSets[j][qk]; ok {
					shared = append(shared, wp)
				}
			}
			if len(shared) < 2 {
				continue
			}
			sort.Slice(shared, func(a, b int) bool {
				if shared[a].X != shared[b].X {
					return shared[a].X < shared[b].X
				}
				if shared[a].Z != shared[b].Z {
					return shared[a].Z < shared[b].Z
				}
				return shared[a].Y < shared[b].Y
			})
			// Use the extreme endpoints of the shared boundary vertices.
			p0 := shared[0]
			p1 := shared[len(shared)-1]
			derivedByPair[[2]int{i, j}] = TraversalSeam{
				SurfaceA: i,
				SurfaceB: j,
				P0:       p0,
				P1:       p1,
			}
		}
	}

	addSeam := func(sm TraversalSeam) {
		idx := len(tw.Seams)
		tw.Seams = append(tw.Seams, sm)
		tw.seamsBySurf[sm.SurfaceA] = append(tw.seamsBySurf[sm.SurfaceA], idx)
		tw.seamsBySurf[sm.SurfaceB] = append(tw.seamsBySurf[sm.SurfaceB], idx)
	}

	if len(declaredSeams) > 0 {
		seen := make(map[[2]int]bool, len(declaredSeams))
		for _, def := range declaredSeams {
			idA, okA := tw.byName[def.Source]
			idB, okB := tw.byName[def.Destination]
			if !okA {
				return nil, fmt.Errorf("traversal_seams references unknown surface %q", def.Source)
			}
			if !okB {
				return nil, fmt.Errorf("traversal_seams references unknown surface %q", def.Destination)
			}
			if idA == idB {
				return nil, fmt.Errorf("traversal_seams cannot connect surface %q to itself", def.Source)
			}
			key := [2]int{idA, idB}
			if idA > idB {
				key = [2]int{idB, idA}
			}
			sm, ok := derivedByPair[key]
			if !ok {
				return nil, fmt.Errorf("declared seam %q <-> %q does not share an exact 1mm edge in traversal.glb", def.Source, def.Destination)
			}
			if seen[key] {
				continue
			}
			seen[key] = true
			addSeam(sm)
		}
	} else {
		keys := make([][2]int, 0, len(derivedByPair))
		for k := range derivedByPair {
			keys = append(keys, k)
		}
		sort.Slice(keys, func(a, b int) bool {
			if keys[a][0] != keys[b][0] {
				return keys[a][0] < keys[b][0]
			}
			return keys[a][1] < keys[b][1]
		})
		for _, k := range keys {
			addSeam(derivedByPair[k])
		}
	}

	return tw, nil
}

func (tw *TraversalWorld) SampleSurface(surfaceID int, x, z float64) (float64, bool) {
	if tw == nil || surfaceID < 0 || surfaceID >= len(tw.Surfaces) {
		return 0, false
	}
	s := &tw.Surfaces[surfaceID]
	if x < s.MinX-traversalBaryEpsilon || x > s.MaxX+traversalBaryEpsilon ||
		z < s.MinZ-traversalBaryEpsilon || z > s.MaxZ+traversalBaryEpsilon {
		return 0, false
	}
	k := gridKey{
		X: int(math.Floor(x / s.cellSize)),
		Z: int(math.Floor(z / s.cellSize)),
	}
	for _, triIdx := range s.grid[k] {
		if y, ok := s.Triangles[triIdx].sampleY(x, z); ok {
			return y, true
		}
	}
	return 0, false
}

// ResolvePoint finds the walkable surface containing (x, z). When preferY is non-nil,
// selects the matching surface minimizing |y - *preferY| within maxYDelta.
func (tw *TraversalWorld) ResolvePoint(x, z float64, preferY *float64, maxYDelta float64) (int, float64, bool) {
	if tw == nil {
		return -1, 0, false
	}
	bestID := -1
	bestY := 0.0
	bestScore := math.Inf(1)

	for i := range tw.Surfaces {
		y, ok := tw.SampleSurface(i, x, z)
		if !ok {
			continue
		}
		if preferY != nil {
			dy := math.Abs(y - *preferY)
			if maxYDelta > 0 && dy > maxYDelta {
				continue
			}
			if dy < bestScore {
				bestScore = dy
				bestID = i
				bestY = y
			}
		} else {
			// Without vertical context, pick the highest walkable deck at (x, z).
			if bestID == -1 || y > bestY {
				bestID = i
				bestY = y
			}
		}
	}
	return bestID, bestY, bestID != -1
}

// SegmentOnSurface returns true iff every <= 0.25m sample along (ax, az) -> (bx, bz)
// stays inside surfaceID.
func (tw *TraversalWorld) SegmentOnSurface(surfaceID int, ax, az, bx, bz float64) bool {
	dist := math.Hypot(bx-ax, bz-az)
	steps := int(math.Ceil(dist / 0.25))
	if steps < 1 {
		steps = 1
	}
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		x := ax + (bx-ax)*t
		z := az + (bz-az)*t
		if _, ok := tw.SampleSurface(surfaceID, x, z); !ok {
			return false
		}
	}
	return true
}
