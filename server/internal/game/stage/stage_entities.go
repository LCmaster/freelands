package stage

import (
	"slices"

	"github.com/LCmaster/freelands/server/internal/game/ecs"
	"github.com/LCmaster/freelands/server/internal/game/spatial"
	"github.com/LCmaster/freelands/server/internal/item"
	"github.com/google/uuid"
)

func (s *Stage) SpawnEntity(id ecs.EntityID, name string, kind EntityKind, archetypeID string, tr spatial.Transform) ecs.EntityID {
	id = s.ECS.CreateEntity(id)
	idCmp := ecs.Set(s.ECS, id, IdentityComponent{
		Kind:        kind,
		ArchetypeID: archetypeID,
	})
	if name != "" {
		idCmp.Name = name
	}
	ecs.Set(s.ECS, id, tr)
	return id
}

func (s *Stage) SpawnItem(id ecs.EntityID, name string, def item.ItemDefinition, quantity int32, tr spatial.Transform) ecs.EntityID {
	if name == "" {
		name = def.Name
	}
	var instID item.ItemID
	if def.IsStackable() {
		if quantity <= 0 {
			quantity = 1
		} else if quantity > def.MaxStack {
			quantity = def.MaxStack
		}
	} else {
		quantity = 1
		instID = item.NewItemID()
	}
	id = s.SpawnEntity(id, name, EntityItem, "", tr)
	ecs.Set(s.ECS, id, ItemComponent{
		Entry: ItemEntry{
			DefinitionID: def.ID,
			InstanceID:   instID,
			Quantity:     quantity,
		},
	})
	return id
}

func (s *Stage) SetParent(childID, parentID ecs.EntityID) {
	if !s.ECS.HasEntity(childID) {
		return
	}

	if childHier, ok := ecs.Get[HierarchyComponent](s.ECS, childID); ok && childHier.Parent != uuid.Nil {
		if oldParentHier, exists := ecs.Get[HierarchyComponent](s.ECS, childHier.Parent); exists {
			oldParentHier.Children = slices.DeleteFunc(oldParentHier.Children, func(cid ecs.EntityID) bool {
				return cid == childID
			})
		}
		childHier.Parent = uuid.Nil
	}

	if parentID == uuid.Nil || !s.ECS.HasEntity(parentID) {
		return
	}

	childHier, ok := ecs.Get[HierarchyComponent](s.ECS, childID)
	if !ok {
		childHier = ecs.Set(s.ECS, childID, HierarchyComponent{})
	}
	childHier.Parent = parentID

	parentHier, ok := ecs.Get[HierarchyComponent](s.ECS, parentID)
	if !ok {
		parentHier = ecs.Set(s.ECS, parentID, HierarchyComponent{})
	}
	if !slices.Contains(parentHier.Children, childID) {
		parentHier.Children = append(parentHier.Children, childID)
	}
}

func (s *Stage) RemoveEntity(id ecs.EntityID) {
	if !s.ECS.HasEntity(id) {
		return
	}

	if h, ok := ecs.Get[HierarchyComponent](s.ECS, id); ok {
		if h.Parent != uuid.Nil {
			if parentHier, exists := ecs.Get[HierarchyComponent](s.ECS, h.Parent); exists {
				parentHier.Children = slices.DeleteFunc(parentHier.Children, func(cid ecs.EntityID) bool {
					return cid == id
				})
			}
		}
		for _, cid := range h.Children {
			if childHier, exists := ecs.Get[HierarchyComponent](s.ECS, cid); exists && childHier.Parent == id {
				childHier.Parent = uuid.Nil
			}
		}
	}

	s.ECS.DestroyEntity(id)
}

func (s *Stage) WorldTransform(id ecs.EntityID) (spatial.Transform, bool) {
	trPtr, ok := ecs.Get[spatial.Transform](s.ECS, id)
	if !ok {
		return spatial.Transform{}, false
	}

	tr := *trPtr
	h, hasHier := ecs.Get[HierarchyComponent](s.ECS, id)
	for depth := 0; hasHier && h.Parent != uuid.Nil && depth < 32; depth++ {
		parentTr, ok := ecs.Get[spatial.Transform](s.ECS, h.Parent)
		if !ok {
			break
		}
		tr = tr.Combine(*parentTr)
		h, hasHier = ecs.Get[HierarchyComponent](s.ECS, h.Parent)
	}
	return tr, true
}

func (s *Stage) AddNPC(npc *NPC, transform spatial.Transform) ecs.EntityID {
	if npc == nil {
		return uuid.Nil
	}

	entityID := npc.EntityID
	if entityID == uuid.Nil {
		entityID = uuid.New()
	}

	entityID = s.SpawnEntity(entityID, npc.Name, EntityNPC, npc.ArchetypeID, transform)

	npc.EntityID = entityID
	s.NPCs[npc.ID] = npc
	return entityID
}

func (s *Stage) RemoveNPC(id NPCID) {
	npc, ok := s.NPCs[id]
	if !ok {
		return
	}

	if npc.EntityID != uuid.Nil {
		s.RemoveEntity(npc.EntityID)
		npc.EntityID = uuid.Nil
	}
	delete(s.NPCs, id)
}

func (s *Stage) ResolveEntitySurface(entityID ecs.EntityID, pos spatial.Vec3) int {
	if sc, ok := ecs.Get[TraversalSurfaceComponent](s.ECS, entityID); ok {
		return sc.SurfaceID
	}
	if s.Traversal != nil {
		py := pos.Y
		if sid, _, ok := s.Traversal.ResolvePoint(pos.X, pos.Z, &py, 1.5); ok {
			ecs.Set(s.ECS, entityID, TraversalSurfaceComponent{SurfaceID: sid})
			return sid
		}
	}
	return -1
}
