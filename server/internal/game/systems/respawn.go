package systems

import (
	"math/rand/v2"
	"time"

	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/game/ecs"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/logger"
	"github.com/google/uuid"
)

var (
	deathQuery = ecs.NewQuery(
		ecs.Comp[stage.DeathComponent](),
	)
	respawnQuery = ecs.NewQuery(
		ecs.Comp[stage.RespawnComponent](),
	)
)

type Respawn struct {
	logger *logger.Logger
}

func NewRespawn(log *logger.Logger) *Respawn {
	if log == nil {
		log = logger.Nop()
	}
	return &Respawn{logger: log}
}

func (r *Respawn) Name() string { return "respawn" }

func (r *Respawn) Tick(s *stage.Stage, dt float64) {
	if s == nil || s.ECS == nil || dt <= 0 {
		return
	}

	now := time.Now()
	var expiredNonPlayers []ecs.EntityID

	// Pass 1: Process expired DeathComponent entities (players respawn; non-players despawn and queue RespawnComponent).
	for id := range deathQuery.Iter(s.ECS) {
		death, ok := ecs.Get[stage.DeathComponent](s.ECS, id)
		if !ok || death.RespawnRequested {
			continue
		}

		if now.Before(death.RespawnAt) {
			continue
		}

		var charID character.CharacterID
		for cid, p := range s.Players {
			if p != nil && p.EntityID == id {
				charID = cid
				break
			}
		}

		if charID.IsNil() {
			if ident, ok := ecs.Get[stage.IdentityComponent](s.ECS, id); ok {
				if ident.Kind == stage.EntityPlayer {
					r.logger.Warn("Unable to find character for respawn entity",
						logger.String("entity_id", id.String()),
					)
				} else {
					expiredNonPlayers = append(expiredNonPlayers, id)
				}
			}
			continue
		}

		if s.Events == nil {
			continue
		}
		death.RespawnRequested = true
		ecs.Set(s.ECS, id, *death)

		s.Events.Emit(stage.PlayerRespawnEvent{
			FromStage:    s,
			EntityID:     id,
			CharacterID:  charID,
			ToStageID:    death.RespawnStage,
			ToSpawnPoint: death.SpawnPoint,
		})
	}

	for _, id := range expiredNonPlayers {
		var archID string
		if ident, ok := ecs.Get[stage.IdentityComponent](s.ECS, id); ok {
			archID = ident.ArchetypeID
		}
		s.RemoveEntity(id)

		if archID == "" {
			continue
		}
		var compatible []int
		for idx, src := range s.SpawnSources {
			if src == nil || src.Archetype != archID || len(src.Locations) == 0 {
				continue
			}
			if s.CountLivingForSource(idx)+s.CountPendingRespawnsForSource(idx) < src.Capacity {
				compatible = append(compatible, idx)
			}
		}
		if len(compatible) > 0 {
			chosenIdx := compatible[rand.IntN(len(compatible))]
			src := s.SpawnSources[chosenIdx]
			timerID := s.ECS.CreateEntity(uuid.Nil)
			ecs.Set(s.ECS, timerID, stage.RespawnComponent{
				ArchetypeID: archID,
				SourceIndex: chosenIdx,
				RespawnAt:   now.Add(src.RespawnInterval),
			})
		}
	}

	// Pass 2: Enforce MinCapacity immediately regardless of timer.
	for idx, src := range s.SpawnSources {
		if src == nil || len(src.Locations) == 0 {
			continue
		}
		if _, ok := s.Archetypes[src.Archetype]; !ok {
			continue
		}

		living := s.CountLivingForSource(idx)
		for living < src.MinCapacity && living < src.Capacity {
			if _, err := s.SpawnFromSource(idx); err != nil {
				r.logger.Warn("Failed minimum capacity creature respawn",
					logger.String("archetype", src.Archetype),
					logger.Err(err),
				)
				break
			}
			living++
			removeOneRespawnTimer(s, idx)
		}
	}

	// Pass 3: Spawn due RespawnComponent entities.
	var dueTimers []ecs.EntityID
	for id := range respawnQuery.Iter(s.ECS) {
		if rc, ok := ecs.Get[stage.RespawnComponent](s.ECS, id); ok && !now.Before(rc.RespawnAt) {
			dueTimers = append(dueTimers, id)
		}
	}
	for _, timerID := range dueTimers {
		rc, ok := ecs.Get[stage.RespawnComponent](s.ECS, timerID)
		if !ok {
			s.RemoveEntity(timerID)
			continue
		}
		sourceIdx := rc.SourceIndex
		s.RemoveEntity(timerID)

		if sourceIdx < 0 || sourceIdx >= len(s.SpawnSources) {
			continue
		}
		src := s.SpawnSources[sourceIdx]
		if src == nil || len(src.Locations) == 0 {
			continue
		}
		if s.CountLivingForSource(sourceIdx) < src.Capacity {
			if _, err := s.SpawnFromSource(sourceIdx); err != nil {
				r.logger.Warn("Failed timed creature respawn",
					logger.String("archetype", src.Archetype),
					logger.Err(err),
				)
			}
		}
	}
}

func removeOneRespawnTimer(s *stage.Stage, sourceIdx int) {
	var oldestID ecs.EntityID
	var oldestAt time.Time
	for id := range respawnQuery.Iter(s.ECS) {
		rc, ok := ecs.Get[stage.RespawnComponent](s.ECS, id)
		if !ok || rc.SourceIndex != sourceIdx {
			continue
		}
		if oldestID == uuid.Nil || rc.RespawnAt.Before(oldestAt) {
			oldestID = id
			oldestAt = rc.RespawnAt
		}
	}
	if oldestID != uuid.Nil {
		s.RemoveEntity(oldestID)
	}
}
