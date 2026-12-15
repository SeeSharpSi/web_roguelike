package game

import "testing"

func TestInventoryAddRemoveCapacity(t *testing.T) {
	var p Player
	if p.HasItem(ItemMedGel) {
		t.Fatal("empty inventory reports item")
	}
	if p.RemoveItem(ItemMedGel) {
		t.Fatal("removed item from empty inventory")
	}
	if !p.AddItem(Item{Type: ItemMedGel}) {
		t.Fatal("failed to add first item")
	}
	if !p.AddItem(Item{Type: ItemCharge}) {
		t.Fatal("failed to add second item")
	}
	if !p.AddItem(Item{Type: ItemMedGel}) {
		t.Fatal("failed to add third item")
	}
	if !p.HasItem(ItemMedGel) || !p.HasItem(ItemCharge) || p.HasItem(ItemKeycard) {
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

	if !p.RemoveItem(ItemMedGel) {
		t.Fatal("failed to remove matching item")
	}
	if len(p.Inventory) != MaxInventory-1 {
		t.Fatalf("inventory length after removal = %d, want %d", len(p.Inventory), MaxInventory-1)
	}
	if p.HasItem(ItemKeycard) {
		t.Fatal("failed addition beyond capacity appeared in inventory")
	}
	if !p.RemoveItem(ItemMedGel) {
		t.Fatal("failed to remove second matching item")
	}
	if p.HasItem(ItemMedGel) {
		t.Fatal("item still present after removing all occurrences")
	}
	if p.RemoveItem(ItemMedGel) {
		t.Fatal("removed missing item type")
	}
	if !p.AddItem(Item{Type: ItemKeycard}) {
		t.Fatal("failed to add after freeing capacity")
	}
}

func TestInventoryNilPlayerMethods(t *testing.T) {
	var p *Player
	if p.AddItem(Item{Type: ItemMedGel}) || p.RemoveItem(ItemMedGel) || p.HasItem(ItemMedGel) {
		t.Fatal("nil player inventory methods should report false")
	}
}

func TestItemEffectConstants(t *testing.T) {
	if MaxInventory != 6 || HealAmount != 25 || MoveNoise != 1 || AttackNoise != 2 || ChargeNoise != 3 || ClapperNoise != 5 || ChargeDamage != 100 {
		t.Fatalf("unexpected item constants: max=%d heal=%d move=%d attack=%d charge=%d clapper=%d damage=%d",
			MaxInventory, HealAmount, MoveNoise, AttackNoise, ChargeNoise, ClapperNoise, ChargeDamage)
	}
}
