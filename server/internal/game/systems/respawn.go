package systems

import (
	"time"

	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/game/stage"
	"github.com/LCmaster/freelands/server/internal/logger"
)

var deathQuery = stage.NewQuery(
	stage.Comp[stage.DeathComponent](),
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
	if s == nil || s.ECS == nil || s.Events == nil || dt <= 0 {
		return
	}

	now := time.Now()
	for id := range deathQuery.Iter(s.ECS) {
		death, ok := stage.Get[stage.DeathComponent](s.ECS, id)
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
			if ident, ok := stage.Get[stage.IdentityComponent](s.ECS, id); ok && ident.Kind == stage.EntityPlayer {
				r.logger.Warn("Unable to find character for respawn entity",
					logger.String("entity_id", id.String()),
				)
			}
			continue
		}

		death.RespawnRequested = true
		stage.Set(s.ECS, id, *death)

		s.Events.Emit(stage.PlayerRespawnEvent{
			FromStage:    s,
			EntityID:     id,
			CharacterID:  charID,
			ToStageID:    death.RespawnStage,
			ToSpawnPoint: death.SpawnPoint,
		})
	}
}
