package spatial

import (
	"container/heap"
	"math"
)

const (
	NavCellSize        = 0.5
	DefaultActorRadius = 0.35
	DefaultActorHeight = 1.8
	DefaultSnapRadius  = 3.0
	seamSampleStep     = 0.25
	seamLinkMaxDist    = 0.75
	maxMoveSubstep     = 0.25
)

type Waypoint struct {
	Pos       Vec3 `json:"pos"`
	SurfaceID int  `json:"surface_id"`
}

type NavNode struct {
	SurfaceID int
	GX        int
	GZ        int
}

type seamLink struct {
	To     NavNode
	Portal Vec3
}

type surfaceGrid struct {
	SurfaceID int
	OriginX   float64
	OriginZ   float64
	MinX      float64
	MaxX      float64
	MinZ      float64
	MaxZ      float64
	Cols      int
	Rows      int
	Walkable  []bool
	Y         []float32
	SeamLinks map[int][]seamLink
}

func (g *surfaceGrid) idx(gx, gz int) int {
	return gz*g.Cols + gx
}

func (g *surfaceGrid) inBounds(gx, gz int) bool {
	return gx >= 0 && gx < g.Cols && gz >= 0 && gz < g.Rows
}

func (g *surfaceGrid) cellCenter(gx, gz int) (float64, float64) {
	return g.OriginX + (float64(gx)+0.5)*NavCellSize, g.OriginZ + (float64(gz)+0.5)*NavCellSize
}

func (g *surfaceGrid) cellPos(gx, gz int) Vec3 {
	cx, cz := g.cellCenter(gx, gz)
	return Vec3{X: cx, Y: float64(g.Y[g.idx(gx, gz)]), Z: cz}
}

func (g *surfaceGrid) nearestWalkable(x, z, maxRadius float64) (int, int, float64, bool) {
	gxMin := int(math.Floor((x - maxRadius - g.OriginX) / NavCellSize))
	gxMax := int(math.Floor((x + maxRadius - g.OriginX) / NavCellSize))
	gzMin := int(math.Floor((z - maxRadius - g.OriginZ) / NavCellSize))
	gzMax := int(math.Floor((z + maxRadius - g.OriginZ) / NavCellSize))
	if gxMin < 0 {
		gxMin = 0
	}
	if gzMin < 0 {
		gzMin = 0
	}
	if gxMax >= g.Cols {
		gxMax = g.Cols - 1
	}
	if gzMax >= g.Rows {
		gzMax = g.Rows - 1
	}

	bestGX, bestGZ := -1, -1
	bestDistSq := maxRadius * maxRadius
	for gz := gzMin; gz <= gzMax; gz++ {
		for gx := gxMin; gx <= gxMax; gx++ {
			if !g.Walkable[g.idx(gx, gz)] {
				continue
			}
			cx, cz := g.cellCenter(gx, gz)
			dx := cx - x
			dz := cz - z
			dSq := dx*dx + dz*dz
			if dSq <= bestDistSq {
				bestDistSq = dSq
				bestGX = gx
				bestGZ = gz
			}
		}
	}
	if bestGX == -1 {
		return -1, -1, 0, false
	}
	return bestGX, bestGZ, math.Sqrt(bestDistSq), true
}

type NavGrid struct {
	Traversal *TraversalWorld
	Collision *CollisionWorld
	Grids     []surfaceGrid
	LinkCount int
}

