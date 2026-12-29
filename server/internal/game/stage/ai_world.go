package stage

import (
	"fmt"
	"github.com/LCmaster/freelands/server/internal/game/ecs"
	"github.com/LCmaster/freelands/server/internal/game/spatial"
	"math"
	"math/rand/v2"
	"sort"
	"strings"
	"time"
)

const (
	MaxAISnapHorizontal    = 1.0
	MaxAISnapVerticalPref  = 2.0
	DefaultPOIDwellMin     = 4 * time.Second
	DefaultPOIDwellMax     = 10 * time.Second
	DefaultScatterRadius   = 1.2
	MinPOISlotSpacing      = 0.85
	PatrolModeLoop         = "loop"
	PatrolModePingPong     = "ping_pong"
	slotWalkableMatchDist  = 0.35
	randomWalkableAttempts = 16
)

type PointOfInterestDef struct {
	Position      spatial.Vec3 `json:"position"`
	FacingYaw     *float64     `json:"facing_yaw,omitempty"`
	Tags          []string     `json:"tags,omitempty"`
	Capacity      int          `json:"capacity,omitempty"`
	ScatterRadius float64      `json:"scatter_radius,omitempty"`
	DwellMin      Duration     `json:"dwell_min,omitempty"`
	DwellMax      Duration     `json:"dwell_max,omitempty"`
}

type PatrolStopDef struct {
	POIID     string        `json:"poi_id,omitempty"`
	Position  *spatial.Vec3 `json:"position,omitempty"`
	FacingYaw *float64      `json:"facing_yaw,omitempty"`
	DwellMin  Duration      `json:"dwell_min,omitempty"`
	DwellMax  Duration      `json:"dwell_max,omitempty"`
}

type PatrolRouteDef struct {
	Mode  string          `json:"mode,omitempty"`
	Stops []PatrolStopDef `json:"stops"`
}

type PointOfInterest struct {
	ID            string
	Position      spatial.Vec3
	SurfaceID     int
	FacingYaw     *float64
	Tags          []string
	Capacity      int
	ScatterRadius float64
	DwellMin      time.Duration
	DwellMax      time.Duration
	Slots         []spatial.Vec3
	Occupants     map[ecs.EntityID]int
}

type PatrolStop struct {
	POIID     string
	Position  spatial.Vec3
	SurfaceID int
	FacingYaw *float64
	DwellMin  time.Duration
	DwellMax  time.Duration
}

type PatrolRoute struct {
	ID    string
	Mode  string
	Stops []PatrolStop
}

type AIWorld struct {
	POIs      map[string]*PointOfInterest
	POIsByTag map[string][]*PointOfInterest
	Routes    map[string]*PatrolRoute
}

func cloneFloat64Ptr(v *float64) *float64 {
	if v == nil {
		return nil
	}
	c := *v
	return &c
}

