package match

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"seesharpsi/web_roguelike/game"
)

type ActionKind string

const (
	ActionMove     ActionKind = "move"
	ActionWait     ActionKind = "wait"
	ActionPickup   ActionKind = "pickup"
	ActionDropItem ActionKind = "drop_item"
	ActionUseItem  ActionKind = "use_item"
	ActionAttack   ActionKind = "attack"
	ActionReload   ActionKind = "reload"
)

type TargetKind string

const (
	// TargetPlayer is reserved and rejected for direct attacks. Players cannot
	// directly target other players; future area-of-effect items are the only
	// permitted exception and must not be target-specific.
	TargetPlayer   TargetKind = "player"
	TargetIntruder TargetKind = "intruder"
)

type Action struct {
	Kind       ActionKind
	Direction  string
	Item       game.ItemType
	Weapon     game.ItemType
	Distance   int
	Count      int
	TargetKind TargetKind
	TargetID   string
}

var (
	ErrInvalidAction = errors.New("invalid action")
	ErrInvalidMove   = ErrInvalidAction
	ErrAlreadyLocked = errors.New("action already locked")
)

const (
	DefaultMaxRounds = 20
	MaxRoomItems     = 6
	maxLogEntries    = 40
)

func normalizeAction(action Action) Action {
	action.Kind = ActionKind(strings.ToLower(strings.TrimSpace(string(action.Kind))))
	action.Direction = strings.ToLower(strings.TrimSpace(action.Direction))
	action.Item = game.ItemType(strings.TrimSpace(string(action.Item)))
	action.Weapon = game.ItemType(strings.TrimSpace(string(action.Weapon)))
	action.TargetKind = TargetKind(strings.ToLower(strings.TrimSpace(string(action.TargetKind))))
	action.TargetID = strings.TrimSpace(action.TargetID)
	if action.Kind == ActionReload && action.Weapon == "" {
		action.Weapon = game.ItemRevolver
	}
	if action.Kind == ActionUseItem && action.Distance == 0 &&
		(action.Item == game.ItemClapper || action.Item == game.ItemGrenade) {
		action.Distance = 1
	}
	return action
}

func directionNeighbor(pos game.Pos, direction string) (game.Pos, bool) {
	switch direction {
	case "north":
		return game.Pos{X: pos.X, Y: pos.Y + 1}, true
	case "south":
		return game.Pos{X: pos.X, Y: pos.Y - 1}, true
	case "east":
		return game.Pos{X: pos.X + 1, Y: pos.Y}, true
	case "west":
		return game.Pos{X: pos.X - 1, Y: pos.Y}, true
	default:
		return pos, false
	}
}

func moveOptionForDirection(moves game.PossibleMoves, direction string) (game.MoveOption, bool) {
	switch direction {
	case "north":
		return moves.North, true
	case "south":
		return moves.South, true
	case "east":
		return moves.East, true
	case "west":
		return moves.West, true
	default:
		return game.MoveOption{}, false
	}
}

func wallForDirection(room *game.Room, direction string) (*game.Wall, bool) {
	if room == nil {
		return nil, false
	}
	switch direction {
	case "north":
		return &room.NWall, true
	case "south":
		return &room.SWall, true
	case "east":
		return &room.EWall, true
	case "west":
		return &room.WWall, true
	default:
		return nil, false
	}
}

func (room *match) appendLogLocked(entry string) {
	room.log = append(room.log, entry)
	if len(room.log) > maxLogEntries {
		room.log = append([]string(nil), room.log[len(room.log)-maxLogEntries:]...)
	}
}

func (room *match) addNoiseLocked(pos game.Pos, amount int) {
	if amount <= 0 {
		return
	}
	if room.noise == nil {
		room.noise = make(map[game.Pos]int)
	}
	room.noise[pos] += amount
}

func (room *match) decayNoiseLocked() {
	for pos, amount := range room.noise {
		if amount <= 1 {
			delete(room.noise, pos)
			continue
		}
		room.noise[pos] = amount - 1
	}
}

