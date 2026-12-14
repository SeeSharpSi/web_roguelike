package game

// MoveOption reports whether movement is possible and identifies doors on the route.
type MoveOption struct {
	Possible          bool
	ThroughDoor       bool
	ThroughHiddenDoor bool
}

// PossibleMoves describes movement options in each direction from a room.
type PossibleMoves struct {
	North MoveOption
	South MoveOption
	East  MoveOption
	West  MoveOption
}

// GetPossibleMoves returns movement options from pos.
func (m *Map) GetPossibleMoves(pos Pos) PossibleMoves {
	if m == nil {
		return PossibleMoves{}
	}

	room, exists := m.Rooms[pos]
	if !exists || room == nil {
		return PossibleMoves{}
	}

	return PossibleMoves{
		North: moveOption(room.NWall, m.roomExists(Pos{X: pos.X, Y: pos.Y + 1})),
		South: moveOption(room.SWall, m.roomExists(Pos{X: pos.X, Y: pos.Y - 1})),
		East:  moveOption(room.EWall, m.roomExists(Pos{X: pos.X + 1, Y: pos.Y})),
		West:  moveOption(room.WWall, m.roomExists(Pos{X: pos.X - 1, Y: pos.Y})),
	}
}

func (m *Map) roomExists(pos Pos) bool {
	room, exists := m.Rooms[pos]
	return exists && room != nil
}

func moveOption(wall Wall, neighborExists bool) MoveOption {
	if !neighborExists {
		return MoveOption{}
	}
	switch wall.Type {
	case WallEmpty:
		return MoveOption{Possible: true}
	case WallDoor:
		return MoveOption{Possible: true, ThroughDoor: true}
	case WallHiddenDoor:
		return MoveOption{Possible: true, ThroughHiddenDoor: true}
	default:
		return MoveOption{}
	}
}
