package match

import (
	"fmt"

	"seesharpsi/web_roguelike/game"
)

// ArmedCharge is a charge placed during a round that detonates after the
// placer has had one turn to move away.
type ArmedCharge struct {
	Position      game.Pos
	Direction     string
	Damage        int
	ExplodesRound int
	OwnerID       string
	OwnerSeat     int
}

var compassDirections = []string{"north", "south", "east", "west"}

func chargeTargetsBarrier(wall game.Wall) bool {
	return wall.Type == game.WallDestructible || (wall.IsDoor() && !wall.Open && !wall.Broken)
}

func firstItemIndex(inventory []game.Item, itemType game.ItemType) int {
	for i, item := range inventory {
		if item.Type == itemType {
			return i
		}
	}
	return -1
}

func firstUsableKeycardIndex(inventory []game.Item) int {
	for i, item := range inventory {
		if item.Type == game.ItemKeycard && item.Uses > 0 {
			return i
		}
	}
	return -1
}

func ammoTypeForWeapon(weaponType game.ItemType) game.ItemType {
	if weaponType == game.ItemRevolver {
		return game.ItemAmmo38
	}
	return ""
}

// reloadCapacity returns the indexes of the first valid ammo stack and weapon
// with free capacity, plus the largest number of rounds that can be loaded in
// one reload action. It returns -1, -1, 0 when no reload is possible.
func reloadCapacity(player *game.Player, weaponType, ammoType game.ItemType) (ammoIdx, weaponIdx, capacity int) {
	ammoIdx, weaponIdx = -1, -1
	if player == nil {
		return -1, -1, 0
	}
	weaponCapacity := game.WeaponCapacity(weaponType)
	if weaponCapacity <= 0 || ammoTypeForWeapon(weaponType) != ammoType {
		return -1, -1, 0
	}
	for i, item := range player.Inventory {
		if item.Type != ammoType || item.EffectiveCount() <= 0 {
			continue
		}
		ammoIdx = i
		break
	}
	for i, item := range player.Inventory {
		if item.Type != weaponType {
			continue
		}
		loaded := item.Loaded
		if loaded < 0 {
			loaded = 0
		}
		if loaded < weaponCapacity {
			weaponIdx = i
			break
		}
	}
	if ammoIdx < 0 || weaponIdx < 0 {
		return -1, -1, 0
	}
	ammoCount := player.Inventory[ammoIdx].EffectiveCount()
	loaded := player.Inventory[weaponIdx].Loaded
	if loaded < 0 {
		loaded = 0
	}
	capacity = weaponCapacity - loaded
	if ammoCount < capacity {
		capacity = ammoCount
	}
	return ammoIdx, weaponIdx, capacity
}

func maxReloadRounds(player *game.Player, weaponType, ammoType game.ItemType) int {
	_, _, capacity := reloadCapacity(player, weaponType, ammoType)
	return capacity
}

func throwDistance(action Action) int {
	if action.Distance == 0 {
		return 1
	}
	return action.Distance
}

func roomsLabel(count int) string {
	if count == 1 {
		return "1 room"
	}
	return fmt.Sprintf("%d rooms", count)
}

func roundsLabel(count int) string {
	if count == 1 {
		return "1 round"
	}
	return fmt.Sprintf("%d rounds", count)
}

func (room *match) participantByIDLocked(id string) *participant {
	if id == "" {
		return nil
	}
	return room.players[id]
}

func (room *match) setOutcomeLocked(member *participant, outcome string) {
	if member == nil {
		return
	}
	member.lastOutcome = outcome
	member.lastOutcomeRound = room.round
}