func (room *match) nonStartRoomsFarthestFirstLocked() []game.Pos {
	type candidate struct {
		pos      game.Pos
		distance int
	}
	candidates := make([]candidate, 0, len(room.world.Rooms))
	for pos, roomAt := range room.world.Rooms {
		if roomAt == nil || pos == room.world.StartPos {
			continue
		}
		distance := absInt(pos.X-room.world.StartPos.X) + absInt(pos.Y-room.world.StartPos.Y)
		candidates = append(candidates, candidate{pos: pos, distance: distance})
	}
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].distance != candidates[j].distance {
			return candidates[i].distance > candidates[j].distance
		}
		if candidates[i].pos.X != candidates[j].pos.X {
			return candidates[i].pos.X < candidates[j].pos.X
		}
		return candidates[i].pos.Y < candidates[j].pos.Y
	})
	positions := make([]game.Pos, len(candidates))
	for i, candidate := range candidates {
		positions[i] = candidate.pos
	}
	return positions
}

func absInt(value int) int {
	if value < 0 {
		return -value
	}
	return value
}

func (room *match) spawnIntrudersLocked(ordered []*participant) {
	if len(ordered) == 0 {
		return
	}
	count := 1 + (len(ordered)-1)/2
	candidates := room.nonStartRoomsFarthestFirstLocked()
	if count > len(candidates) {
		count = len(candidates)
	}
	seats := make([]int, 0, len(ordered))
	for _, member := range ordered {
		seats = append(seats, member.Seat)
	}
	for i := 0; i < count; i++ {
		room.intruders = append(room.intruders, game.NewRandomEnemy(fmt.Sprintf("intruder-%d", i+1), candidates[i], seats, room.rng))
	}
}

func (room *match) shortestPassableDistanceLocked(from, to game.Pos) (int, bool) {
	if room.world.Rooms[from] == nil || room.world.Rooms[to] == nil {
		return 0, false
	}
	if from == to {
		return 0, true
	}
	type queued struct {
		pos      game.Pos
		distance int
	}
	visited := map[game.Pos]bool{from: true}
	queue := []queued{{pos: from}}
	for head := 0; head < len(queue); head++ {
		current := queue[head]
		moves := room.world.GetPossibleMoves(current.pos)
		neighbors := []struct {
			pos    game.Pos
			option game.MoveOption
		}{
			{game.Pos{X: current.pos.X, Y: current.pos.Y + 1}, moves.North},
			{game.Pos{X: current.pos.X, Y: current.pos.Y - 1}, moves.South},
			{game.Pos{X: current.pos.X + 1, Y: current.pos.Y}, moves.East},
			{game.Pos{X: current.pos.X - 1, Y: current.pos.Y}, moves.West},
		}
		for _, neighbor := range neighbors {
			if !neighbor.option.Possible || room.world.Rooms[neighbor.pos] == nil || visited[neighbor.pos] {
				continue
			}
			if neighbor.pos == to {
				return current.distance + 1, true
			}
			visited[neighbor.pos] = true
			queue = append(queue, queued{pos: neighbor.pos, distance: current.distance + 1})
		}
	}
	return 0, false
}