func BuildNavGrid(trv *TraversalWorld, col *CollisionWorld) *NavGrid {
	if trv == nil || len(trv.Surfaces) == 0 {
		return nil
	}

	ng := &NavGrid{
		Traversal: trv,
		Collision: col,
		Grids:     make([]surfaceGrid, len(trv.Surfaces)),
	}

	for i := range trv.Surfaces {
		s := &trv.Surfaces[i]
		ox := math.Floor(s.MinX/NavCellSize) * NavCellSize
		oz := math.Floor(s.MinZ/NavCellSize) * NavCellSize
		cols := int(math.Ceil((s.MaxX - ox) / NavCellSize))
		rows := int(math.Ceil((s.MaxZ - oz) / NavCellSize))
		if cols < 1 {
			cols = 1
		}
		if rows < 1 {
			rows = 1
		}
		total := cols * rows
		g := surfaceGrid{
			SurfaceID: s.ID,
			OriginX:   ox,
			OriginZ:   oz,
			MinX:      s.MinX,
			MaxX:      s.MaxX,
			MinZ:      s.MinZ,
			MaxZ:      s.MaxZ,
			Cols:      cols,
			Rows:      rows,
			Walkable:  make([]bool, total),
			Y:         make([]float32, total),
			SeamLinks: make(map[int][]seamLink),
		}

		for gz := 0; gz < rows; gz++ {
			for gx := 0; gx < cols; gx++ {
				cx, cz := g.cellCenter(gx, gz)
				cy, ok := trv.SampleSurface(s.ID, cx, cz)
				if !ok {
					continue
				}
				if col != nil {
					if blocked, _ := col.CheckCylinder(Vec3{X: cx, Y: cy, Z: cz}, DefaultActorRadius, DefaultActorHeight); blocked {
						continue
					}
				}
				idx := g.idx(gx, gz)
				g.Walkable[idx] = true
				g.Y[idx] = float32(cy)
			}
		}
		ng.Grids[i] = g
	}

	type edgeKey struct {
		from NavNode
		to   NavNode
	}
	seenLinks := make(map[edgeKey]bool)

	addLink := func(a, b NavNode, portal Vec3) {
		k := edgeKey{from: a, to: b}
		if seenLinks[k] {
			return
		}
		seenLinks[k] = true
		ga := &ng.Grids[a.SurfaceID]
		idx := ga.idx(a.GX, a.GZ)
		ga.SeamLinks[idx] = append(ga.SeamLinks[idx], seamLink{To: b, Portal: portal})
		ng.LinkCount++
	}

	// Link walkable cells strictly across explicit shared-vertex seams.
	for _, sm := range trv.Seams {
		dist := math.Hypot(sm.P1.X-sm.P0.X, sm.P1.Z-sm.P0.Z)
		steps := int(math.Ceil(dist / seamSampleStep))
		if steps < 1 {
			steps = 1
		}
		gA := &ng.Grids[sm.SurfaceA]
		gB := &ng.Grids[sm.SurfaceB]
		for i := 0; i <= steps; i++ {
			t := float64(i) / float64(steps)
			px := sm.P0.X + (sm.P1.X-sm.P0.X)*t
			py := sm.P0.Y + (sm.P1.Y-sm.P0.Y)*t
			pz := sm.P0.Z + (sm.P1.Z-sm.P0.Z)*t

			ax, az, _, okA := gA.nearestWalkable(px, pz, seamLinkMaxDist)
			bx, bz, _, okB := gB.nearestWalkable(px, pz, seamLinkMaxDist)
			if !okA || !okB {
				continue
			}
			nodeA := NavNode{SurfaceID: sm.SurfaceA, GX: ax, GZ: az}
			nodeB := NavNode{SurfaceID: sm.SurfaceB, GX: bx, GZ: bz}
			portal := Vec3{X: px, Y: py, Z: pz}
			if col != nil {
				posA := gA.cellPos(ax, az)
				posB := gB.cellPos(bx, bz)
				portalClear := func(p Vec3) bool {
					return !blockedAt(col, p) &&
						col.SegmentClear(posA, p, DefaultActorRadius, DefaultActorHeight) &&
						col.SegmentClear(p, posB, DefaultActorRadius, DefaultActorHeight)
				}
				if !portalClear(portal) {
					// Use midpoint between the two clear walkable cells when the exact seam vertex or corner segment touches a wall.
					mid := Vec3{X: (posA.X + posB.X) * 0.5, Y: py, Z: (posA.Z + posB.Z) * 0.5}
					if !portalClear(mid) {
						continue
					}
					portal = mid
				}
			}
			addLink(nodeA, nodeB, portal)
			addLink(nodeB, nodeA, portal)
		}
	}

	return ng
}

func blockedAt(col *CollisionWorld, p Vec3) bool {
	blocked, _ := col.CheckCylinder(p, DefaultActorRadius, DefaultActorHeight)
	return blocked
}

func (ng *NavGrid) CellWalkable(surfaceID, gx, gz int) bool {
	if ng == nil || surfaceID < 0 || surfaceID >= len(ng.Grids) {
		return false
	}
	g := &ng.Grids[surfaceID]
	if !g.inBounds(gx, gz) {
		return false
	}
	return g.Walkable[g.idx(gx, gz)]
}

func (ng *NavGrid) CellPos(surfaceID, gx, gz int) Vec3 {
	return ng.Grids[surfaceID].cellPos(gx, gz)
}

func (ng *NavGrid) NearestWalkableOnSurface(surfaceID int, x, z, maxRadius float64) (int, int, float64, bool) {
	if ng == nil || surfaceID < 0 || surfaceID >= len(ng.Grids) {
		return -1, -1, 0, false
	}
	return ng.Grids[surfaceID].nearestWalkable(x, z, maxRadius)
}

