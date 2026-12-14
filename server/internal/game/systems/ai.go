package systems

import (
	"math/rand/v2"
	"time"

	"github.com/LCmaster/freelands/server/internal/game/stage"
)

var movingAIQuery = stage.NewQuery(
	stage.Comp[stage.AIBehaviorComponent](),
	stage.Comp[stage.AIStateComponent](),
	stage.Comp[stage.MovementComponent](),
).Without(
	stage.Comp[stage.DeathComponent](),
)

type AI struct{}

func NewAI() *AI {
	return &AI{}
}

func (ai *AI) Name() string {
	return "ai"
}

func (ai *AI) Tick(s *stage.Stage, dt float64) {
	if dt <= 0 {
		return
	}

	for id := range movingAIQuery.Iter(s.ECS) {
		moveCmp, _ := stage.Get[stage.MovementComponent](s.ECS, id)
		aiStateCmp, _ := stage.Get[stage.AIStateComponent](s.ECS, id)
		switch aiStateCmp.State {
		case stage.AIStateWander:
			if len(moveCmp.Path) == 0 {
				aiStateCmp.State = stage.AIStateIdle
				aiStateCmp.StateSince = time.Now()
				aiStateCmp.StateDuration = time.Duration(rand.IntN(3)+1) * time.Second
			}
		case stage.AIStateIdle:
			if time.Now().After(aiStateCmp.StateSince.Add(aiStateCmp.StateDuration)) {
				var dest stage.Vec3
				if origin, ok := stage.Get[stage.SpawnOriginComponent](s.ECS, id); ok && origin.Radius > 0 {
					dest = s.RandomPointInRadius(origin.Position, origin.Radius)
				} else {
					dest = randomDestination(s)
				}
				moveCmp.Path = []stage.Vec3{dest}
				moveCmp.NextWaypoint = 0
				aiStateCmp.State = stage.AIStateWander
			}
		}

	}
}

func randomDestination(s *stage.Stage) stage.Vec3 {
	return stage.Vec3{
		X: rand.Float64() * float64(s.Width),
		Y: 0,
		Z: rand.Float64() * float64(s.Height),
	}
}