func (room *match) applyAreaDamageLocked(pos game.Pos, damage int, source *participant, cause string) {
	if damage <= 0 {
		return
	}
	for _, member := range room.orderedParticipantsLocked() {
		if !member.player.Alive || member.player.Position != pos {
			continue
		}
		member.player.Health -= damage
		room.appendLogLocked(fmt.Sprintf("Seat %d took %d damage from the %s.", member.Seat, damage, cause))
		if member.player.Health <= 0 {
			member.player.Health = 0
			member.player.Alive = false
			room.setOutcomeLocked(member, fmt.Sprintf("Died in the %s explosion.", cause))
			room.appendLogLocked(fmt.Sprintf("Seat %d died.", member.Seat))
		}
	}
	for i := range room.intruders {
		enemy := &room.intruders[i]
		if !enemy.Alive || enemy.Position != pos {
			continue
		}
		enemy.Health -= damage
		if enemy.Health < 0 {
			enemy.Health = 0
		}
		if enemy.Health <= 0 {
			enemy.Alive = false
			room.appendLogLocked("An intruder died.")
			if source != nil {
				source.player.IntrudersKilled++
			}
		}
	}
}

func (room *match) detonateArmedChargesLocked() {
	if len(room.armedCharges) == 0 {
		return
	}
	remaining := make([]ArmedCharge, 0, len(room.armedCharges))
	for _, charge := range room.armedCharges {
		if charge.ExplodesRound > room.round {
			remaining = append(remaining, charge)
			continue
		}
		room.world.BreakBarrier(charge.Position, charge.Direction)
		room.addNoiseLocked(charge.Position, game.ChargeExplosionNoise)
		room.appendLogLocked(fmt.Sprintf("A charge exploded on the %s side.", charge.Direction))
		var source *participant
		if charge.OwnerID != "" {
			source = room.players[charge.OwnerID]
		}
		room.applyAreaDamageLocked(charge.Position, charge.Damage, source, "charge")
	}
	room.armedCharges = remaining
}

func (room *match) useBandageLocked(actor *participant, action Action) {
	itemIndex := firstItemIndex(actor.player.Inventory, game.ItemBandage)
	if itemIndex < 0 {
		room.setOutcomeLocked(actor, "Failed to use bandage: item not held.")
		room.appendLogLocked(fmt.Sprintf("Seat %d failed to use a bandage.", actor.Seat))
		return
	}
	var target *participant
	switch {
	case action.TargetKind == "" && action.TargetID == "":
		target = actor
	case action.TargetKind == TargetPlayer && action.TargetID != "":
		target = room.participantByIDLocked(action.TargetID)
	default:
		room.setOutcomeLocked(actor, "Failed to use bandage: invalid target.")
		room.appendLogLocked(fmt.Sprintf("Seat %d failed to use a bandage.", actor.Seat))
		return
	}
	if target == nil || !target.player.Alive || target.player.Position != actor.player.Position {
		room.setOutcomeLocked(actor, "Failed to use bandage: target must be a living player in this room.")
		room.appendLogLocked(fmt.Sprintf("Seat %d failed to use a bandage.", actor.Seat))
		return
	}
	bandage := actor.player.Inventory[itemIndex]
	actor.player.Inventory = append(actor.player.Inventory[:itemIndex], actor.player.Inventory[itemIndex+1:]...)
	heal := bandage.EffectivePower()
	target.player.Health += heal
	if target.player.Health > 100 {
		target.player.Health = 100
	}
	if target == actor {
		room.setOutcomeLocked(actor, fmt.Sprintf("Used bandage on self; healed %d health (HP %d/100).", heal, target.player.Health))
		room.appendLogLocked(fmt.Sprintf("Seat %d used a bandage and healed %d health.", actor.Seat, heal))
	} else {
		room.setOutcomeLocked(actor, fmt.Sprintf("Used bandage on Seat %d; healed %d health (HP %d/100).", target.Seat, heal, target.player.Health))
		room.appendLogLocked(fmt.Sprintf("Seat %d used a bandage on Seat %d, healing %d health.", actor.Seat, target.Seat, heal))
	}
}