func (room *match) ensureKeycardLocked() {
	needed := false
	for _, member := range room.players {
		if member.player.Role.Kind == game.RoleFindKeycard {
			needed = true
			break
		}
	}
	if !needed {
		return
	}
	for _, roomAt := range room.world.Rooms {
		if roomAt == nil {
			continue
		}
		for _, item := range roomAt.Items {
			if item.Type == game.ItemKeycard {
				return
			}
		}
	}
	type candidate struct {
		pos      game.Pos
		distance int
	}
	candidates := make([]candidate, 0, len(room.world.Rooms))
	for pos, roomAt := range room.world.Rooms {
		if roomAt == nil || pos == room.world.StartPos {
			continue
		}
		distance, reachable := room.shortestPassableDistanceLocked(room.world.StartPos, pos)
		if !reachable {
			continue
		}
		candidates = append(candidates, candidate{pos: pos, distance: distance})
	}
	targetPos := room.world.StartPos
	if len(candidates) > 0 {
		sort.Slice(candidates, func(i, j int) bool {
			if candidates[i].distance != candidates[j].distance {
				return candidates[i].distance < candidates[j].distance
			}
			if candidates[i].pos.X != candidates[j].pos.X {
				return candidates[i].pos.X < candidates[j].pos.X
			}
			return candidates[i].pos.Y < candidates[j].pos.Y
		})
		targetPos = candidates[0].pos
		for _, current := range candidates {
			if current.distance <= DefaultMaxRounds-1 {
				targetPos = current.pos
				break
			}
		}
	}
	target := room.world.Rooms[targetPos]
	if target == nil {
		return
	}
	target.Items = append(target.Items, game.NewItem(game.ItemKeycard, room.rng))
}

func (room *match) validateActionLocked(actor *participant, action Action) error {
	if actor == nil || !actor.player.Alive {
		return ErrInvalidAction
	}
	position := actor.player.Position
	currentRoom := room.world.Rooms[position]
	switch action.Kind {
	case ActionMove:
		neighbor, ok := directionNeighbor(position, action.Direction)
		if !ok {
			return ErrInvalidAction
		}
		option, ok := moveOptionForDirection(room.world.GetPossibleMoves(position), action.Direction)
		if !ok || !option.Possible || room.world.Rooms[neighbor] == nil {
			return ErrInvalidAction
		}
		return nil
	case ActionWait:
		return nil
	case ActionPickup:
		if action.Item == "" || currentRoom == nil || len(actor.player.Inventory) >= game.MaxInventory {
			return ErrInvalidAction
		}
		for _, item := range currentRoom.Items {
			if item.Type == action.Item {
				return nil
			}
		}
		return ErrInvalidAction
	case ActionDropItem:
		if action.Item == "" || !actor.player.HasItem(action.Item) || currentRoom == nil || len(currentRoom.Items) >= MaxRoomItems {
			return ErrInvalidAction
		}
		return nil
	case ActionUseItem:
		if action.Item == "" || !actor.player.HasItem(action.Item) {
			return ErrInvalidAction
		}
		switch action.Item {
		case game.ItemBandage:
			if action.TargetKind == "" && action.TargetID == "" {
				return nil
			}
			if action.TargetKind != TargetPlayer || action.TargetID == "" {
				return ErrInvalidAction
			}
			for _, member := range room.players {
				if member.id == action.TargetID {
					if member.player.Alive && member.player.Position == position {
						return nil
					}
					return ErrInvalidAction
				}
			}
			return ErrInvalidAction
		case game.ItemCharge:
			wall, ok := wallForDirection(currentRoom, action.Direction)
			if !ok || !chargeTargetsBarrier(*wall) {
				return ErrInvalidAction
			}
			return nil
		case game.ItemClapper, game.ItemGrenade:
			distance := throwDistance(action)
			if distance < 1 || distance > 2 {
				return ErrInvalidAction
			}
			if _, ok := room.world.ThrowDestination(position, action.Direction, distance); !ok {
				return ErrInvalidAction
			}
			return nil
		case game.ItemKeycard:
			if firstUsableKeycardIndex(actor.player.Inventory) < 0 {
				return ErrInvalidAction
			}
			wall, ok := wallForDirection(currentRoom, action.Direction)
			if !ok || !wall.IsDoor() || wall.Broken {
				return ErrInvalidAction
			}
			return nil
		default:
			return ErrInvalidAction
		}
	case ActionReload:
		if action.Weapon == "" || action.Item == "" || action.Count < 1 {
			return ErrInvalidAction
		}
		if maxReloadRounds(&actor.player, action.Weapon, action.Item) < action.Count {
			return ErrInvalidAction
		}
		return nil
	case ActionAttack:
		if action.TargetID == "" || action.TargetKind != TargetIntruder {
			return ErrInvalidAction
		}
		for i := range room.intruders {
			intruder := &room.intruders[i]
			if intruder.ID == action.TargetID {
				if !intruder.Alive || intruder.Position != position {
					return ErrInvalidAction
				}
				return nil
			}
		}
		return ErrInvalidAction
	default:
		return ErrInvalidAction
	}
}

