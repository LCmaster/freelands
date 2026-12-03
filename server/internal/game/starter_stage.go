package game

import (
	"math"

	"github.com/LCmaster/freelands/server/internal/ecs"
	"github.com/LCmaster/freelands/server/internal/protocol"
	"github.com/google/uuid"
)

var TestStageID = StageID(uuid.MustParse("11111111-1111-4111-8111-111111111111"))

func NewTestStage() *Stage {
	stage := NewStage(TestStageID, "Town Square", 40, 40)

	stage.SetSpawnPoint(DefaultSpawnPoint, NewTransform(Vec3{X: 20, Y: 0, Z: 20}))
	stage.SetSpawnPoint("north_gate", NewTransform(Vec3{X: 20, Y: 0, Z: 4}))

	stage.SpawnEntity(
		uuid.MustParse("11111111-0000-4000-8000-000000000001"),
		EntityObject,
		"fountain",
		NewTransform(Vec3{X: 20, Y: 0, Z: 26}),
	)

	innID := uuid.MustParse("11111111-0000-4000-8000-000000000002")
	innTransform := NewTransform(Vec3{X: 32, Y: 0, Z: 16})
	innTransform.Rotation = QuatFromYaw(-math.Pi / 2)
	stage.SpawnEntity(innID, EntityLocation, "inn_building", innTransform)

	innDoorID := uuid.MustParse("11111111-0000-4000-8000-000000000003")
	stage.SpawnEntity(innDoorID, EntityObject, "inn_door", NewTransform(Vec3{X: 0, Y: 0, Z: 4}))
	stage.SetParent(innDoorID, innID)
	ecs.Set(stage.ECS, innDoorID, InteractableComponent{
		Action: protocol.ActionDoorOpen,
		Label:  "Open Inn Door",
		Range:  3.5,
	})
	ecs.Set(stage.ECS, innDoorID, DoorComponent{
		IsOpen:     false,
		OpenLabel:  "Open Inn Door",
		CloseLabel: "Close Inn Door",
	})
	ecs.Set(stage.ECS, innDoorID, LockComponent{
		Locked:        true,
		LockedMessage: "The inn door is locked.",
	})

	guardID := uuid.MustParse("11111111-0000-4000-8000-000000000004")
	guardTransform := NewTransform(Vec3{X: 26, Y: 0, Z: 18})
	guardTransform.LookAt(Vec3{X: 20, Y: 0, Z: 20})
	stage.SpawnEntity(guardID, EntityNPC, "town_guard", guardTransform)
	ecs.Set(stage.ECS, guardID, HealthComponent{Current: 100, Maximum: 100})
	ecs.Set(stage.ECS, guardID, InteractableComponent{
		Action: protocol.ActionNPCTalk,
		Label:  "Talk to Guard",
		Range:  3.5,
	})
	ecs.Set(stage.ECS, guardID, DialogueComponent{
		Greeting: "Town Guard: The inn is locked for now, adventurer.",
	})

	return stage
}
