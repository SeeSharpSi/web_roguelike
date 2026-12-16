package match

import (
	"fmt"
	"sort"

	"seesharpsi/web_roguelike/game"
)

// LegalAction describes one action the viewer may lock in the current snapshot.
// The ID is stable for API clients and agent harnesses.
type LegalAction struct {
	ID     string
	Kind   ActionKind
	Label  string
	Action Action
}

// HostAction describes a host-only room operation available in the snapshot.
type HostAction struct {
	ID    string
	Label string
}

// LegalActions returns the lockable actions for the snapshot viewer, in a
// deterministic order. It mirrors validateActionLocked against the snapshot.
func LegalActions(snapshot Snapshot) []LegalAction {
	viewer := snapshot.Viewer
	if snapshot.Status != Active || !viewer.Player.Alive || viewer.Locked {
		return nil
	}
	pos := viewer.Player.Position
	room := snapshot.World.Rooms[pos]
	if room == nil {
		return nil
	}

	actions := make([]LegalAction, 0, 24)
	actions = append(actions, LegalAction{
		ID:     "wait",
		Kind:   ActionWait,
		Label:  "Wait",
		Action: Action{Kind: ActionWait},
	})

	directions := []struct {
		name   string
		option game.MoveOption
	}{
		{"north", snapshot.Moves.North},
		{"south", snapshot.Moves.South},
		{"east", snapshot.Moves.East},
		{"west", snapshot.Moves.West},
	}
	for _, direction := range directions {
		if !direction.option.Possible {
			continue
		}
		actions = append(actions, LegalAction{
			ID:     "move_" + direction.name,
			Kind:   ActionMove,
			Label:  "Move " + direction.name,
			Action: Action{Kind: ActionMove, Direction: direction.name},
		})
	}

	roomItemTypes := make(map[game.ItemType]bool)
	for _, item := range room.Items {
		roomItemTypes[item.Type] = true
	}
	if len(viewer.Player.Inventory) < game.MaxInventory {
		types := make([]string, 0, len(roomItemTypes))
		for itemType := range roomItemTypes {
			types = append(types, itemType)
		}
		sort.Strings(types)
		for _, itemType := range types {
			actions = append(actions, LegalAction{
				ID:     "pickup:" + itemType,
				Kind:   ActionPickup,
				Label:  "Pick up " + itemDisplayName(game.ItemType(itemType)),
				Action: Action{Kind: ActionPickup, Item: game.ItemType(itemType)},
			})
		}
	}

	inventoryTypes := make(map[game.ItemType]bool)
	for _, item := range viewer.Player.Inventory {
		inventoryTypes[item.Type] = true
	}
	types := make([]string, 0, len(inventoryTypes))
	for itemType := range inventoryTypes {
		types = append(types, itemType)
	}
	sort.Strings(types)
	if len(room.Items) < MaxRoomItems {
		for _, itemType := range types {
			actions = append(actions, LegalAction{
				ID:     "drop_item:" + itemType,
				Kind:   ActionDropItem,
				Label:  "Drop " + itemDisplayName(game.ItemType(itemType)),
				Action: Action{Kind: ActionDropItem, Item: game.ItemType(itemType)},
			})
		}
	}
	if viewer.Player.HasItem(game.ItemBandage) {
		actions = append(actions, LegalAction{
			ID:     "use_item:bandage",
			Kind:   ActionUseItem,
			Label:  "Use bandage on self",
			Action: Action{Kind: ActionUseItem, Item: game.ItemBandage},
		})
		for _, member := range snapshot.Players {
			if member.ID == viewer.ID || !member.Player.Alive || member.Player.Position != pos {
				continue
			}
			actions = append(actions, LegalAction{
				ID:    "use_item:bandage:player:" + member.ID,
				Kind:  ActionUseItem,
				Label: fmt.Sprintf("Use bandage on P%d %s", member.Seat, member.Player.Name),
				Action: Action{
					Kind:       ActionUseItem,
					Item:       game.ItemBandage,
					TargetKind: TargetPlayer,
					TargetID:   member.ID,
				},
			})
		}
	}
	if viewer.Player.HasItem(game.ItemCharge) {
		for _, direction := range compassDirections {
			wall, ok := wallForDirection(room, direction)
			if !ok || !chargeTargetsBarrier(*wall) {
				continue
			}
			target := "destructible wall"
			if wall.IsDoor() {
				target = "closed " + doorLabel(*wall)
			}
			actions = append(actions, LegalAction{
				ID:     "use_item:charge:" + direction,
				Kind:   ActionUseItem,
				Label:  fmt.Sprintf("Place charge on the %s %s", direction, target),
				Action: Action{Kind: ActionUseItem, Item: game.ItemCharge, Direction: direction},
			})
		}
	}
	for _, throwable := range []struct {
		item   game.ItemType
		action string
	}{{game.ItemClapper, "Throw"}, {game.ItemGrenade, "Throw"}} {
		if !viewer.Player.HasItem(throwable.item) {
			continue
		}
		for _, direction := range compassDirections {
			for distance := 1; distance <= 2; distance++ {
				if _, ok := snapshot.World.ThrowDestination(pos, direction, distance); !ok {
					continue
				}
				actions = append(actions, LegalAction{
					ID:     fmt.Sprintf("use_item:%s:%s:%d", throwable.item, direction, distance),
					Kind:   ActionUseItem,
					Label:  fmt.Sprintf("%s %s %s (%s)", throwable.action, itemDisplayName(throwable.item), direction, roomsLabel(distance)),
					Action: Action{Kind: ActionUseItem, Item: throwable.item, Direction: direction, Distance: distance},
				})
			}
		}
	}
	if viewer.Player.HasUsableKeycard() {
		for _, direction := range compassDirections {
			wall, ok := wallForDirection(room, direction)
			if !ok || !wall.IsDoor() || wall.Broken {
				continue
			}
			verb := "Open"
			if wall.Open {
				verb = "Close"
			}
			actions = append(actions, LegalAction{
				ID:     "use_item:keycard:" + direction,
				Kind:   ActionUseItem,
				Label:  fmt.Sprintf("%s the %s %s with key card", verb, direction, doorLabel(*wall)),
				Action: Action{Kind: ActionUseItem, Item: game.ItemKeycard, Direction: direction},
			})
		}
	}
	if maxRounds := maxReloadRounds(&viewer.Player, game.ItemRevolver, game.ItemAmmo38); maxRounds > 0 {
		for count := 1; count <= maxRounds; count++ {
			actions = append(actions, LegalAction{
				ID:    fmt.Sprintf("reload:%s:%s:%d", game.ItemAmmo38, game.ItemRevolver, count),
				Kind:  ActionReload,
				Label: fmt.Sprintf("Reload revolver with %s", roundsLabel(count)),
				Action: Action{
					Kind:   ActionReload,
					Item:   game.ItemAmmo38,
					Weapon: game.ItemRevolver,
					Count:  count,
				},
			})
		}
	}

	intruders := make([]game.Enemy, 0, len(snapshot.Intruders))
	for _, intruder := range snapshot.Intruders {
		if intruder.Alive && intruder.Position == pos {
			intruders = append(intruders, intruder)
		}
	}
	sort.Slice(intruders, func(i, j int) bool { return intruders[i].ID < intruders[j].ID })
	for _, intruder := range intruders {
		actions = append(actions, LegalAction{
			ID:    "attack:intruder:" + intruder.ID,
			Kind:  ActionAttack,
			Label: "Attack intruder " + intruder.ID,
			Action: Action{
				Kind:       ActionAttack,
				TargetKind: TargetIntruder,
				TargetID:   intruder.ID,
			},
		})
	}

	return actions
}

