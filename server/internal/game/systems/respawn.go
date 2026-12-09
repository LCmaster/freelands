package systems

import (
	"time"

	"github.com/LCmaster/freelands/server/internal/character"
	"github.com/LCmaster/freelands/server/internal/game/stage"
)

var deathQuery = stage.NewQuery(
	stage.Comp[stage.DeathComponent](),
)

type Respawn struct{}

func NewRespawn() *Respawn {
	return &Respawn{}
}

func (r *Respawn) Name() string { return "respawn" }

func (r *Respawn) Tick(s *stage.Stage, dt float64) {
	if dt <= 0 {
		return
	}

	for id := range deathQuery.Iter(s.ECS) {
		death, ok := stage.Get[stage.DeathComponent](s.ECS, id)
		if !ok || death.RespawnRequested {
			continue
		}

		if time.Now().Before(death.RespawnAt) {
			continue
		}

		death.RespawnRequested = true
		stage.Set(s.ECS, id, *death)

		var charID character.CharacterID
		for cid, p := range s.Players {
			if p != nil && p.EntityID == id {
				charID = cid
				break
			}
		}

		s.Events.Emit(stage.StageTransitionEvent{
			FromStage:     s,
			TargetID:      id,
			CharacterID:   charID,
			TargetStageID: death.RespawnStage,
			TargetSpawn:   death.SpawnPoint,
			Reason:        stage.StageTransitionRespawn,
		})
	}
}