func isFiniteFloat(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func isValidVec3(v spatial.Vec3) bool {
	return isFiniteFloat(v.X) && isFiniteFloat(v.Y) && isFiniteFloat(v.Z)
}

func snapToWalkable(label string, pos spatial.Vec3, nav *spatial.NavGrid, bounds spatial.Bounds) (spatial.Vec3, int, error) {
	if !isValidVec3(pos) {
		return spatial.Vec3{}, -1, fmt.Errorf("%s position contains NaN or Inf: %+v", label, pos)
	}
	if nav == nil {
		if bounds.IsValid() && !bounds.Contains(pos) {
			return spatial.Vec3{}, -1, fmt.Errorf("%s position (%.2f, %.2f, %.2f) is outside stage bounds", label, pos.X, pos.Y, pos.Z)
		}
		return pos, -1, nil
	}

	// First prefer cells within horizontal tolerance and close elevation (<= 2.0m).
	bestNode := spatial.NavNode{SurfaceID: -1}
	bestPos := spatial.Vec3{}
	bestFound := false
	bestDistXZ := math.Inf(1)
	bestDistY := math.Inf(1)

	tryPick := func(requireYBand bool) {
		for i := range nav.Grids {
			g := &nav.Grids[i]
			if pos.X < g.MinX-MaxAISnapHorizontal || pos.X > g.MaxX+MaxAISnapHorizontal ||
				pos.Z < g.MinZ-MaxAISnapHorizontal || pos.Z > g.MaxZ+MaxAISnapHorizontal {
				continue
			}
			gxMin := int(math.Floor((pos.X - MaxAISnapHorizontal - g.OriginX) / spatial.NavCellSize))
			gxMax := int(math.Floor((pos.X + MaxAISnapHorizontal - g.OriginX) / spatial.NavCellSize))
			gzMin := int(math.Floor((pos.Z - MaxAISnapHorizontal - g.OriginZ) / spatial.NavCellSize))
			gzMax := int(math.Floor((pos.Z + MaxAISnapHorizontal - g.OriginZ) / spatial.NavCellSize))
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
			for gz := gzMin; gz <= gzMax; gz++ {
				for gx := gxMin; gx <= gxMax; gx++ {
					if !nav.CellWalkable(g.SurfaceID, gx, gz) {
						continue
					}
					cp := nav.CellPos(g.SurfaceID, gx, gz)
					dxz := math.Hypot(cp.X-pos.X, cp.Z-pos.Z)
					if dxz > MaxAISnapHorizontal {
						continue
					}
					dy := math.Abs(cp.Y - pos.Y)
					if requireYBand && dy > MaxAISnapVerticalPref {
						continue
					}
					score := dxz + 2.0*dy
					bestScore := bestDistXZ + 2.0*bestDistY
					if !bestFound || score < bestScore {
						bestFound = true
						bestNode = spatial.NavNode{SurfaceID: g.SurfaceID, GX: gx, GZ: gz}
						bestPos = cp
						bestDistXZ = dxz
						bestDistY = dy
					}
				}
			}
		}
	}

	tryPick(true)
	if !bestFound {
		tryPick(false)
	}
	if !bestFound {
		return spatial.Vec3{}, -1, fmt.Errorf("%s position (%.2f, %.2f, %.2f) has no walkable collider-clear cell within %.2fm", label, pos.X, pos.Y, pos.Z, MaxAISnapHorizontal)
	}
	return bestPos, bestNode.SurfaceID, nil
}

func computePOISlots(center spatial.Vec3, surfaceID, capacity int, scatterRadius float64, nav *spatial.NavGrid, bounds spatial.Bounds) []spatial.Vec3 {
	slots := []spatial.Vec3{center}
	if capacity <= 1 {
		return slots
	}
	if scatterRadius <= 0 {
		scatterRadius = DefaultScatterRadius
	}

	radii := []float64{scatterRadius, scatterRadius * 0.75, scatterRadius * 1.25}
	anglesCount := []int{8, 12, 12}

	for ri, rad := range radii {
		if len(slots) >= capacity {
			break
		}
		n := anglesCount[ri]
		for ai := 0; ai < n && len(slots) < capacity; ai++ {
			angle := (2 * math.Pi * float64(ai)) / float64(n)
			cx := center.X + math.Cos(angle)*rad
			cz := center.Z + math.Sin(angle)*rad
			cand := spatial.Vec3{X: cx, Y: center.Y, Z: cz}

			var valid spatial.Vec3
			if nav == nil {
				if bounds.IsValid() && !bounds.Contains(cand) {
					continue
				}
				valid = cand
			} else {
				if surfaceID < 0 || surfaceID >= len(nav.Grids) {
					continue
				}
				gx, gz, dist, ok := nav.NearestWalkableOnSurface(surfaceID, cx, cz, slotWalkableMatchDist)
				if !ok || dist > slotWalkableMatchDist {
					continue
				}
				valid = nav.CellPos(surfaceID, gx, gz)
				if math.Abs(valid.Y-center.Y) > MaxAISnapVerticalPref {
					continue
				}
			}

			tooClose := false
			for _, existing := range slots {
				if math.Hypot(valid.X-existing.X, valid.Z-existing.Z) < MinPOISlotSpacing {
					tooClose = true
					break
				}
			}
			if !tooClose {
				slots = append(slots, valid)
			}
		}
	}

	return slots
}

func BuildAIWorld(poiDefs map[string]PointOfInterestDef, routeDefs map[string]PatrolRouteDef, nav *spatial.NavGrid, bounds spatial.Bounds) (*AIWorld, error) {
	world := &AIWorld{
		POIs:      make(map[string]*PointOfInterest, len(poiDefs)),
		POIsByTag: make(map[string][]*PointOfInterest),
		Routes:    make(map[string]*PatrolRoute, len(routeDefs)),
	}

	poiIDs := make([]string, 0, len(poiDefs))
	for id := range poiDefs {
		poiIDs = append(poiIDs, id)
	}
	sort.Strings(poiIDs)

	for _, id := range poiIDs {
		def := poiDefs[id]
		if strings.TrimSpace(id) == "" {
			return nil, fmt.Errorf("point_of_interest id cannot be empty")
		}
		if def.Capacity < 0 {
			return nil, fmt.Errorf("point_of_interest %q capacity cannot be negative (got %d)", id, def.Capacity)
		}
		capacity := def.Capacity
		if capacity == 0 {
			capacity = 1
		}
		if def.ScatterRadius < 0 || !isFiniteFloat(def.ScatterRadius) {
			return nil, fmt.Errorf("point_of_interest %q scatter_radius must be >= 0 (got %v)", id, def.ScatterRadius)
		}
		scatter := def.ScatterRadius
		if capacity > 1 && scatter == 0 {
			scatter = DefaultScatterRadius
		}
		dwellMin := time.Duration(def.DwellMin)
		dwellMax := time.Duration(def.DwellMax)
		if dwellMin < 0 || dwellMax < 0 {
			return nil, fmt.Errorf("point_of_interest %q dwell durations cannot be negative", id)
		}
		if dwellMin == 0 && dwellMax == 0 {
			dwellMin = DefaultPOIDwellMin
			dwellMax = DefaultPOIDwellMax
		} else if dwellMax == 0 {
			dwellMax = dwellMin
		}
		if dwellMax < dwellMin {
			return nil, fmt.Errorf("point_of_interest %q dwell_max (%s) cannot be less than dwell_min (%s)", id, dwellMax, dwellMin)
		}
		if def.FacingYaw != nil && !isFiniteFloat(*def.FacingYaw) {
			return nil, fmt.Errorf("point_of_interest %q facing_yaw must be finite", id)
		}

		snapped, surfaceID, err := snapToWalkable(fmt.Sprintf("point_of_interest %q", id), def.Position, nav, bounds)
		if err != nil {
			return nil, err
		}

		seenTags := make(map[string]struct{}, len(def.Tags))
		tags := make([]string, 0, len(def.Tags))
		for _, tag := range def.Tags {
			tag = strings.TrimSpace(tag)
			if tag == "" {
				continue
			}
			if _, dup := seenTags[tag]; dup {
				continue
			}
			seenTags[tag] = struct{}{}
			tags = append(tags, tag)
		}

		slots := computePOISlots(snapped, surfaceID, capacity, scatter, nav, bounds)
		poi := &PointOfInterest{
			ID:            id,
			Position:      snapped,
			SurfaceID:     surfaceID,
			FacingYaw:     cloneFloat64Ptr(def.FacingYaw),
			Tags:          tags,
			Capacity:      capacity,
			ScatterRadius: scatter,
			DwellMin:      dwellMin,
			DwellMax:      dwellMax,
			Slots:         slots,
			Occupants:     make(map[ecs.EntityID]int, capacity),
		}
		world.POIs[id] = poi
		for _, tag := range tags {
			world.POIsByTag[tag] = append(world.POIsByTag[tag], poi)
		}
	}

	routeIDs := make([]string, 0, len(routeDefs))
	for id := range routeDefs {
		routeIDs = append(routeIDs, id)
	}
	sort.Strings(routeIDs)

	for _, id := range routeIDs {
		def := routeDefs[id]
		if strings.TrimSpace(id) == "" {
			return nil, fmt.Errorf("patrol_route id cannot be empty")
		}
		mode := def.Mode
		if mode == "" {
			mode = PatrolModeLoop
		}
		if mode != PatrolModeLoop && mode != PatrolModePingPong {
			return nil, fmt.Errorf("patrol_route %q has invalid mode %q", id, mode)
		}
		if len(def.Stops) < 2 {
			return nil, fmt.Errorf("patrol_route %q must have at least 2 stops (got %d)", id, len(def.Stops))
		}

		stops := make([]PatrolStop, 0, len(def.Stops))
		for i, stopDef := range def.Stops {
			stopLabel := fmt.Sprintf("patrol_route %q stop[%d]", id, i)
			dwellMin := time.Duration(stopDef.DwellMin)
			dwellMax := time.Duration(stopDef.DwellMax)
			if dwellMin < 0 || dwellMax < 0 {
				return nil, fmt.Errorf("%s dwell durations cannot be negative", stopLabel)
			}
			if dwellMax > 0 && dwellMax < dwellMin {
				return nil, fmt.Errorf("%s dwell_max (%s) cannot be less than dwell_min (%s)", stopLabel, dwellMax, dwellMin)
			}
			if stopDef.FacingYaw != nil && !isFiniteFloat(*stopDef.FacingYaw) {
				return nil, fmt.Errorf("%s facing_yaw must be finite", stopLabel)
			}

			var stop PatrolStop
			if stopDef.POIID != "" {
				poi, ok := world.POIs[stopDef.POIID]
				if !ok {
					return nil, fmt.Errorf("%s references unknown poi_id %q", stopLabel, stopDef.POIID)
				}
				stop = PatrolStop{
					POIID:     stopDef.POIID,
					Position:  poi.Position,
					SurfaceID: poi.SurfaceID,
					FacingYaw: cloneFloat64Ptr(stopDef.FacingYaw),
					DwellMin:  dwellMin,
					DwellMax:  dwellMax,
				}
				if stop.FacingYaw == nil {
					stop.FacingYaw = cloneFloat64Ptr(poi.FacingYaw)
				}
				if stop.DwellMin == 0 && stop.DwellMax == 0 {
					stop.DwellMin = poi.DwellMin
					stop.DwellMax = poi.DwellMax
				} else if stop.DwellMax == 0 {
					stop.DwellMax = stop.DwellMin
				}
			} else if stopDef.Position != nil {
				snapped, surfaceID, err := snapToWalkable(stopLabel, *stopDef.Position, nav, bounds)
				if err != nil {
					return nil, err
				}
				if dwellMin == 0 && dwellMax == 0 {
					dwellMin = DefaultPOIDwellMin
					dwellMax = DefaultPOIDwellMax
				} else if dwellMax == 0 {
					dwellMax = dwellMin
				}
				stop = PatrolStop{
					Position:  snapped,
					SurfaceID: surfaceID,
					FacingYaw: cloneFloat64Ptr(stopDef.FacingYaw),
					DwellMin:  dwellMin,
					DwellMax:  dwellMax,
				}
			} else {
				return nil, fmt.Errorf("%s must specify either poi_id or position", stopLabel)
			}
			stops = append(stops, stop)
		}

		world.Routes[id] = &PatrolRoute{
			ID:    id,
			Mode:  mode,
			Stops: stops,
		}
	}

	return world, nil
}

func (w *AIWorld) ReservePOI(poiID string, entityID ecs.EntityID) (spatial.Vec3, int, bool) {
	if w == nil || poiID == "" {
		return spatial.Vec3{}, -1, false
	}
	poi, ok := w.POIs[poiID]
	if !ok {
		return spatial.Vec3{}, -1, false
	}
	if poi.Occupants == nil {
		poi.Occupants = make(map[ecs.EntityID]int, poi.Capacity)
	}
	if existingIdx, already := poi.Occupants[entityID]; already {
		return poi.Slots[existingIdx%len(poi.Slots)], existingIdx, true
	}
	if len(poi.Occupants) >= poi.Capacity {
		return spatial.Vec3{}, -1, false
	}
	used := make(map[int]bool, len(poi.Occupants))
	for _, idx := range poi.Occupants {
		used[idx] = true
	}
	slotIdx := 0
	for i := 0; i < len(poi.Slots); i++ {
		if !used[i] {
			slotIdx = i
			break
		}
	}
	poi.Occupants[entityID] = slotIdx
	return poi.Slots[slotIdx], slotIdx, true
}

func (w *AIWorld) ReleasePOI(poiID string, entityID ecs.EntityID) {
	if w == nil || poiID == "" {
		return
	}
	poi, ok := w.POIs[poiID]
	if !ok || poi.Occupants == nil {
		return
	}
	delete(poi.Occupants, entityID)
}

func (w *AIWorld) ReleaseAllPOIs(entityID ecs.EntityID) {
	if w == nil {
		return
	}
	for _, poi := range w.POIs {
		if poi.Occupants != nil {
			delete(poi.Occupants, entityID)
		}
	}
}

func (w *AIWorld) POIsMatchingTags(tags []string) []*PointOfInterest {
	if w == nil || len(w.POIs) == 0 {
		return nil
	}
	if len(tags) == 0 {
		out := make([]*PointOfInterest, 0, len(w.POIs))
		for _, poi := range w.POIs {
			out = append(out, poi)
		}
		sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
		return out
	}
	seen := make(map[string]struct{})
	out := make([]*PointOfInterest, 0)
	for _, tag := range tags {
		for _, poi := range w.POIsByTag[tag] {
			if _, dup := seen[poi.ID]; dup {
				continue
			}
			seen[poi.ID] = struct{}{}
			out = append(out, poi)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func (w *AIWorld) RandomWalkableNear(nav *spatial.NavGrid, bounds spatial.Bounds, center spatial.Vec3, surfaceID int, radius float64, rng *rand.Rand) (spatial.Vec3, bool) {
	if radius <= 0 || !isValidVec3(center) {
		return spatial.Vec3{}, false
	}
	randFloat := rand.Float64
	if rng != nil {
		randFloat = rng.Float64
	}
	minR := math.Min(1.0, radius*0.3)

	for i := 0; i < randomWalkableAttempts; i++ {
		angle := randFloat() * 2 * math.Pi
		dist := minR + randFloat()*(radius-minR)
		cand := spatial.Vec3{
			X: center.X + math.Cos(angle)*dist,
			Y: center.Y,
			Z: center.Z + math.Sin(angle)*dist,
		}
		if nav == nil {
			if bounds.IsValid() && !bounds.Contains(cand) {
				continue
			}
			return cand, true
		}
		if surfaceID >= 0 && surfaceID < len(nav.Grids) {
			gx, gz, snapDist, ok := nav.NearestWalkableOnSurface(surfaceID, cand.X, cand.Z, slotWalkableMatchDist)
			if ok && snapDist <= slotWalkableMatchDist {
				cp := nav.CellPos(surfaceID, gx, gz)
				if math.Abs(cp.Y-center.Y) <= MaxAISnapVerticalPref {
					return cp, true
				}
			}
			continue
		}
		preferY := center.Y
		_, cp, ok := nav.FindNearestWalkable(cand.X, cand.Z, &preferY, slotWalkableMatchDist)
		if ok && math.Abs(cp.Y-center.Y) <= MaxAISnapVerticalPref {
			return cp, true
		}
	}
	return spatial.Vec3{}, false
}

func validateNPCRoutines(s *Stage) error {
	if s == nil || s.ECS == nil {
		return nil
	}
	q := ecs.NewQuery(ecs.Comp[NPCRoutineComponent]())
	for eid := range q.Iter(s.ECS) {
		rc, _ := ecs.Get[NPCRoutineComponent](s.ECS, eid)
		switch rc.Mode {
		case NPCRoutinePatrol:
			if s.AI == nil {
				return fmt.Errorf("entity %s npc_routine mode %q requires patrol_routes", eid, rc.Mode)
			}
			if _, ok := s.AI.Routes[rc.RouteID]; !ok {
				return fmt.Errorf("entity %s npc_routine references unknown route_id %q", eid, rc.RouteID)
			}
		case NPCRoutinePOIRoam:
			if len(s.AI.POIsMatchingTags(rc.AllowedTags)) == 0 {
				return fmt.Errorf("entity %s npc_routine mode %q matched no points_of_interest for tags %v", eid, rc.Mode, rc.AllowedTags)
			}
		case NPCRoutineLocalShift:
			if rc.HomeRadius < 0 || !isFiniteFloat(rc.HomeRadius) {
				return fmt.Errorf("entity %s npc_routine home_radius must be >= 0 (got %v)", eid, rc.HomeRadius)
			}
			matchedPOIs := len(s.AI.POIsMatchingTags(rc.AllowedTags))
			if rc.HomeRadius == 0 && (len(rc.AllowedTags) == 0 || matchedPOIs == 0) {
				return fmt.Errorf("entity %s npc_routine mode %q requires home_radius > 0 or matching allowed_tags", eid, rc.Mode)
			}
		case NPCRoutineAnchored:
			// valid
		default:
			return fmt.Errorf("entity %s npc_routine has invalid mode %q", eid, rc.Mode)
		}

		if time.Duration(rc.DwellMin) < 0 || time.Duration(rc.DwellMax) < 0 {
			return fmt.Errorf("entity %s npc_routine dwell durations cannot be negative", eid)
		}
		if time.Duration(rc.DwellMax) > 0 && time.Duration(rc.DwellMax) < time.Duration(rc.DwellMin) {
			return fmt.Errorf("entity %s npc_routine dwell_max (%s) cannot be less than dwell_min (%s)", eid, time.Duration(rc.DwellMax), time.Duration(rc.DwellMin))
		}
		if time.Duration(rc.PauseGrace) < 0 {
			return fmt.Errorf("entity %s npc_routine pause_grace cannot be negative", eid)
		}

		if rc.Mode != NPCRoutineAnchored {
			mc, hasMove := ecs.Get[MovementComponent](s.ECS, eid)
			if !hasMove || mc.Speed <= 0 {
				return fmt.Errorf("entity %s npc_routine mode %q requires movement component with speed > 0", eid, rc.Mode)
			}
		}
	}
	return nil
}
