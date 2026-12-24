package item

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/LCmaster/freelands/server/internal/progression"
	"github.com/google/uuid"
)

type ItemType string

const (
	ItemTypeEquipment  ItemType = "equipment"
	ItemTypeConsumable ItemType = "consumable"
	ItemTypeMaterial   ItemType = "material"
	ItemTypeQuest      ItemType = "quest"
	ItemTypeMisc       ItemType = "misc"
	ItemTypeCurrency   ItemType = "currency"
)

const GoldCoinDefinitionID ItemDefinitionID = "/currency/gold_coin"

func (t ItemType) IsValid() bool {
	switch t {
	case ItemTypeEquipment, ItemTypeConsumable, ItemTypeMaterial, ItemTypeQuest, ItemTypeMisc, ItemTypeCurrency:
		return true
	default:
		return false
	}
}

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

func (s EquipmentSlot) IsValid() bool {
	switch s {
	case EquipmentNoSlot,
		EquipmentHeadSlot,
		EquipmentMainHandSlot,
		EquipmentOffHandSlot,
		EquipmentArmsSlot,
		EquipmentShouldersSlot,
		EquipmentHandsSlot,
		EquipmentBodySlot,
		EquipmentLegsSlot,
		EquipmentFeetSlot,
		EquipmentCapeSlot:
		return true
	default:
		return false
	}
}

func (s EquipmentSlot) IsEquipSlot() bool {
	return s != EquipmentNoSlot && s.IsValid()
}

type Duration time.Duration

func (d Duration) MarshalJSON() ([]byte, error) {
	return json.Marshal(time.Duration(d).String())
}

func (d *Duration) UnmarshalJSON(b []byte) error {
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	switch value := v.(type) {
	case float64:
		*d = Duration(time.Duration(value))
		return nil
	case string:
		tmp, err := time.ParseDuration(value)
		if err != nil {
			return err
		}
		*d = Duration(tmp)
		return nil
	default:
		return errors.New("invalid duration")
	}
}

type WeaponStats struct {
	Discipline     progression.DisciplineID `json:"discipline,omitempty"`
	BaseDamage     float64                  `json:"base_damage"`
	MightScaling   float64                  `json:"might_scaling"`
	AttackInterval Duration                 `json:"attack_interval"`
	Range          float64                  `json:"range"`
}

type ArmorStats struct {
	Mitigation int32 `json:"mitigation"`
}

type ConsumableStats struct {
	RestoreHealth  int32    `json:"restore_health,omitempty"`
	RestoreStamina int32    `json:"restore_stamina,omitempty"`
	Cooldown       Duration `json:"cooldown,omitempty"`
}

type ItemDefinitionID string

type ItemDefinition struct {
	ID          ItemDefinitionID `json:"id"`
	Name        string           `json:"name"`
	Type        ItemType         `json:"type,omitempty"`
	Category    ItemCategory     `json:"category,omitempty"`
	Kind        ItemKind         `json:"kind,omitempty"`
	Description string           `json:"description,omitempty"`
	Weight      int32            `json:"weight"`
	MaxStack    int32            `json:"max_stack"`
	Unique      bool             `json:"unique,omitempty"`
	Value       int64            `json:"value,omitempty"`
	Slot        EquipmentSlot    `json:"slot"`
	Weapon      *WeaponStats     `json:"weapon,omitempty"`
	Armor       *ArmorStats      `json:"armor,omitempty"`
	Consumable  *ConsumableStats `json:"consumable,omitempty"`
}

func (d ItemDefinition) IsStackable() bool {
	return d.MaxStack > 1
}

func (d ItemDefinition) IsUnique() bool {
	return d.Unique
}

func (d ItemDefinition) IsEquippable() bool {
	return d.Type == ItemTypeEquipment && d.Slot.IsEquipSlot()
}

func (d ItemDefinition) IsCurrency() bool {
	return d.Type == ItemTypeCurrency
}

func (d ItemDefinition) IsConsumable() bool {
	return d.Type == ItemTypeConsumable && d.Consumable != nil
}

