package game

import (
	"math"

	"github.com/google/uuid"
)

var TestStageID = StageID(uuid.MustParse("11111111-1111-4111-8111-111111111111"))


func NewTestStage() *Stage {
	stage := NewStage(TestStageID, "Town Square", 40, 40)

	stage.SetSpawnPoint(DefaultSpawnPoint, NewTransform(Vec3{X: 20, Y: 0, Z: 20}))
	stage.SetSpawnPoint("north_gate", NewTransform(Vec3{X: 20, Y: 0, Z: 4}))

	stage.AddEntity(&Entity{
		ID:          uuid.MustParse("11111111-0000-4000-8000-000000000001"),
		Kind:        EntityObject,
		ArchetypeID: "fountain",
		Transform:   NewTransform(Vec3{X: 20, Y: 0, Z: 26}),
	})

	innID := uuid.MustParse("11111111-0000-4000-8000-000000000002")
	innTransform := NewTransform(Vec3{X: 32, Y: 0, Z: 16})
	innTransform.Rotation = QuatFromYaw(-math.Pi / 2)
	stage.AddEntity(&Entity{
		ID:          innID,
		Kind:        EntityLocation,
		ArchetypeID: "inn_building",
		Transform:   innTransform,
	})
	stage.AddEntity(&Entity{
		ID:          uuid.MustParse("11111111-0000-4000-8000-000000000003"),
		Kind:        EntityObject,
		ArchetypeID: "inn_door",
		Parent:      innID,
		Transform:   NewTransform(Vec3{X: 0, Y: 0, Z: 4}),
	})

	guardTransform := NewTransform(Vec3{X: 26, Y: 0, Z: 18})
	guardTransform.LookAt(Vec3{X: 20, Y: 0, Z: 20})
	stage.AddEntity(&Entity{
		ID:          uuid.MustParse("11111111-0000-4000-8000-000000000004"),
		Kind:        EntityNPC,
		ArchetypeID: "town_guard",
		Transform:   guardTransform,
		Components: EntityComponents{
			Health: &HealthComponent{Current: 100, Maximum: 100},
		},
	})

	return stage
}