func (room *match) allLivingLockedLocked() bool {
	for _, member := range room.players {
		if member.player.Alive && member.locked == nil {
			return false
		}
	}
	return true
}

// SubmitAction locks one action for the session-bound living participant.
// When every living participant is locked, the round resolves atomically.
func (r *Registry) SubmitAction(code, sessionID string, action Action) (Snapshot, error) {
	room, err := r.room(code)
	if err != nil {
		return Snapshot{}, err
	}
	room.mutex.Lock()
	defer room.mutex.Unlock()
	if room.status == Closed {
		return Snapshot{}, ErrClosed
	}
	actor := room.participantForSessionLocked(sessionID)
	if actor == nil {
		return Snapshot{}, ErrNotMember
	}
	if room.status != Active {
		return Snapshot{}, ErrNotActive
	}
	if actor.locked != nil {
		return Snapshot{}, ErrAlreadyLocked
	}
	action = normalizeAction(action)
	if err := room.validateActionLocked(actor, action); err != nil {
		return Snapshot{}, err
	}
	stored := action
	actor.locked = &stored
	if room.allLivingLockedLocked() {
		room.resolveRoundLocked()
	}
	room.revision++
	room.notifyChangedLocked()
	room.lastActivity = time.Now()
	return room.snapshotLocked(actor), nil
}

// ResolvePending fills every missing living action with wait and resolves the
// round. Only the host may call it while the match is active.
func (r *Registry) ResolvePending(code, sessionID string) (Snapshot, error) {
	room, err := r.room(code)
	if err != nil {
		return Snapshot{}, err
	}
	room.mutex.Lock()
	defer room.mutex.Unlock()
	if room.status == Closed {
		return Snapshot{}, ErrClosed
	}
	viewer := room.participantForSessionLocked(sessionID)
	if viewer == nil {
		return Snapshot{}, ErrNotMember
	}
	if viewer.id != room.hostPlayerID {
		return Snapshot{}, ErrNotHost
	}
	if room.status != Active {
		return Snapshot{}, ErrNotActive
	}
	for _, member := range room.orderedParticipantsLocked() {
		if member.player.Alive && member.locked == nil {
			action := Action{Kind: ActionWait}
			member.locked = &action
			room.appendLogLocked(fmt.Sprintf("Seat %d waited (host resolved).", member.Seat))
		}
	}
	if room.allLivingLockedLocked() {
		room.resolveRoundLocked()
	}
	room.revision++
	room.notifyChangedLocked()
	room.lastActivity = time.Now()
	return room.snapshotLocked(viewer), nil
}

