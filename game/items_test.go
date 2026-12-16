package game

import (
	"math/rand/v2"
	"testing"
)

func TestInventoryAddRemoveCapacity(t *testing.T) {
	var p Player
	if p.HasItem(ItemBandage) {
		t.Fatal("empty inventory reports item")
	}
	if p.RemoveItem(ItemBandage) {
		t.Fatal("removed item from empty inventory")
	}
	if !p.AddItem(Item{Type: ItemBandage}) {
		t.Fatal("failed to add first item")
	}
	if !p.AddItem(Item{Type: ItemCharge}) {
		t.Fatal("failed to add second item")
	}
	if !p.AddItem(Item{Type: ItemBandage}) {
		t.Fatal("failed to add third item")
	}
	if !p.HasItem(ItemBandage) || !p.HasItem(ItemCharge) || p.HasItem(ItemKeycard) {
		t.Fatalf("unexpected inventory contents: %+v", p.Inventory)
	}

	for len(p.Inventory) < MaxInventory {
		if !p.AddItem(Item{Type: ItemClapper}) {
			t.Fatalf("failed to fill inventory at length %d", len(p.Inventory))
		}
	}
	if p.AddItem(Item{Type: ItemKeycard}) {
		t.Fatal("added item beyond MaxInventory")
	}
	if len(p.Inventory) != MaxInventory {
		t.Fatalf("inventory length = %d, want %d", len(p.Inventory), MaxInventory)
	}

	if !p.RemoveItem(ItemBandage) {
		t.Fatal("failed to remove matching item")
	}
	if len(p.Inventory) != MaxInventory-1 {
		t.Fatalf("inventory length after removal = %d, want %d", len(p.Inventory), MaxInventory-1)
	}
	if p.HasItem(ItemKeycard) {
		t.Fatal("failed addition beyond capacity appeared in inventory")
	}
	if !p.RemoveItem(ItemBandage) {
		t.Fatal("failed to remove second matching item")
	}
	if p.HasItem(ItemBandage) {
		t.Fatal("item still present after removing all occurrences")
	}
	if p.RemoveItem(ItemBandage) {
		t.Fatal("removed missing item type")
	}
	if !p.AddItem(Item{Type: ItemKeycard}) {
		t.Fatal("failed to add after freeing capacity")
	}
}

func TestInventoryNilPlayerMethods(t *testing.T) {
	var p *Player
	if p.AddItem(Item{Type: ItemBandage}) || p.RemoveItem(ItemBandage) || p.HasItem(ItemBandage) || p.HasUsableKeycard() || p.ItemCount(ItemAmmo38) != 0 {
		t.Fatal("nil player inventory methods should report false/zero")
	}
}

func TestItemEffectConstants(t *testing.T) {
	if MaxInventory != 6 || MoveNoise != 1 || AttackNoise != 2 || ChargeExplosionNoise != 5 || ClapperNoise != 5 || GrenadeNoise != 8 ||
		BandageHealMin != 15 || BandageHealMax != 20 || ChargeDamageMin != 15 || ChargeDamageMax != 30 ||
		GrenadeDamageMin != 25 || GrenadeDamageMax != 30 || AmmoStackMin != 4 || AmmoStackMax != 7 ||
		KeycardUsesMin != 2 || KeycardUsesMax != 5 || RevolverCapacity != 6 {
		t.Fatal("unexpected item constants")
	}
}

func TestNewItemRollsPerInstanceRanges(t *testing.T) {
	rng := rand.New(rand.NewPCG(7, 11))
	checks := []struct {
		itemType ItemType
		check    func(Item) int
		min, max int
	}{
		{ItemBandage, func(i Item) int { return i.Power }, BandageHealMin, BandageHealMax},
		{ItemCharge, func(i Item) int { return i.Power }, ChargeDamageMin, ChargeDamageMax},
		{ItemGrenade, func(i Item) int { return i.Power }, GrenadeDamageMin, GrenadeDamageMax},
		{ItemAmmo38, func(i Item) int { return i.Count }, AmmoStackMin, AmmoStackMax},
		{ItemKeycard, func(i Item) int { return i.Uses }, KeycardUsesMin, KeycardUsesMax},
	}
	for _, check := range checks {
		seen := make(map[int]bool)
		for i := 0; i < 256; i++ {
			item := NewItem(check.itemType, rng)
			value := check.check(item)
			if value < check.min || value > check.max {
				t.Fatalf("%s value = %d, want %d..%d", check.itemType, value, check.min, check.max)
			}
			seen[value] = true
		}
		if len(seen) < 2 {
			t.Fatalf("%s rolled a single value only: %v", check.itemType, seen)
		}
	}
	revolver := NewItem(ItemRevolver, rng)
	if revolver.Loaded != 0 || WeaponCapacity(ItemRevolver) != RevolverCapacity {
		t.Fatalf("revolver = %+v", revolver)
	}
}

func TestItemHelpersAndDescriptions(t *testing.T) {
	bandage := Item{Type: ItemBandage, Power: 17}
	if bandage.EffectivePower() != 17 || (Item{Type: ItemBandage}).EffectivePower() != BandageHealMin {
		t.Fatal("bandage effective power fallback failed")
	}
	ammo := Item{Type: ItemAmmo38, Count: 5}
	if ammo.EffectiveCount() != 5 || (Item{Type: ItemAmmo38}).EffectiveCount() != 1 {
		t.Fatal("ammo effective count failed")
	}
	keycard := Item{Type: ItemKeycard, Uses: 3}
	if ItemDescription(keycard) == "" || ItemDescription(Item{Type: ItemKeycard, Uses: 0}) == "" {
		t.Fatal("keycard description missing")
	}
	for _, itemType := range []ItemType{ItemBandage, ItemCharge, ItemClapper, ItemAmmo38, ItemKeycard, ItemGrenade, ItemRevolver} {
		if ItemName(itemType) == "" || ItemDescription(NewItem(itemType, rand.New(rand.NewPCG(1, 2)))) == "" {
			t.Fatalf("missing name/description for %s", itemType)
		}
	}
	var p Player
	p.Inventory = []Item{{Type: ItemKeycard, Uses: 0}, {Type: ItemKeycard, Uses: 2}, {Type: ItemAmmo38, Count: 5}}
	if !p.HasUsableKeycard() || p.ItemCount(ItemAmmo38) != 5 {
		t.Fatal("usable keycard/ammo helper wrong")
	}
	p.Inventory = []Item{{Type: ItemKeycard, Uses: 0}}
	if p.HasUsableKeycard() {
		t.Fatal("zero-use keycard reported usable")
	}
}

func TestRandomItemSpawnWeightsProduceAllTypes(t *testing.T) {
	rng := rand.New(rand.NewPCG(13, 17))
	seen := map[ItemType]bool{}
	empty := 0
	for i := 0; i < 4000; i++ {
		items := randomItems(rng)
		if len(items) == 0 {
			empty++
			continue
		}
		if len(items) != 1 {
			t.Fatalf("randomItems returned %d items", len(items))
		}
		seen[items[0].Type] = true
	}
	if empty == 0 || empty == 4000 {
		t.Fatalf("empty outcome not mixed: %d", empty)
	}
	for _, itemType := range []ItemType{ItemBandage, ItemCharge, ItemClapper, ItemAmmo38, ItemKeycard, ItemGrenade, ItemRevolver} {
		if !seen[itemType] {
			t.Fatalf("spawn weights never produced %s", itemType)
		}
	}
}