func (ng *NavGrid) WalkableCellCount(surfaceID int) int {
	if ng == nil || surfaceID < 0 || surfaceID >= len(ng.Grids) {
		return 0
	}
	count := 0
	for _, w := range ng.Grids[surfaceID].Walkable {
		if w {
			count++
		}
	}
	return count
}

func (ng *NavGrid) FindNearestWalkable(x, z float64, preferY *float64, maxRadius float64) (NavNode, Vec3, bool) {
	if ng == nil {
		return NavNode{}, Vec3{}, false
	}
	var bestNode NavNode
	var bestPos Vec3
	bestScore := math.Inf(1)

	for i := range ng.Grids {
		g := &ng.Grids[i]
		if x < g.MinX-maxRadius || x > g.MaxX+maxRadius || z < g.MinZ-maxRadius || z > g.MaxZ+maxRadius {
			continue
		}
		gx, gz, distXZ, ok := g.nearestWalkable(x, z, maxRadius)
		if !ok {
			continue
		}
		pos := g.cellPos(gx, gz)
		score := distXZ
		if preferY != nil {
			score += 2.0 * math.Abs(pos.Y-*preferY)
		}
		if score < bestScore {
			bestScore = score
			bestNode = NavNode{SurfaceID: g.SurfaceID, GX: gx, GZ: gz}
			bestPos = pos
		}
	}

	if math.IsInf(bestScore, 1) {
		return NavNode{}, Vec3{}, false
	}
	return bestNode, bestPos, true
}

func (ng *NavGrid) nodePos(n NavNode) Vec3 {
	return ng.Grids[n.SurfaceID].cellPos(n.GX, n.GZ)
}

type astarItem struct {
	node  NavNode
	f     float64
	index int
}

type astarHeap []astarItem

func (h astarHeap) Len() int           { return len(h) }
func (h astarHeap) Less(i, j int) bool { return h[i].f < h[j].f }
func (h astarHeap) Swap(i, j int) {
	h[i], h[j] = h[j], h[i]
	h[i].index = i
	h[j].index = j
}
func (h *astarHeap) Push(x any) {
	it := x.(astarItem)
	it.index = len(*h)
	*h = append(*h, it)
}
func (h *astarHeap) Pop() any {
	old := *h
	n := len(old)
	it := old[n-1]
	*h = old[:n-1]
	return it
}

var cardinalDirs = [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}}
var diagDirs = [][2]int{{1, 1}, {1, -1}, {-1, 1}, {-1, -1}}

