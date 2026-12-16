package game

import (
	"fmt"
	"math/rand/v2"
)

type ItemType = string

const (
	ItemBandage  ItemType = "bandage"
	ItemCharge   ItemType = "charge"
	ItemClapper  ItemType = "clapper"
	ItemAmmo38   ItemType = "ammo_38"
	ItemKeycard  ItemType = "keycard"
	ItemGrenade  ItemType = "grenade"
	ItemRevolver ItemType = "revolver_38"
)

const (
	MaxInventory         = 6
	MoveNoise            = 1
	AttackNoise          = 2
	ChargeExplosionNoise = 5
	ClapperNoise         = 5
	GrenadeNoise         = 8
	BandageHealMin       = 15
	BandageHealMax       = 20
	ChargeDamageMin      = 15
	ChargeDamageMax      = 30
	GrenadeDamageMin     = 25
	GrenadeDamageMax     = 30
	AmmoStackMin         = 4
	AmmoStackMax         = 7
	KeycardUsesMin       = 2
	KeycardUsesMax       = 5
	RevolverCapacity     = 6
)

type Item struct {
	Type   ItemType
	Count  int // ammunition rounds in a stack (ammo_38: 4-7)
	Uses   int // remaining keycard uses (keycard: 2-5)
	Power  int // bandage heal, charge explosion damage, or grenade damage
	Loaded int // rounds currently loaded in a weapon
}

type itemSpawnWeight struct {
	Type   ItemType
	Weight int
}

// Larger weights make outcomes more likely; empty Type means no item, and weights <= 0 disable outcomes.
// Default weights (empty 8, bandage/ammo 2, others 1) yield about 47% empty rooms,
// 12% bandage, 12% ammo, and 6% for each of charge/clapper/keycard/grenade/revolver.
var itemSpawnWeights = []itemSpawnWeight{
	{Weight: 8},
	{Type: ItemBandage, Weight: 2},
	{Type: ItemAmmo38, Weight: 2},
	{Type: ItemCharge, Weight: 1},
	{Type: ItemClapper, Weight: 1},
	{Type: ItemKeycard, Weight: 1},
	{Type: ItemGrenade, Weight: 1},
	{Type: ItemRevolver, Weight: 1},
}

// NewItem creates an item with rolled per-instance values.
func NewItem(itemType ItemType, rngs ...*rand.Rand) Item {
	rng := generationRand(rngs...)
	item := Item{Type: itemType}
	switch itemType {
	case ItemBandage:
		item.Power = BandageHealMin + rng.IntN(BandageHealMax-BandageHealMin+1)
	case ItemCharge:
		item.Power = ChargeDamageMin + rng.IntN(ChargeDamageMax-ChargeDamageMin+1)
	case ItemAmmo38:
		item.Count = AmmoStackMin + rng.IntN(AmmoStackMax-AmmoStackMin+1)
	case ItemKeycard:
		item.Uses = KeycardUsesMin + rng.IntN(KeycardUsesMax-KeycardUsesMin+1)
	case ItemGrenade:
		item.Power = GrenadeDamageMin + rng.IntN(GrenadeDamageMax-GrenadeDamageMin+1)
	case ItemRevolver:
		item.Loaded = 0
	}
	return item
}

// EffectivePower returns the item's damage/heal value, falling back to the
// minimum placeholder value for manually constructed items without Power.
func (i Item) EffectivePower() int {
	if i.Power > 0 {
		return i.Power
	}
	switch i.Type {
	case ItemBandage:
		return BandageHealMin
	case ItemCharge:
		return ChargeDamageMin
	case ItemGrenade:
		return GrenadeDamageMin
	default:
		return 0
	}
}

// EffectiveCount returns the stack size, treating unset stacks as 1.
func (i Item) EffectiveCount() int {
	if i.Count > 0 {
		return i.Count
	}
	if i.Type == ItemAmmo38 {
		return 1
	}
	return 0
}

func WeaponCapacity(itemType ItemType) int {
	if itemType == ItemRevolver {
		return RevolverCapacity
	}
	return 0
}