func (room *match) placeChargeLocked(actor *participant, action Action) {
	itemIndex := firstItemIndex(actor.player.Inventory, game.ItemCharge)
	if itemIndex < 0 {
		room.setOutcomeLocked(actor, "Failed to place charge: item not held.")
		room.appendLogLocked(fmt.Sprintf("Seat %d failed to place a charge.", actor.Seat))
		return
	}
	wall, ok := room.world.WallAt(actor.player.Position, action.Direction)
	if !ok || !chargeTargetsBarrier(wall) {
		room.setOutcomeLocked(actor, "Failed to place charge: target is not a closed unbroken door or destructible wall.")
		room.appendLogLocked(fmt.Sprintf("Seat %d failed to place a charge.", actor.Seat))
		return
	}
	charge := actor.player.Inventory[itemIndex]
	actor.player.Inventory = append(actor.player.Inventory[:itemIndex], actor.player.Inventory[itemIndex+1:]...)
	room.armedCharges = append(room.armedCharges, ArmedCharge{
		Position:      actor.player.Position,
		Direction:     action.Direction,
		Damage:        charge.EffectivePower(),
		ExplodesRound: room.round + 1,
		OwnerID:       actor.id,
		OwnerSeat:     actor.Seat,
	})
	room.setOutcomeLocked(actor, fmt.Sprintf("Armed charge on the %s side; it explodes after the next round's movement.", action.Direction))
	room.appendLogLocked(fmt.Sprintf("Seat %d armed a charge on the %s side.", actor.Seat, action.Direction))
}

func (room *match) useClapperLocked(actor *participant, action Action) {
	itemIndex := firstItemIndex(actor.player.Inventory, game.ItemClapper)
	if itemIndex < 0 {
		room.setOutcomeLocked(actor, "Failed to throw clapper: item not held.")
		room.appendLogLocked(fmt.Sprintf("Seat %d failed to throw a clapper.", actor.Seat))
		return
	}
	distance := throwDistance(action)
	destination, ok := room.world.ThrowDestination(actor.player.Position, action.Direction, distance)
	if !ok {
		room.setOutcomeLocked(actor, "Failed to throw clapper: path blocked or out of range.")
		room.appendLogLocked(fmt.Sprintf("Seat %d failed to throw a clapper.", actor.Seat))
		return
	}
	actor.player.Inventory = append(actor.player.Inventory[:itemIndex], actor.player.Inventory[itemIndex+1:]...)
	room.addNoiseLocked(destination, game.ClapperNoise)
	room.setOutcomeLocked(actor, fmt.Sprintf("Threw clapper %s (%s) to (%d, %d).", action.Direction, roomsLabel(distance), destination.X, destination.Y))
	room.appendLogLocked(fmt.Sprintf("Seat %d threw a clapper %s (%s).", actor.Seat, action.Direction, roomsLabel(distance)))
}

func (room *match) throwGrenadeLocked(actor *participant, action Action) {
	itemIndex := firstItemIndex(actor.player.Inventory, game.ItemGrenade)
	if itemIndex < 0 {
		room.setOutcomeLocked(actor, "Failed to throw grenade: item not held.")
		room.appendLogLocked(fmt.Sprintf("Seat %d failed to throw a grenade.", actor.Seat))
		return
	}
	distance := throwDistance(action)
	destination, ok := room.world.ThrowDestination(actor.player.Position, action.Direction, distance)
	if !ok {
		room.setOutcomeLocked(actor, "Failed to throw grenade: path blocked or out of range.")
		room.appendLogLocked(fmt.Sprintf("Seat %d failed to throw a grenade.", actor.Seat))
		return
	}
	grenade := actor.player.Inventory[itemIndex]
	actor.player.Inventory = append(actor.player.Inventory[:itemIndex], actor.player.Inventory[itemIndex+1:]...)
	room.addNoiseLocked(destination, game.GrenadeNoise)
	room.setOutcomeLocked(actor, fmt.Sprintf("Threw grenade %s (%s); it exploded at (%d, %d).", action.Direction, roomsLabel(distance), destination.X, destination.Y))
	room.appendLogLocked(fmt.Sprintf("Seat %d threw a grenade %s (%s).", actor.Seat, action.Direction, roomsLabel(distance)))
	room.appendLogLocked(fmt.Sprintf("A grenade exploded at (%d, %d).", destination.X, destination.Y))
	room.applyAreaDamageLocked(destination, grenade.EffectivePower(), actor, "grenade")
}