func (room *match) resolveRoundLocked() {
	ordered := room.orderedParticipantsLocked()
	living := make([]*participant, 0, len(ordered))
	for _, member := range ordered {
		if member.player.Alive && member.locked != nil {
			living = append(living, member)
		}
	}

	// Moves resolve first so a placer can flee before a delayed charge explodes.
	for _, actor := range living {
		if actor.locked == nil || actor.locked.Kind != ActionMove {
			continue
		}
		action := *actor.locked
		dest, ok := directionNeighbor(actor.player.Position, action.Direction)
		if !ok {
			room.setOutcomeLocked(actor, "Failed to move: invalid direction.")
			continue
		}
		actor.player.Position = dest
		if destRoom := room.world.Rooms[dest]; destRoom != nil {
			if room.world.Explored == nil {
				room.world.Explored = make(map[game.Pos]*game.Room)
			}
			room.world.Explored[dest] = destRoom
		}
		room.addNoiseLocked(dest, game.MoveNoise)
		room.setOutcomeLocked(actor, fmt.Sprintf("Moved %s to (%d, %d).", action.Direction, dest.X, dest.Y))
		room.appendLogLocked(fmt.Sprintf("Seat %d moved to (%d, %d).", actor.Seat, dest.X, dest.Y))
	}

	// Charges placed during the previous round detonate after movement.
	room.detonateArmedChargesLocked()

	for _, actor := range living {
		if actor.locked == nil || !actor.player.Alive {
			continue
		}
		action := *actor.locked
		switch action.Kind {
		case ActionWait:
			room.setOutcomeLocked(actor, "Waited.")
		case ActionPickup:
			itemName := game.ItemName(action.Item)
			position := actor.player.Position
			currentRoom := room.world.Rooms[position]
			if currentRoom == nil {
				room.setOutcomeLocked(actor, fmt.Sprintf("Failed to pick up %s: room unavailable.", itemName))
				room.appendLogLocked(fmt.Sprintf("Seat %d failed to pick up an item.", actor.Seat))
				continue
			}
			itemIndex := firstItemIndex(currentRoom.Items, action.Item)
			if itemIndex < 0 {
				room.setOutcomeLocked(actor, fmt.Sprintf("Failed to pick up %s: it was already taken or is no longer in the room.", itemName))
				room.appendLogLocked(fmt.Sprintf("Seat %d failed to pick up an item.", actor.Seat))
				continue
			}
			item := currentRoom.Items[itemIndex]
			currentRoom.Items = append(currentRoom.Items[:itemIndex], currentRoom.Items[itemIndex+1:]...)
			if !actor.player.AddItem(item) {
				currentRoom.Items = append(currentRoom.Items, item)
				room.setOutcomeLocked(actor, fmt.Sprintf("Failed to pick up %s: inventory full.", itemName))
				room.appendLogLocked(fmt.Sprintf("Seat %d failed to pick up an item.", actor.Seat))
				continue
			}
			if item.Type == game.ItemKeycard {
				actor.player.FoundKeycard = true
			}
			room.setOutcomeLocked(actor, fmt.Sprintf("Picked up %s.", itemName))
			room.appendLogLocked(fmt.Sprintf("Seat %d picked up an item.", actor.Seat))
		case ActionDropItem:
			itemName := game.ItemName(action.Item)
			position := actor.player.Position
			currentRoom := room.world.Rooms[position]
			itemIndex := firstItemIndex(actor.player.Inventory, action.Item)
			if currentRoom == nil || len(currentRoom.Items) >= MaxRoomItems || itemIndex < 0 {
				switch {
				case currentRoom == nil:
					room.setOutcomeLocked(actor, fmt.Sprintf("Failed to drop %s: room unavailable.", itemName))
				case len(currentRoom.Items) >= MaxRoomItems:
					room.setOutcomeLocked(actor, fmt.Sprintf("Failed to drop %s: room is full (6 items).", itemName))
				default:
					room.setOutcomeLocked(actor, fmt.Sprintf("Failed to drop %s: item not held.", itemName))
				}
				room.appendLogLocked(fmt.Sprintf("Seat %d failed to drop an item.", actor.Seat))
				continue
			}
			dropped := actor.player.Inventory[itemIndex]
			actor.player.Inventory = append(actor.player.Inventory[:itemIndex], actor.player.Inventory[itemIndex+1:]...)
			currentRoom.Items = append(currentRoom.Items, dropped)
			if dropped.Type == game.ItemKeycard && !actor.player.HasItem(game.ItemKeycard) {
				actor.player.FoundKeycard = false
			}
			room.setOutcomeLocked(actor, fmt.Sprintf("Dropped %s.", itemName))
			room.appendLogLocked(fmt.Sprintf("Seat %d dropped an item.", actor.Seat))
		case ActionUseItem:
			switch action.Item {
			case game.ItemBandage:
				room.useBandageLocked(actor, action)
			case game.ItemCharge:
				room.placeChargeLocked(actor, action)
			case game.ItemClapper:
				room.useClapperLocked(actor, action)
			case game.ItemGrenade:
				room.throwGrenadeLocked(actor, action)
			case game.ItemKeycard:
				room.useKeycardLocked(actor, action)
			default:
				room.setOutcomeLocked(actor, "Failed to use item: unsupported item.")
				room.appendLogLocked(fmt.Sprintf("Seat %d failed to use an item.", actor.Seat))
			}
		case ActionReload:
			room.reloadWeaponLocked(actor, action)
		}
	}

	intruderDamage := make(map[string]int)
	intruderAttackers := make(map[string][]*participant)
	for _, actor := range living {
		if actor.locked == nil || actor.locked.Kind != ActionAttack || !actor.player.Alive {
			continue
		}
		action := *actor.locked
		damage := game.PlayerAttackDamage(actor.player.Strength)
		room.addNoiseLocked(actor.player.Position, game.AttackNoise)
		hit := false
		if action.TargetKind == TargetIntruder {
			for i := range room.intruders {
				if room.intruders[i].ID == action.TargetID && room.intruders[i].Alive {
					intruderDamage[action.TargetID] += damage
					intruderAttackers[action.TargetID] = append(intruderAttackers[action.TargetID], actor)
					hit = true
					break
				}
			}
		}
		if hit {
			room.setOutcomeLocked(actor, fmt.Sprintf("Attacked %s for %d damage.", action.TargetID, damage))
		} else {
			room.setOutcomeLocked(actor, "Attack failed: target was unavailable.")
		}
	}
	survivors := make([]game.Enemy, 0, len(room.intruders))
	for _, enemy := range room.intruders {
		if !enemy.Alive {
			continue
		}
		damage := intruderDamage[enemy.ID]
		if damage > 0 {
			enemy.Health -= damage
			if enemy.Health < 0 {
				enemy.Health = 0
			}
			if enemy.Health <= 0 {
				enemy.Alive = false
			}
		}
		if enemy.Alive {
			survivors = append(survivors, enemy)
			continue
		}
		room.appendLogLocked("An intruder died.")
		for _, actor := range intruderAttackers[enemy.ID] {
			actor.player.IntrudersKilled++
		}
	}
	room.intruders = survivors

	for i := range room.intruders {
		enemy := &room.intruders[i]
		if !enemy.Alive {
			continue
		}
		var target *participant
		for _, member := range room.orderedParticipantsLocked() {
			if member.player.Alive && member.player.Position == enemy.Position {
				target = member
				break
			}
		}
		if target != nil {
			damage := game.IntruderAttackDamage(enemy.Strength)
			target.player.Health -= damage
			room.appendLogLocked(fmt.Sprintf("An intruder attacked Seat %d for %d damage.", target.Seat, damage))
			if target.player.Health <= 0 {
				target.player.Health = 0
				target.player.Alive = false
				room.appendLogLocked(fmt.Sprintf("Seat %d died.", target.Seat))
			}
			continue
		}
		targetPos, hasTarget := room.intruderTargetLocked(enemy.Position)
		if !hasTarget {
			continue
		}
		room.moveIntruderLocked(enemy, targetPos)
	}

	room.decayNoiseLocked()
	livingCount := 0
	for _, member := range room.players {
		if member.player.Alive {
			livingCount++
		}
	}
	if livingCount == 0 {
		room.finishMatchLocked("The crew was eliminated.")
		return
	}
	if room.round >= room.maxRounds {
		room.finishMatchLocked("The round limit was reached.")
		return
	}
	room.round++
	for _, member := range room.players {
		member.locked = nil
	}
	room.appendLogLocked(fmt.Sprintf("Round %d begins.", room.round))
}

