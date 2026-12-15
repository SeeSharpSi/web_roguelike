package game

import "strings"

// DamageWall damages a destructible wall on the given side of the room at pos.
func (m *Map) DamageWall(pos Pos, direction string, damage int) bool {
	if m == nil || damage <= 0 {
		return false
	}
	room, exists := m.Rooms[pos]
	if !exists || room == nil {
		return false
	}

	var wall *Wall
	var neighborPos Pos
	var neighborWall func(*Room) *Wall
	switch strings.ToLower(direction) {
	case "north":
		wall = &room.NWall
		neighborPos = Pos{X: pos.X, Y: pos.Y + 1}
		neighborWall = func(r *Room) *Wall { return &r.SWall }
	case "south":
		wall = &room.SWall
		neighborPos = Pos{X: pos.X, Y: pos.Y - 1}
		neighborWall = func(r *Room) *Wall { return &r.NWall }
	case "east":
		wall = &room.EWall
		neighborPos = Pos{X: pos.X + 1, Y: pos.Y}
		neighborWall = func(r *Room) *Wall { return &r.WWall }
	case "west":
		wall = &room.WWall
		neighborPos = Pos{X: pos.X - 1, Y: pos.Y}
		neighborWall = func(r *Room) *Wall { return &r.EWall }
	default:
		return false
	}

	if wall.Type != WallDestructible {
		return false
	}
	wall.Health -= damage
	if wall.Health <= 0 {
		*wall = Wall{Type: WallEmpty, Health: 0}
	}

	if neighbor, ok := m.Rooms[neighborPos]; ok && neighbor != nil {
		mirror := neighborWall(neighbor)
		*mirror = *wall
	}
	return true
}