func ItemName(itemType ItemType) string {
	switch itemType {
	case ItemBandage:
		return "Bandage"
	case ItemCharge:
		return "Charge"
	case ItemClapper:
		return "Clapper"
	case ItemAmmo38:
		return ".38 special"
	case ItemKeycard:
		return "Key card"
	case ItemGrenade:
		return "Grenade"
	case ItemRevolver:
		return ".38 revolver"
	default:
		return string(itemType)
	}
}

func ItemDescription(item Item) string {
	switch item.Type {
	case ItemBandage:
		return fmt.Sprintf("Bandage: heals %d health; can heal a living teammate in the same room.", item.EffectivePower())
	case ItemCharge:
		return fmt.Sprintf("Charge: place on a closed door or destructible wall; explodes next round for %d damage to everyone in the room on the placed side and breaks the barrier.", item.EffectivePower())
	case ItemClapper:
		return "Clapper: throw up to 2 rooms through open passages; makes loud noise in the target room."
	case ItemAmmo38:
		return fmt.Sprintf(".38 special ammunition x%d: reload a .38 revolver; one reload action can load multiple rounds. Ammunition does not enable attacks on players.", item.EffectiveCount())
	case ItemKeycard:
		if item.Uses > 0 {
			return fmt.Sprintf("Key card: opens or closes an unbroken adjacent door (%d uses remaining).", item.Uses)
		}
		return "Key card: unusable (0 uses remaining)."
	case ItemGrenade:
		return fmt.Sprintf("Grenade: throw up to 2 rooms through open passages; deals %d damage to every player and enemy in the target room.", item.EffectivePower())
	case ItemRevolver:
		return fmt.Sprintf(".38 revolver (loaded %d/%d): placeholder weapon reloaded with .38 special ammunition; firing is not implemented yet.", item.Loaded, WeaponCapacity(item.Type))
	default:
		return string(item.Type)
	}
}

// randomItems selects at most one room item using the configured spawn weights.
func randomItems(rng *rand.Rand) []Item {
	totalWeight := 0
	for _, outcome := range itemSpawnWeights {
		if outcome.Weight > 0 {
			totalWeight += outcome.Weight
		}
	}
	if totalWeight == 0 {
		return nil
	}

	roll := rng.IntN(totalWeight)
	for _, outcome := range itemSpawnWeights {
		if outcome.Weight <= 0 {
			continue
		}
		if roll < outcome.Weight {
			if outcome.Type == "" {
				return nil
			}
			return []Item{NewItem(outcome.Type, rng)}
		}
		roll -= outcome.Weight
	}
	return nil
}

func (p *Player) AddItem(item Item) bool {
	if p == nil || len(p.Inventory) >= MaxInventory {
		return false
	}
	p.Inventory = append(p.Inventory, item)
	return true
}

func (p *Player) TakeItem(itemType ItemType) (Item, bool) {
	if p == nil {
		return Item{}, false
	}
	for i, item := range p.Inventory {
		if item.Type == itemType {
			removed := item
			p.Inventory = append(p.Inventory[:i], p.Inventory[i+1:]...)
			return removed, true
		}
	}
	return Item{}, false
}

func (p *Player) RemoveItem(itemType ItemType) bool {
	_, ok := p.TakeItem(itemType)
	return ok
}

func (p *Player) HasItem(itemType ItemType) bool {
	if p == nil {
		return false
	}
	for _, item := range p.Inventory {
		if item.Type == itemType {
			return true
		}
	}
	return false
}

func (p *Player) HasUsableKeycard() bool {
	if p == nil {
		return false
	}
	for _, item := range p.Inventory {
		if item.Type == ItemKeycard && item.Uses > 0 {
			return true
		}
	}
	return false
}

func (p *Player) ItemCount(itemType ItemType) int {
	if p == nil {
		return 0
	}
	total := 0
	for _, item := range p.Inventory {
		if item.Type == itemType {
			total += item.EffectiveCount()
		}
	}
	return total
}