func directionBetween(from, to game.Pos) (string, bool) {
	switch {
	case to.X == from.X && to.Y == from.Y+1:
		return "north", true
	case to.X == from.X && to.Y == from.Y-1:
		return "south", true
	case to.X == from.X+1 && to.Y == from.Y:
		return "east", true
	case to.X == from.X-1 && to.Y == from.Y:
		return "west", true
	default:
		return "", false
	}
}

func (room *match) moveIntruderLocked(enemy *game.Enemy, targetPos game.Pos) {
	if enemy == nil {
		return
	}
	step, ok := game.NextEnemyStep(&room.world, enemy.Position, targetPos, *enemy)
	if !ok || step == enemy.Position {
		return
	}
	direction, ok := directionBetween(enemy.Position, step)
	if !ok {
		return
	}
	wall, ok := room.world.WallAt(enemy.Position, direction)
	if !ok {
		return
	}
	if !wall.Passable() {
		switch enemy.Type {
		case game.EnemyEnderlin:
			if wall.IsDoor() {
				break
			}
			if !game.RollChance(game.EnemyPhaseChancePercent, room.rng) {
				return
			}
		case game.EnemyMother:
			if wall.IsDoor() && !wall.Broken {
				if room.world.BreakBarrier(enemy.Position, direction) {
					room.appendLogLocked("An intruder broke a door.")
				}
			}
			return
		case game.EnemyCyborg:
			if wall.IsDoor() && !wall.Broken && enemy.HasUsableKeycard() {
				if _, toggled := room.world.ToggleDoor(enemy.Position, direction); toggled {
					enemy.KeycardUses--
					if enemy.KeycardUses < 0 {
						enemy.KeycardUses = 0
					}
					room.appendLogLocked("An intruder opened a door.")
				}
			}
			return
		default:
			return
		}
	}
	enemy.Position = step
	room.appendLogLocked("An intruder moved.")
}

