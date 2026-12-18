package game

// NextStepToward returns the first room on a shortest passable path from from toward target.
// Neighbor exploration order is north, south, east, west. Returns from, false when no path exists.
func NextStepToward(m *Map, from, target Pos) (Pos, bool) {
	return nextStepTowardWith(m, from, target, func(wall Wall) bool {
		return wall.Passable()
	})
}

// NextEnemyStep returns the first room an enemy will attempt to move into on a
// shortest path from from toward target. It accounts for enemy movement rules:
// basic enemies use passable passages only; enderlin treats doors and walls as
// traversable; mother and keycard-carrying cyborgs can target through closed
// doors so they can break or open them.
func NextEnemyStep(m *Map, from, target Pos, enemy Enemy) (Pos, bool) {
	switch enemy.Type {
	case EnemyEnderlin:
		return nextStepTowardWith(m, from, target, func(Wall) bool { return true })
	case EnemyMother:
		return nextStepTowardWith(m, from, target, func(wall Wall) bool {
			return wall.Passable() || wall.IsDoor()
		})
	case EnemyCyborg:
		if enemy.HasUsableKeycard() {
			return nextStepTowardWith(m, from, target, func(wall Wall) bool {
				return wall.Passable() || wall.IsDoor()
			})
		}
	}
	return NextStepToward(m, from, target)
}

func nextStepTowardWith(m *Map, from, target Pos, canTraverse func(Wall) bool) (Pos, bool) {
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
		room := m.Rooms[current.pos]
		if room == nil {
			continue
		}
		neighbors := []struct {
			next Pos
			wall Wall
		}{
			{Pos{X: current.pos.X, Y: current.pos.Y + 1}, room.NWall},
			{Pos{X: current.pos.X, Y: current.pos.Y - 1}, room.SWall},
			{Pos{X: current.pos.X + 1, Y: current.pos.Y}, room.EWall},
			{Pos{X: current.pos.X - 1, Y: current.pos.Y}, room.WWall},
		}
		for _, neighbor := range neighbors {
			if !m.roomExists(neighbor.next) || visited[neighbor.next] || !canTraverse(neighbor.wall) {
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