func (ng *NavGrid) FindPath(startPos Vec3, startSurfaceID int, goalX, goalZ float64, goalPreferY *float64) ([]Waypoint, error) {
	if ng == nil {
		return nil, ErrCannotMove
	}

	var startNode NavNode
	var okStart bool
	if startSurfaceID >= 0 && startSurfaceID < len(ng.Grids) {
		if gx, gz, _, ok := ng.Grids[startSurfaceID].nearestWalkable(startPos.X, startPos.Z, 1.5); ok {
			startNode = NavNode{SurfaceID: startSurfaceID, GX: gx, GZ: gz}
			okStart = true
		}
	}
	if !okStart {
		sy := startPos.Y
		startNode, _, okStart = ng.FindNearestWalkable(startPos.X, startPos.Z, &sy, 1.5)
	}
	if !okStart {
		return nil, ErrCannotMove
	}

	goalNode, goalCellPos, okGoal := ng.FindNearestWalkable(goalX, goalZ, goalPreferY, DefaultSnapRadius)
	if !okGoal {
		return nil, ErrCannotMove
	}

	exactGoal := goalCellPos
	if exactY, ok := ng.Traversal.SampleSurface(goalNode.SurfaceID, goalX, goalZ); ok {
		cand := Vec3{X: goalX, Y: exactY, Z: goalZ}
		if ng.Collision == nil {
			exactGoal = cand
		} else if blocked, _ := ng.Collision.CheckCylinder(cand, DefaultActorRadius, DefaultActorHeight); !blocked {
			exactGoal = cand
		}
	}

	// Fast path: direct clear segment on the same surface.
	if startNode.SurfaceID == goalNode.SurfaceID &&
		ng.Traversal.SegmentOnSurface(startNode.SurfaceID, startPos.X, startPos.Z, exactGoal.X, exactGoal.Z) &&
		(ng.Collision == nil || ng.Collision.SegmentClear(startPos, exactGoal, DefaultActorRadius, DefaultActorHeight)) {
		return []Waypoint{{Pos: exactGoal, SurfaceID: goalNode.SurfaceID}}, nil
	}

	if startNode == goalNode {
		return []Waypoint{{Pos: exactGoal, SurfaceID: goalNode.SurfaceID}}, nil
	}

	type prevInfo struct {
		node   NavNode
		portal Vec3
		hasP   bool
	}

	gScore := map[NavNode]float64{startNode: 0}
	cameFrom := make(map[NavNode]prevInfo)
	closed := make(map[NavNode]bool)

	open := &astarHeap{{node: startNode, f: ng.nodePos(startNode).DistanceTo(goalCellPos)}}
	heap.Init(open)

	found := false
	for open.Len() > 0 {
		cur := heap.Pop(open).(astarItem).node
		if closed[cur] {
			continue
		}
		if cur == goalNode {
			found = true
			break
		}
		closed[cur] = true
		curPos := ng.nodePos(cur)
		curG := gScore[cur]
		g := &ng.Grids[cur.SurfaceID]

		relax := func(next NavNode, portal Vec3, hasP bool) {
			if closed[next] {
				return
			}
			nextPos := ng.nodePos(next)
			tentative := curG + curPos.DistanceTo(nextPos)
			if prev, exists := gScore[next]; !exists || tentative < prev {
				gScore[next] = tentative
				cameFrom[next] = prevInfo{node: cur, portal: portal, hasP: hasP}
				f := tentative + nextPos.DistanceTo(goalCellPos)
				heap.Push(open, astarItem{node: next, f: f})
			}
		}

		for _, d := range cardinalDirs {
			nx, nz := cur.GX+d[0], cur.GZ+d[1]
			if g.inBounds(nx, nz) && g.Walkable[g.idx(nx, nz)] {
				relax(NavNode{SurfaceID: cur.SurfaceID, GX: nx, GZ: nz}, Vec3{}, false)
			}
		}
		for _, d := range diagDirs {
			nx, nz := cur.GX+d[0], cur.GZ+d[1]
			if !g.inBounds(nx, nz) || !g.Walkable[g.idx(nx, nz)] {
				continue
			}
			// Prevent diagonal corner-cutting through blocked cardinal neighbors.
			if !g.Walkable[g.idx(cur.GX+d[0], cur.GZ)] || !g.Walkable[g.idx(cur.GX, cur.GZ+d[1])] {
				continue
			}
			relax(NavNode{SurfaceID: cur.SurfaceID, GX: nx, GZ: nz}, Vec3{}, false)
		}
		for _, link := range g.SeamLinks[g.idx(cur.GX, cur.GZ)] {
			relax(link.To, link.Portal, true)
		}
	}

	if !found {
		return nil, ErrCannotMove
	}

	// Reconstruct raw waypoints including explicit seam portal crossings.
	var rev []Waypoint
	cur := goalNode
	for {
		rev = append(rev, Waypoint{Pos: ng.nodePos(cur), SurfaceID: cur.SurfaceID})
		if cur == startNode {
			break
		}
		p := cameFrom[cur]
		if p.hasP {
			// Insert exact seam crossing point tagged with the destination surface so Y/surface match cleanly.
			rev = append(rev, Waypoint{Pos: p.portal, SurfaceID: cur.SurfaceID})
		}
		cur = p.node
	}

	raw := make([]Waypoint, 0, len(rev))
	for i := len(rev) - 1; i >= 0; i-- {
		raw = append(raw, rev[i])
	}
	// Replace trailing cell center with the exact validated goal point.
	if len(raw) > 0 {
		raw[len(raw)-1].Pos = exactGoal
	}
	if len(raw) <= 1 {
		return raw, nil
	}

	// String-pull within each contiguous same-surface run while preserving seam crossings.
	smoothed := make([]Waypoint, 0, len(raw))
	anchor := Waypoint{Pos: startPos, SurfaceID: raw[0].SurfaceID}
	i := 1
	for i < len(raw) {
		surf := raw[i].SurfaceID
		if surf != anchor.SurfaceID {
			smoothed = append(smoothed, raw[i])
			anchor = raw[i]
			i++
			continue
		}
		// Find farthest index j in same surface directly reachable from anchor.
		furthest := i
		for j := i + 1; j < len(raw) && raw[j].SurfaceID == surf; j++ {
			if ng.Traversal.SegmentOnSurface(surf, anchor.Pos.X, anchor.Pos.Z, raw[j].Pos.X, raw[j].Pos.Z) &&
				(ng.Collision == nil || ng.Collision.SegmentClear(anchor.Pos, raw[j].Pos, DefaultActorRadius, DefaultActorHeight)) {
				furthest = j
			} else {
				break
			}
		}
		smoothed = append(smoothed, raw[furthest])
		anchor = raw[furthest]
		i = furthest + 1
	}

	if len(smoothed) == 0 {
		return []Waypoint{{Pos: exactGoal, SurfaceID: goalNode.SurfaceID}}, nil
	}
	return smoothed, nil
}
