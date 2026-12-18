package game

import "testing"

func openRoom() *Room {
	return &Room{
		NWall: Wall{Type: WallEmpty},
		SWall: Wall{Type: WallEmpty},
		EWall: Wall{Type: WallEmpty},
		WWall: Wall{Type: WallEmpty},
	}
}

func TestNextStepTowardStraightPath(t *testing.T) {
	m := &Map{
		Width:  3,
		Length: 1,
		Rooms: map[Pos]*Room{
			{X: 0, Y: 0}: openRoom(),
			{X: 1, Y: 0}: openRoom(),
			{X: 2, Y: 0}: openRoom(),
		},
	}
	next, ok := NextStepToward(m, Pos{X: 0, Y: 0}, Pos{X: 2, Y: 0})
	if !ok || next != (Pos{X: 1, Y: 0}) {
		t.Fatalf("NextStepToward = %+v, %v; want {1 0}, true", next, ok)
	}
	next, ok = NextStepToward(m, Pos{X: 1, Y: 0}, Pos{X: 2, Y: 0})
	if !ok || next != (Pos{X: 2, Y: 0}) {
		t.Fatalf("NextStepToward adjacent = %+v, %v; want {2 0}, true", next, ok)
	}
}

func TestNextStepTowardRoutesAroundWalls(t *testing.T) {
	m := &Map{
		Width:  2,
		Length: 2,
		Rooms: map[Pos]*Room{
			{X: 0, Y: 0}: openRoom(),
			{X: 1, Y: 0}: openRoom(),
			{X: 0, Y: 1}: openRoom(),
			{X: 1, Y: 1}: openRoom(),
		},
	}
	m.Rooms[Pos{X: 0, Y: 0}].EWall = Wall{Type: WallIndestructible}
	m.Rooms[Pos{X: 1, Y: 0}].WWall = Wall{Type: WallIndestructible}
	next, ok := NextStepToward(m, Pos{X: 0, Y: 0}, Pos{X: 1, Y: 0})
	if !ok || next != (Pos{X: 0, Y: 1}) {
		t.Fatalf("route around wall = %+v, %v; want {0 1}, true", next, ok)
	}
}

func TestNextStepTowardUnreachableAndEdgeCases(t *testing.T) {
	m := &Map{
		Width:  2,
		Length: 1,
		Rooms: map[Pos]*Room{
			{X: 0, Y: 0}: openRoom(),
			{X: 1, Y: 0}: openRoom(),
		},
	}
	m.Rooms[Pos{X: 0, Y: 0}].EWall = Wall{Type: WallIndestructible}
	if next, ok := NextStepToward(m, Pos{X: 0, Y: 0}, Pos{X: 1, Y: 0}); ok || next != (Pos{X: 0, Y: 0}) {
		t.Fatalf("unreachable = %+v, %v; want from, false", next, ok)
	}
	if next, ok := NextStepToward(m, Pos{X: 0, Y: 0}, Pos{X: 0, Y: 0}); ok || next != (Pos{X: 0, Y: 0}) {
		t.Fatalf("from==target = %+v, %v; want from, false", next, ok)
	}
	if next, ok := NextStepToward(m, Pos{X: 0, Y: 0}, Pos{X: 5, Y: 5}); ok || next != (Pos{X: 0, Y: 0}) {
		t.Fatalf("missing target = %+v, %v; want from, false", next, ok)
	}
	if next, ok := NextStepToward(m, Pos{X: 5, Y: 5}, Pos{X: 0, Y: 0}); ok || next != (Pos{X: 5, Y: 5}) {
		t.Fatalf("missing from = %+v, %v; want from, false", next, ok)
	}
	var nilMap *Map
	if next, ok := NextStepToward(nilMap, Pos{X: 1, Y: 2}, Pos{X: 3, Y: 4}); ok || next != (Pos{X: 1, Y: 2}) {
		t.Fatalf("nil map = %+v, %v; want from, false", next, ok)
	}
}