func (d ItemDefinition) Validate() error {
	if strings.TrimSpace(string(d.ID)) == "" {
		return errors.New("item id cannot be empty")
	}
	if strings.TrimSpace(d.Name) == "" {
		return fmt.Errorf("item %q name cannot be empty", d.ID)
	}
	if !d.Type.IsValid() {
		return fmt.Errorf("item %q has invalid type %q", d.ID, d.Type)
	}
	if !d.Slot.IsValid() {
		return fmt.Errorf("item %q has invalid equipment slot %q", d.ID, d.Slot)
	}
	if d.Weight < 0 {
		return fmt.Errorf("item %q weight cannot be negative", d.ID)
	}
	if d.Value < 0 {
		return fmt.Errorf("item %q value cannot be negative", d.ID)
	}
	if d.MaxStack < 1 {
		return fmt.Errorf("item %q max_stack must be >= 1, got %d", d.ID, d.MaxStack)
	}
	if d.Unique && d.MaxStack != 1 {
		return fmt.Errorf("unique item %q must have max_stack == 1, got %d", d.ID, d.MaxStack)
	}
	if !d.Unique && d.MaxStack == 1 {
		return fmt.Errorf("non-unique item %q must have max_stack > 1 (set unique: true for max_stack == 1)", d.ID)
	}

	if d.Type == ItemTypeEquipment {
		if !d.Slot.IsEquipSlot() {
			return fmt.Errorf("equipment item %q must have an equippable slot, got %q", d.ID, d.Slot)
		}
	} else {
		if d.Slot != EquipmentNoSlot {
			return fmt.Errorf("non-equipment item %q must have slot %q, got %q", d.ID, EquipmentNoSlot, d.Slot)
		}
		if d.Weapon != nil || d.Armor != nil {
			return fmt.Errorf("non-equipment item %q cannot have weapon or armor stats", d.ID)
		}
	}

	if d.Type == ItemTypeConsumable && d.Consumable == nil {
		return fmt.Errorf("consumable item %q must define consumable stats", d.ID)
	}
	if d.Type != ItemTypeConsumable && d.Consumable != nil {
		return fmt.Errorf("non-consumable item %q cannot have consumable stats", d.ID)
	}

	if d.Consumable != nil {
		if d.Consumable.RestoreHealth < 0 || d.Consumable.RestoreStamina < 0 {
			return fmt.Errorf("consumable item %q restoration values cannot be negative", d.ID)
		}
		if d.Consumable.RestoreHealth == 0 && d.Consumable.RestoreStamina == 0 {
			return fmt.Errorf("consumable item %q must restore health or stamina", d.ID)
		}
		if time.Duration(d.Consumable.Cooldown) < 0 {
			return fmt.Errorf("consumable item %q cooldown cannot be negative", d.ID)
		}
	}

	if d.Weapon != nil && d.Armor != nil {
		return fmt.Errorf("item %q cannot have both weapon and armor stats", d.ID)
	}

	if d.Weapon != nil {
		if d.Slot != EquipmentMainHandSlot && d.Slot != EquipmentOffHandSlot {
			return fmt.Errorf("weapon item %q must use main_hand or off_hand slot, got %q", d.ID, d.Slot)
		}
		if d.Weapon.BaseDamage <= 0 {
			return fmt.Errorf("weapon item %q base_damage must be > 0", d.ID)
		}
		if d.Weapon.MightScaling < 0 {
			return fmt.Errorf("weapon item %q might_scaling cannot be negative", d.ID)
		}
		if time.Duration(d.Weapon.AttackInterval) <= 0 {
			return fmt.Errorf("weapon item %q attack_interval must be > 0", d.ID)
		}
		if d.Weapon.Range <= 0 {
			return fmt.Errorf("weapon item %q range must be > 0", d.ID)
		}
		if d.Weapon.Discipline != "" && !progression.IsValidDiscipline(d.Weapon.Discipline) {
			return fmt.Errorf("weapon item %q has invalid discipline %q", d.ID, d.Weapon.Discipline)
		}
	}

	if d.Armor != nil {
		if d.Slot == EquipmentMainHandSlot {
			return fmt.Errorf("armor item %q cannot use main_hand slot", d.ID)
		}
		if d.Armor.Mitigation <= 0 {
			return fmt.Errorf("armor item %q mitigation must be > 0", d.ID)
		}
	}

	switch d.Category {
	case "weapons":
		if d.Weapon == nil {
			return fmt.Errorf("weapon category item %q must define weapon stats", d.ID)
		}
	case "armor":
		if d.Armor == nil {
			return fmt.Errorf("armor category item %q must define armor stats", d.ID)
		}
	case "consumables":
		if d.Consumable == nil {
			return fmt.Errorf("consumables category item %q must define consumable stats", d.ID)
		}
	}

	return nil
}

type ItemID uuid.UUID

var ErrInvalidItemID = errors.New("item: invalid item id")

func NewItemID() ItemID {
	return ItemID(uuid.New())
}

func ParseItemID(s string) (ItemID, error) {
	id, err := uuid.Parse(s)
	if err != nil {
		return ItemID(uuid.Nil), ErrInvalidItemID
	}
	return ItemID(id), nil
}

func (id ItemID) IsNil() bool {
	return uuid.UUID(id) == uuid.Nil
}

func (id ItemID) String() string {
	return uuid.UUID(id).String()
}

func (id ItemID) MarshalText() ([]byte, error) {
	return uuid.UUID(id).MarshalText()
}

func (id *ItemID) UnmarshalText(b []byte) error {
	return (*uuid.UUID)(id).UnmarshalText(b)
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

func NewItemInstance(def ItemDefinition) (Item, error) {
	if def.IsStackable() {
		return Item{}, fmt.Errorf("cannot instantiate individual item for stackable definition %q (max_stack=%d)", def.ID, def.MaxStack)
	}
	if strings.TrimSpace(string(def.ID)) == "" {
		return Item{}, errors.New("item definition id cannot be empty")
	}
	return NewItem(def.ID), nil
}