func (room *match) useKeycardLocked(actor *participant, action Action) {
	itemIndex := firstUsableKeycardIndex(actor.player.Inventory)
	if itemIndex < 0 {
		room.setOutcomeLocked(actor, "Failed to use key card: no usable key card.")
		room.appendLogLocked(fmt.Sprintf("Seat %d failed to use a key card.", actor.Seat))
		return
	}
	wall, ok := room.world.WallAt(actor.player.Position, action.Direction)
	if !ok || !wall.IsDoor() || wall.Broken {
		room.setOutcomeLocked(actor, "Failed to use key card: target is not an unbroken adjacent door.")
		room.appendLogLocked(fmt.Sprintf("Seat %d failed to use a key card.", actor.Seat))
		return
	}
	open, toggled := room.world.ToggleDoor(actor.player.Position, action.Direction)
	if !toggled {
		room.setOutcomeLocked(actor, "Failed to use key card: door could not be toggled.")
		room.appendLogLocked(fmt.Sprintf("Seat %d failed to use a key card.", actor.Seat))
		return
	}
	actor.player.Inventory[itemIndex].Uses--
	if open {
		room.setOutcomeLocked(actor, fmt.Sprintf("Opened the %s door with key card (%d uses remaining).", action.Direction, actor.player.Inventory[itemIndex].Uses))
		room.appendLogLocked(fmt.Sprintf("Seat %d opened the %s door.", actor.Seat, action.Direction))
	} else {
		room.setOutcomeLocked(actor, fmt.Sprintf("Closed the %s door with key card (%d uses remaining).", action.Direction, actor.player.Inventory[itemIndex].Uses))
		room.appendLogLocked(fmt.Sprintf("Seat %d closed the %s door.", actor.Seat, action.Direction))
	}
}

func (room *match) reloadWeaponLocked(actor *participant, action Action) {
	ammoIdx, weaponIdx, capacity := reloadCapacity(&actor.player, action.Weapon, action.Item)
	if ammoIdx < 0 || weaponIdx < 0 || action.Count < 1 || action.Count > capacity {
		room.setOutcomeLocked(actor, "Failed to reload: no compatible weapon/ammo or invalid round count.")
		room.appendLogLocked(fmt.Sprintf("Seat %d failed to reload.", actor.Seat))
		return
	}
	count := action.Count
	inventory := actor.player.Inventory
	ammoCount := inventory[ammoIdx].EffectiveCount()
	loaded := inventory[weaponIdx].Loaded
	if loaded < 0 {
		loaded = 0
	}
	inventory[weaponIdx].Loaded = loaded + count
	if count >= ammoCount {
		inventory = append(inventory[:ammoIdx], inventory[ammoIdx+1:]...)
		if weaponIdx > ammoIdx {
			weaponIdx--
		}
	} else {
		inventory[ammoIdx].Count = ammoCount - count
	}
	actor.player.Inventory = inventory
	loadedAfter := loaded + count
	room.setOutcomeLocked(actor, fmt.Sprintf("Reloaded %s with %d round(s) (loaded %d/%d).", game.ItemName(action.Weapon), count, loadedAfter, game.WeaponCapacity(action.Weapon)))
	room.appendLogLocked(fmt.Sprintf("Seat %d reloaded a %s with %d round(s).", actor.Seat, game.ItemName(action.Weapon), count))
}
