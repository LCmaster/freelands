package stage

import (
	"fmt"
	"math"
	"math/rand/v2"
	"time"

	"github.com/LCmaster/freelands/server/internal/game/ecs"
	"github.com/LCmaster/freelands/server/internal/game/spatial"
	"github.com/google/uuid"
)

func (s *Stage) SetSpawnPoint(id SpawnPointID, tr spatial.Transform) {
	tr.Rotation = tr.Rotation.Normalize()
	if tr.Scale == (spatial.Vec3{}) {
		tr.Scale = spatial.Vec3{X: 1, Y: 1, Z: 1}
	}
	s.SpawnPoints[id] = tr
}

func (s *Stage) ResolveSpawnPoint(id SpawnPointID) spatial.Transform {
	if id != "" {
		if tr, ok := s.SpawnPoints[id]; ok {
			return tr
		}
	}
	if tr, ok := s.SpawnPoints[DefaultSpawnPoint]; ok {
		return tr
	}
	return spatial.NewTransform(spatial.Vec3{})
}

func (s *Stage) SetSpawnSource(def SpawnSourceDefinition) {
	s.SpawnSources = append(s.SpawnSources, &SpawnSource{
		Radius:          def.Radius,
		Capacity:        def.Capacity,
		MinCapacity:     def.MinCapacity,
		Name:            def.Name,
		Archetype:       def.ArchetypeID,
		RespawnInterval: time.Duration(def.RespawnInterval),
		Locations:       append([]spatial.Vec3(nil), def.Locations...),
		Components:      def.Components,
	})
}

func (s *Stage) ResolveSpawnLocation(arch string, id int) (spatial.Transform, bool) {
	if id < 0 {
		return spatial.Transform{}, false
	}
	for _, src := range s.SpawnSources {
		if src != nil && src.Archetype == arch && id < len(src.Locations) {
			return spatial.NewTransform(src.Locations[id]), true
		}
	}
	return spatial.Transform{}, false
}

func (s *Stage) ResolveRandomSpawnLocation(arch string) (spatial.Transform, bool) {
	var matching []*SpawnSource
	for _, src := range s.SpawnSources {
		if src != nil && src.Archetype == arch && len(src.Locations) > 0 {
			matching = append(matching, src)
		}
	}
	if len(matching) == 0 {
		return spatial.Transform{}, false
	}
	chosen := matching[rand.IntN(len(matching))]
	return spatial.NewTransform(chosen.Locations[rand.IntN(len(chosen.Locations))]), true
}

const maxRadiusSampleAttempts = 8

func (s *Stage) RandomPointInRadius(center spatial.Vec3, radius int32) spatial.Vec3 {
	if radius <= 0 {
		return s.ClampPosition(center)
	}
	var pt spatial.Vec3
	for range maxRadiusSampleAttempts {
		pt = RandomPointInRadius(center, radius).Position
		pt.Y = center.Y
		if s.IsInBounds(pt) {
			return pt
		}
	}
	return s.ClampPosition(pt)
}

var spawnOriginLivingQuery = ecs.NewQuery(
	ecs.Comp[SpawnOriginComponent](),
).Without(
	ecs.Comp[DeathComponent](),
)

var respawnPendingQuery = ecs.NewQuery(
	ecs.Comp[RespawnComponent](),
)

func (s *Stage) CountLivingForSource(sourceIdx int) int32 {
	if s == nil || s.ECS == nil {
		return 0
	}
	var count int32
	for id := range spawnOriginLivingQuery.Iter(s.ECS) {
		if origin, ok := ecs.Get[SpawnOriginComponent](s.ECS, id); ok && origin.FromSpawnSource && origin.SourceIndex == sourceIdx {
			count++
		}
	}
	return count
}

func (s *Stage) CountPendingRespawnsForSource(sourceIdx int) int32 {
	if s == nil || s.ECS == nil {
		return 0
	}
	var count int32
	for id := range respawnPendingQuery.Iter(s.ECS) {
		if rc, ok := ecs.Get[RespawnComponent](s.ECS, id); ok && rc.SourceIndex == sourceIdx {
			count++
		}
	}
	return count
}

func (s *Stage) SpawnFromSource(sourceIdx int) (ecs.EntityID, error) {
	if sourceIdx < 0 || sourceIdx >= len(s.SpawnSources) {
		return uuid.Nil, fmt.Errorf("stage %s: spawn source index %d out of range", s.Slug, sourceIdx)
	}
	source := s.SpawnSources[sourceIdx]
	if source == nil || len(source.Locations) == 0 {
		return uuid.Nil, fmt.Errorf("stage %s: spawn source %d has no locations", s.Slug, sourceIdx)
	}
	archDef, ok := s.Archetypes[source.Archetype]
	if !ok {
		return uuid.Nil, fmt.Errorf("stage %s: unknown archetype %q for spawn source %d", s.Slug, source.Archetype, sourceIdx)
	}

	loc := source.Locations[rand.IntN(len(source.Locations))]
	spawnTr := spatial.NewTransform(s.RandomPointInRadius(loc, source.Radius))
	entityID := s.SpawnEntity(uuid.New(), source.Name, archDef.Kind, source.Archetype, spawnTr)
	ecs.Set(s.ECS, entityID, SpawnOriginComponent{
		Position:        loc,
		Radius:          source.Radius,
		FromSpawnSource: true,
		SourceIndex:     sourceIdx,
	})

	if err := applyComponents(s.ECS, entityID, archDef.Components, s.Appliers); err != nil {
		s.RemoveEntity(entityID)
		return uuid.Nil, fmt.Errorf(
			"populating stage %s: applying components for archetype %s: %w",
			s.Slug,
			archDef.ID,
			err,
		)
	}
	if err := applyComponents(s.ECS, entityID, source.Components, s.Appliers); err != nil {
		s.RemoveEntity(entityID)
		return uuid.Nil, fmt.Errorf(
			"populating stage %s: applying source components for entity %s: %w",
			s.Slug,
			archDef.ID,
			err,
		)
	}
	return entityID, nil
}

func (s *Stage) Populate() error {
	for idx, source := range s.SpawnSources {
		if source == nil || len(source.Locations) == 0 {
			continue
		}
		if _, ok := s.Archetypes[source.Archetype]; !ok {
			continue
		}
		for range source.Capacity {
			if _, err := s.SpawnFromSource(idx); err != nil {
				return err
			}
		}
	}
	return nil
}

func RandomPointInRadius(center spatial.Vec3, radius int32) spatial.Transform {
	angle := rand.Float64() * 2 * math.Pi
	distance := math.Sqrt(rand.Float64()) * float64(radius)

	return spatial.NewTransform(spatial.Vec3{X: center.X + distance*math.Cos(angle), Z: center.Z + distance*math.Sin(angle)})
}
