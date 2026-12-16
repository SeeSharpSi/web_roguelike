package game

import "strings"

func (m *Map) wallRefs(pos Pos, direction string) (wall *Wall, neighborPos Pos, neighborWall func(*Room) *Wall, ok bool) {
	if m == nil {
		return nil, Pos{}, nil, false
	}
	room, exists := m.Rooms[pos]
	if !exists || room == nil {
		return nil, Pos{}, nil, false
	}
	switch strings.ToLower(strings.TrimSpace(direction)) {
	case "north":
		return &room.NWall, Pos{X: pos.X, Y: pos.Y + 1}, func(r *Room) *Wall { return &r.SWall }, true
	case "south":
		return &room.SWall, Pos{X: pos.X, Y: pos.Y - 1}, func(r *Room) *Wall { return &r.NWall }, true
	case "east":
		return &room.EWall, Pos{X: pos.X + 1, Y: pos.Y}, func(r *Room) *Wall { return &r.WWall }, true
	case "west":
		return &room.WWall, Pos{X: pos.X - 1, Y: pos.Y}, func(r *Room) *Wall { return &r.EWall }, true
	default:
		return nil, Pos{}, nil, false
	}
}

func (m *Map) mirrorWall(wall *Wall, neighborPos Pos, neighborWall func(*Room) *Wall) {
	if neighbor, ok := m.Rooms[neighborPos]; ok && neighbor != nil {
		mirror := neighborWall(neighbor)
		*mirror = *wall
	}
}

// WallAt returns a copy of the wall on the given side of the room at pos.
func (m *Map) WallAt(pos Pos, direction string) (Wall, bool) {
	wall, _, _, ok := m.wallRefs(pos, direction)
	if !ok {
		return Wall{}, false
	}
	return *wall, true
}

// DamageWall damages a destructible wall on the given side of the room at pos.
func (m *Map) DamageWall(pos Pos, direction string, damage int) bool {
	if m == nil || damage <= 0 {
		return false
	}
	wall, neighborPos, neighborWall, ok := m.wallRefs(pos, direction)
	if !ok || wall.Type != WallDestructible {
		return false
	}
	wall.Health -= damage
	if wall.Health <= 0 {
		*wall = Wall{Type: WallEmpty, Health: 0}
	}
	m.mirrorWall(wall, neighborPos, neighborWall)
	return true
}

// ToggleDoor opens or closes an unbroken door on the given side of the room.
// It returns the new open state and whether the door was toggled.
func (m *Map) ToggleDoor(pos Pos, direction string) (bool, bool) {
	wall, neighborPos, neighborWall, ok := m.wallRefs(pos, direction)
	if !ok || !wall.IsDoor() || wall.Broken {
		return false, false
	}
	wall.Open = !wall.Open
	m.mirrorWall(wall, neighborPos, neighborWall)
	return wall.Open, true
}

// BreakBarrier destroys a destructible wall or breaks a door, turning it into a
// permanently open broken door. It returns whether a barrier was changed.
func (m *Map) BreakBarrier(pos Pos, direction string) bool {
	wall, neighborPos, neighborWall, ok := m.wallRefs(pos, direction)
	if !ok {
		return false
	}
	switch {
	case wall.Type == WallDestructible:
		*wall = Wall{Type: WallEmpty}
	case wall.IsDoor() && !wall.Broken:
		wall.Open = true
		wall.Broken = true
	default:
		return false
	}
	m.mirrorWall(wall, neighborPos, neighborWall)
	return true
}

func neighborInDirection(pos Pos, direction string) (Pos, bool) {
	switch strings.ToLower(strings.TrimSpace(direction)) {
	case "north":
		return Pos{X: pos.X, Y: pos.Y + 1}, true
	case "south":
		return Pos{X: pos.X, Y: pos.Y - 1}, true
	case "east":
		return Pos{X: pos.X + 1, Y: pos.Y}, true
	case "west":
		return Pos{X: pos.X - 1, Y: pos.Y}, true
	default:
		return pos, false
	}
}

func moveOptionInDirection(moves PossibleMoves, direction string) (MoveOption, bool) {
	switch strings.ToLower(strings.TrimSpace(direction)) {
	case "north":
		return moves.North, true
	case "south":
		return moves.South, true
	case "east":
		return moves.East, true
	case "west":
		return moves.West, true
	default:
		return MoveOption{}, false
	}
}

// ThrowDestination returns the room reached by throwing along direction for
// 1 or 2 rooms through empty spaces or open/broken doors.
func (m *Map) ThrowDestination(pos Pos, direction string, steps int) (Pos, bool) {
	if m == nil || steps < 1 || steps > 2 {
		return pos, false
	}
	direction = strings.ToLower(strings.TrimSpace(direction))
	current := pos
	for range steps {
		moves := m.GetPossibleMoves(current)
		option, ok := moveOptionInDirection(moves, direction)
		if !ok || !option.Possible {
			return pos, false
		}
		next, ok := neighborInDirection(current, direction)
		if !ok || !m.roomExists(next) {
			return pos, false
		}
		current = next
	}
	return current, true
}
