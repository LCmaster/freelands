package item

import "github.com/google/uuid"

type ItemType string

const (
	ItemTypeEquipment  ItemType = "equipment"
	ItemTypeConsumable ItemType = "consumable"
	ItemTypeMaterial   ItemType = "material"
	ItemTypeQuest      ItemType = "quest"
	ItemTypeMisc       ItemType = "misc"
)

type ItemCategory string

type ItemKind string

type EquipmentSlot string

const (
	EquipmentNoSlot        EquipmentSlot = "none"
	EquipmentHeadSlot      EquipmentSlot = "head"
	EquipmentMainHandSlot  EquipmentSlot = "main_hand"
	EquipmentOffHandSlot   EquipmentSlot = "off_hand"
	EquipmentArmsSlot      EquipmentSlot = "arms"
	EquipmentShouldersSlot EquipmentSlot = "shoulders"
	EquipmentHandsSlot     EquipmentSlot = "hands"
	EquipmentBodySlot      EquipmentSlot = "body"
	EquipmentLegsSlot      EquipmentSlot = "legs"
	EquipmentFeetSlot      EquipmentSlot = "feet"
	EquipmentCapeSlot      EquipmentSlot = "cape"
)

type ItemDefinitionID string

type ItemDefinition struct {
	ID          ItemDefinitionID `json:"id"`
	Name        string           `json:"name"`
	Type        ItemType         `json:"type,omitempty"`
	Category    ItemCategory     `json:"category,omitempty"`
	Kind        ItemKind         `json:"kind,omitempty"`
	Description string           `json:"description,omitempty"`
	Weight      int32            `json:"weight"`
	Slot        EquipmentSlot    `json:"slot"`
}

type ItemID uuid.UUID

func NewItemID() ItemID {
	return ItemID(uuid.New())
}

type Item struct {
	ID           ItemID
	DefinitionID ItemDefinitionID
}

func NewItem(defID ItemDefinitionID) Item {
	return Item{
		ID:           NewItemID(),
		DefinitionID: defID,
	}
}