func TestNextStepTowardDeterministicTieBreaking(t *testing.T) {
	m := &Map{
		Width:  3,
		Length: 3,
		Rooms: map[Pos]*Room{
			{X: 1, Y: 1}: openRoom(),
			{X: 1, Y: 2}: openRoom(),
			{X: 1, Y: 0}: openRoom(),
			{X: 2, Y: 1}: openRoom(),
			{X: 0, Y: 1}: openRoom(),
			{X: 2, Y: 2}: openRoom(),
		},
	}
	// From center to {2,2}, north {1,2} and east {2,1} both give two-step paths;
	// deterministic order north, south, east, west picks north.
	for i := range 20 {
		next, ok := NextStepToward(m, Pos{X: 1, Y: 1}, Pos{X: 2, Y: 2})
		if !ok {
			t.Fatalf("iteration %d: expected path", i)
		}
		if i == 0 && next != (Pos{X: 1, Y: 2}) {
			t.Fatalf("tie-break next = %+v, want north {1 2}", next)
		}
		if next != (Pos{X: 1, Y: 2}) {
			t.Fatalf("iteration %d: nondeterministic next = %+v", i, next)
		}
	}
	// With north blocked, the direct route to {1,0} is south; deterministic search picks south.
	m.Rooms[Pos{X: 1, Y: 1}].NWall = Wall{Type: WallIndestructible}
	m.Rooms[Pos{X: 1, Y: 2}].SWall = Wall{Type: WallIndestructible}
	next, ok := NextStepToward(m, Pos{X: 1, Y: 1}, Pos{X: 1, Y: 0})
	if !ok || next != (Pos{X: 1, Y: 0}) {
		t.Fatalf("south preference next = %+v, %v; want {1 0}, true", next, ok)
	}
}

func sealedPair(wallType WallType) *Map {
	m := &Map{
		Width:  2,
		Length: 1,
		Rooms: map[Pos]*Room{
			{X: 0, Y: 0}: openRoom(),
			{X: 1, Y: 0}: openRoom(),
		},
	}
	wall := Wall{Type: wallType}
	m.Rooms[Pos{X: 0, Y: 0}].EWall = wall
	m.Rooms[Pos{X: 1, Y: 0}].WWall = wall
	return m
}

func TestNextEnemyStepMovementRules(t *testing.T) {
	from, target := Pos{X: 0, Y: 0}, Pos{X: 1, Y: 0}

	closedDoor := sealedPair(WallDoor)
	if next, ok := NextEnemyStep(closedDoor, from, target, NewEnemy("b", EnemyBasic, from)); ok || next != from {
		t.Fatalf("basic through closed door = %+v, %v; want from, false", next, ok)
	}
	if next, ok := NextEnemyStep(closedDoor, from, target, NewEnemy("e", EnemyEnderlin, from)); !ok || next != target {
		t.Fatalf("enderlin through closed door = %+v, %v; want target, true", next, ok)
	}
	if next, ok := NextEnemyStep(closedDoor, from, target, NewEnemy("m", EnemyMother, from)); !ok || next != target {
		t.Fatalf("mother through closed door = %+v, %v; want target, true", next, ok)
	}
	cyborg := NewEnemy("c", EnemyCyborg, from)
	cyborg.KeycardUses = 2
	if next, ok := NextEnemyStep(closedDoor, from, target, cyborg); !ok || next != target {
		t.Fatalf("keycard cyborg through closed door = %+v, %v; want target, true", next, ok)
	}
	cyborg.KeycardUses = 0
	if next, ok := NextEnemyStep(closedDoor, from, target, cyborg); ok || next != from {
		t.Fatalf("cyborg without keycard through closed door = %+v, %v; want from, false", next, ok)
	}

	wall := sealedPair(WallIndestructible)
	if next, ok := NextEnemyStep(wall, from, target, NewEnemy("e", EnemyEnderlin, from)); !ok || next != target {
		t.Fatalf("enderlin through wall = %+v, %v; want target, true", next, ok)
	}
	if next, ok := NextEnemyStep(wall, from, target, NewEnemy("m", EnemyMother, from)); ok || next != from {
		t.Fatalf("mother through wall = %+v, %v; want from, false", next, ok)
	}
	if next, ok := NextEnemyStep(wall, from, target, cyborg); ok || next != from {
		t.Fatalf("cyborg through wall = %+v, %v; want from, false", next, ok)
	}
}

func TestNextStepTowardMissingRoomsNotTraversed(t *testing.T) {
	m := &Map{
		Width:  2,
		Length: 1,
		Rooms: map[Pos]*Room{
			{X: 0, Y: 0}: openRoom(),
		},
	}
	if next, ok := NextStepToward(m, Pos{X: 0, Y: 0}, Pos{X: 1, Y: 0}); ok || next != (Pos{X: 0, Y: 0}) {
		t.Fatalf("missing neighbor target = %+v, %v; want from, false", next, ok)
	}
	m.Rooms[Pos{X: 1, Y: 0}] = openRoom()
	m.Rooms[Pos{X: 0, Y: 0}].EWall = Wall{Type: WallHiddenDoor, Open: true}
	next, ok := NextStepToward(m, Pos{X: 0, Y: 0}, Pos{X: 1, Y: 0})
	if !ok || next != (Pos{X: 1, Y: 0}) {
		t.Fatalf("hidden door path = %+v, %v; want {1 0}, true", next, ok)
	}
}
