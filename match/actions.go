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
)

type TargetKind string

const (
	TargetPlayer   TargetKind = "player"
	TargetIntruder TargetKind = "intruder"
)

type Action struct {
	Kind       ActionKind
	Direction  string
	Item       game.ItemType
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
	action.TargetKind = TargetKind(strings.ToLower(strings.TrimSpace(string(action.TargetKind))))
	action.TargetID = strings.TrimSpace(action.TargetID)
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
	for i := 0; i < count; i++ {
		room.intruders = append(room.intruders, game.NewIntruder(fmt.Sprintf("intruder-%d", i+1), candidates[i]))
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
	target.Items = append(target.Items, game.Item{Type: game.ItemKeycard})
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
		case game.ItemMedGel:
			return nil
		case game.ItemCharge:
			wall, ok := wallForDirection(currentRoom, action.Direction)
			if !ok || wall.Type != game.WallDestructible {
				return ErrInvalidAction
			}
			return nil
		case game.ItemClapper:
			neighbor, ok := directionNeighbor(position, action.Direction)
			if !ok {
				return ErrInvalidAction
			}
			option, ok := moveOptionForDirection(room.world.GetPossibleMoves(position), action.Direction)
			if !ok || !option.Possible || room.world.Rooms[neighbor] == nil {
				return ErrInvalidAction
			}
			return nil
		default:
			return ErrInvalidAction
		}
	case ActionAttack:
		if action.TargetID == "" {
			return ErrInvalidAction
		}
		switch action.TargetKind {
		case TargetPlayer:
			target := room.players[action.TargetID]
			if target == nil || target.id == actor.id || !target.player.Alive || target.player.Position != position {
				return ErrInvalidAction
			}
			return nil
		case TargetIntruder:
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

	type movePlan struct {
		actor *participant
		dest  game.Pos
	}
	plans := make([]movePlan, 0)
	for _, actor := range living {
		action := *actor.locked
		if action.Kind != ActionMove {
			continue
		}
		dest, ok := directionNeighbor(actor.player.Position, action.Direction)
		if !ok {
			continue
		}
		plans = append(plans, movePlan{actor: actor, dest: dest})
	}
	for _, plan := range plans {
		plan.actor.player.Position = plan.dest
		if destRoom := room.world.Rooms[plan.dest]; destRoom != nil {
			if room.world.Explored == nil {
				room.world.Explored = make(map[game.Pos]*game.Room)
			}
			room.world.Explored[plan.dest] = destRoom
		}
		room.addNoiseLocked(plan.dest, game.MoveNoise)
		room.appendLogLocked(fmt.Sprintf("Seat %d moved to (%d, %d).", plan.actor.Seat, plan.dest.X, plan.dest.Y))
	}

	for _, actor := range living {
		if actor.locked == nil {
			continue
		}
		action := *actor.locked
		switch action.Kind {
		case ActionPickup:
			position := actor.player.Position
			currentRoom := room.world.Rooms[position]
			if currentRoom == nil {
				room.appendLogLocked(fmt.Sprintf("Seat %d failed to pick up an item.", actor.Seat))
				continue
			}
			itemIndex := -1
			for i, item := range currentRoom.Items {
				if item.Type == action.Item {
					itemIndex = i
					break
				}
			}
			if itemIndex < 0 {
				room.appendLogLocked(fmt.Sprintf("Seat %d failed to pick up an item.", actor.Seat))
				continue
			}
			item := currentRoom.Items[itemIndex]
			currentRoom.Items = append(currentRoom.Items[:itemIndex], currentRoom.Items[itemIndex+1:]...)
			if !actor.player.AddItem(item) {
				currentRoom.Items = append(currentRoom.Items, item)
				room.appendLogLocked(fmt.Sprintf("Seat %d failed to pick up an item.", actor.Seat))
				continue
			}
			if item.Type == game.ItemKeycard {
				actor.player.FoundKeycard = true
			}
			room.appendLogLocked(fmt.Sprintf("Seat %d picked up an item.", actor.Seat))
		case ActionDropItem:
			position := actor.player.Position
			currentRoom := room.world.Rooms[position]
			if currentRoom == nil || len(currentRoom.Items) >= MaxRoomItems || !actor.player.RemoveItem(action.Item) {
				room.appendLogLocked(fmt.Sprintf("Seat %d failed to drop an item.", actor.Seat))
				continue
			}
			currentRoom.Items = append(currentRoom.Items, game.Item{Type: action.Item})
			if action.Item == game.ItemKeycard && !actor.player.HasItem(game.ItemKeycard) {
				actor.player.FoundKeycard = false
			}
			room.appendLogLocked(fmt.Sprintf("Seat %d dropped an item.", actor.Seat))
		case ActionUseItem:
			switch action.Item {
			case game.ItemMedGel:
				if !actor.player.RemoveItem(game.ItemMedGel) {
					room.appendLogLocked(fmt.Sprintf("Seat %d failed to use med_gel.", actor.Seat))
					continue
				}
				actor.player.Health += game.HealAmount
				if actor.player.Health > 100 {
					actor.player.Health = 100
				}
				room.appendLogLocked(fmt.Sprintf("Seat %d used med_gel.", actor.Seat))
			case game.ItemCharge:
				if !actor.player.RemoveItem(game.ItemCharge) {
					room.appendLogLocked(fmt.Sprintf("Seat %d failed to use charge.", actor.Seat))
					continue
				}
				position := actor.player.Position
				if room.world.DamageWall(position, action.Direction, game.ChargeDamage) {
					room.addNoiseLocked(position, game.ChargeNoise)
					room.appendLogLocked(fmt.Sprintf("Seat %d blasted the %s wall.", actor.Seat, action.Direction))
				} else {
					room.appendLogLocked(fmt.Sprintf("Seat %d failed to blast the %s wall.", actor.Seat, action.Direction))
				}
			case game.ItemClapper:
				if !actor.player.RemoveItem(game.ItemClapper) {
					room.appendLogLocked(fmt.Sprintf("Seat %d failed to use clapper.", actor.Seat))
					continue
				}
				neighbor, ok := directionNeighbor(actor.player.Position, action.Direction)
				if !ok {
					room.appendLogLocked(fmt.Sprintf("Seat %d failed to throw clapper.", actor.Seat))
					continue
				}
				room.addNoiseLocked(neighbor, game.ClapperNoise)
				room.appendLogLocked(fmt.Sprintf("Seat %d threw a clapper %s.", actor.Seat, action.Direction))
			}
		}
	}

	playerDamage := make(map[*participant]int)
	intruderDamage := make(map[string]int)
	intruderAttackers := make(map[string][]*participant)
	for _, actor := range living {
		if actor.locked == nil || actor.locked.Kind != ActionAttack {
			continue
		}
		action := *actor.locked
		damage := game.PlayerAttackDamage(actor.player.Strength)
		room.addNoiseLocked(actor.player.Position, game.AttackNoise)
		switch action.TargetKind {
		case TargetPlayer:
			if target := room.players[action.TargetID]; target != nil {
				playerDamage[target] += damage
			} else {
				room.appendLogLocked(fmt.Sprintf("Seat %d's attack failed (target left).", actor.Seat))
			}
		case TargetIntruder:
			for i := range room.intruders {
				if room.intruders[i].ID == action.TargetID && room.intruders[i].Alive {
					intruderDamage[action.TargetID] += damage
					intruderAttackers[action.TargetID] = append(intruderAttackers[action.TargetID], actor)
					break
				}
			}
		}
	}
	for _, target := range room.orderedParticipantsLocked() {
		damage := playerDamage[target]
		if damage <= 0 {
			continue
		}
		target.player.Health -= damage
		if target.player.Health <= 0 {
			target.player.Health = 0
			target.player.Alive = false
			room.appendLogLocked(fmt.Sprintf("Seat %d died.", target.Seat))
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
		step, ok := game.NextStepToward(&room.world, enemy.Position, targetPos)
		if !ok || step == enemy.Position {
			continue
		}
		enemy.Position = step
		room.appendLogLocked("An intruder moved.")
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