func (room *match) intruderTargetLocked(from game.Pos) (game.Pos, bool) {
	bestPos := game.Pos{}
	bestNoise := 0
	foundNoise := false
	for pos, amount := range room.noise {
		if amount <= 0 {
			continue
		}
		if !foundNoise || amount > bestNoise || (amount == bestNoise && (pos.X < bestPos.X || (pos.X == bestPos.X && pos.Y < bestPos.Y))) {
			bestPos = pos
			bestNoise = amount
			foundNoise = true
		}
	}
	if foundNoise {
		return bestPos, true
	}
	var target *participant
	bestDistance := 0
	for _, member := range room.orderedParticipantsLocked() {
		if !member.player.Alive {
			continue
		}
		distance := absInt(member.player.Position.X-from.X) + absInt(member.player.Position.Y-from.Y)
		if target == nil || distance < bestDistance {
			target = member
			bestDistance = distance
		}
	}
	if target == nil {
		return game.Pos{}, false
	}
	return target.player.Position, true
}

func (room *match) finishMatchLocked(reason string) {
	room.status = Finished
	room.endReason = reason
	for _, member := range room.players {
		member.locked = nil
	}
	winners := make([]string, 0)
	for _, member := range room.orderedParticipantsLocked() {
		targetAlive := true
		if member.player.Role.Kind == game.RoleKillPlayer {
			for _, target := range room.players {
				if target.Seat == member.player.Role.TargetSeat {
					targetAlive = target.player.Alive
					break
				}
			}
		}
		member.objectiveComplete = member.player.Role.Complete(
			member.player.Alive,
			targetAlive,
			member.player.IntrudersKilled,
			len(room.world.Explored),
			member.player.FoundKeycard,
		)
		member.winner = member.objectiveComplete
		if member.winner {
			winners = append(winners, fmt.Sprintf("Seat %d (%s)", member.Seat, member.username))
		}
	}
	room.appendLogLocked(reason)
	if len(winners) == 0 {
		room.appendLogLocked("No winners.")
	} else {
		room.appendLogLocked("Winners: " + strings.Join(winners, ", ") + ".")
	}
}
