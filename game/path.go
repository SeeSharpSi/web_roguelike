package game

// NextStepToward returns the first room on a shortest passable path from from toward target.
// Neighbor exploration order is north, south, east, west. Returns from, false when no path exists.
func NextStepToward(m *Map, from, target Pos) (Pos, bool) {
	if m == nil || from == target {
		return from, false
	}
	if !m.roomExists(from) || !m.roomExists(target) {
		return from, false
	}

	type queued struct {
		pos  Pos
		next Pos
	}
	visited := map[Pos]bool{from: true}
	queue := []queued{{pos: from}}
	for head := 0; head < len(queue); head++ {
		current := queue[head]
		if current.pos == target {
			return current.next, true
		}
		moves := m.GetPossibleMoves(current.pos)
		neighbors := []struct {
			next   Pos
			option MoveOption
		}{
			{Pos{X: current.pos.X, Y: current.pos.Y + 1}, moves.North},
			{Pos{X: current.pos.X, Y: current.pos.Y - 1}, moves.South},
			{Pos{X: current.pos.X + 1, Y: current.pos.Y}, moves.East},
			{Pos{X: current.pos.X - 1, Y: current.pos.Y}, moves.West},
		}
		for _, neighbor := range neighbors {
			if !neighbor.option.Possible || visited[neighbor.next] {
				continue
			}
			nextStep := current.next
			if current.pos == from {
				nextStep = neighbor.next
			}
			visited[neighbor.next] = true
			queue = append(queue, queued{pos: neighbor.next, next: nextStep})
		}
	}
	return from, false
}