// FindLegalAction finds a legal action by its stable ID.
func FindLegalAction(snapshot Snapshot, id string) (LegalAction, bool) {
	for _, action := range LegalActions(snapshot) {
		if action.ID == id {
			return action, true
		}
	}
	return LegalAction{}, false
}

// HostActions returns the host-only room operations available to the viewer.
func HostActions(snapshot Snapshot) []HostAction {
	if snapshot.Viewer.ID == "" || snapshot.Viewer.ID != snapshot.HostPlayerID {
		return nil
	}
	switch snapshot.Status {
	case Lobby:
		return []HostAction{{ID: "start", Label: "Start game"}}
	case Active:
		actions := make([]HostAction, 0, 2)
		livingUnlocked := 0
		for _, participant := range snapshot.Players {
			if participant.ID == snapshot.Viewer.ID {
				continue
			}
			if participant.Player.Alive && !participant.Locked {
				livingUnlocked++
			}
		}
		if !snapshot.Viewer.Locked && snapshot.Viewer.Player.Alive {
			livingUnlocked++
		}
		if livingUnlocked > 0 {
			actions = append(actions, HostAction{ID: "resolve", Label: "Resolve waiting crew"})
		}
		actions = append(actions, HostAction{ID: "finish", Label: "Finish game"})
		return actions
	default:
		return nil
	}
}

func doorLabel(wall game.Wall) string {
	if wall.Type == game.WallHiddenDoor {
		return "hidden door"
	}
	return "door"
}

func itemDisplayName(itemType game.ItemType) string {
	return game.ItemName(itemType)
}
