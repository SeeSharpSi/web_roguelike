package game

import "testing"

func newWallTestMap() *Map {
	return &Map{
		Width:  2,
		Length: 2,
		Rooms: map[Pos]*Room{
			{X: 0, Y: 0}: {NWall: Wall{Type: WallDestructible, Health: 30}, EWall: Wall{Type: WallDestructible, Health: 30}},
			{X: 1, Y: 0}: {NWall: Wall{Type: WallEmpty}, WWall: Wall{Type: WallDestructible, Health: 30}},
			{X: 0, Y: 1}: {SWall: Wall{Type: WallEmpty}, EWall: Wall{Type: WallIndestructible}},
			{X: 1, Y: 1}: {SWall: Wall{Type: WallEmpty}, WWall: Wall{Type: WallIndestructible}},
		},
	}
}

func TestDamageWallReducesSharedHealth(t *testing.T) {
	m := newWallTestMap()
	if !m.DamageWall(Pos{X: 0, Y: 0}, "North", 12) {
		t.Fatal("DamageWall returned false for destructible shared wall")
	}
	if m.Rooms[Pos{X: 0, Y: 0}].NWall.Health != 18 {
		t.Fatalf("north room wall health = %d, want 18", m.Rooms[Pos{X: 0, Y: 0}].NWall.Health)
	}
	if m.Rooms[Pos{X: 0, Y: 1}].SWall.Health != 18 {
		t.Fatalf("south neighbor mirrored wall health = %d, want 18", m.Rooms[Pos{X: 0, Y: 1}].SWall.Health)
	}
	if !m.DamageWall(Pos{X: 1, Y: 0}, "west", 5) {
		t.Fatal("DamageWall returned false for west destructible wall")
	}
	if m.Rooms[Pos{X: 0, Y: 0}].EWall.Health != 25 || m.Rooms[Pos{X: 1, Y: 0}].WWall.Health != 25 {
		t.Fatalf("east/west shared walls not updated: %+v %+v", m.Rooms[Pos{X: 0, Y: 0}].EWall, m.Rooms[Pos{X: 1, Y: 0}].WWall)
	}
}

func TestDamageWallLethalClearsBothSides(t *testing.T) {
	m := newWallTestMap()
	if !m.DamageWall(Pos{X: 0, Y: 0}, "north", 30) {
		t.Fatal("DamageWall returned false for lethal hit")
	}
	for _, check := range []struct {
		room Pos
		wall Wall
	}{
		{Pos{X: 0, Y: 0}, m.Rooms[Pos{X: 0, Y: 0}].NWall},
		{Pos{X: 0, Y: 1}, m.Rooms[Pos{X: 0, Y: 1}].SWall},
	} {
		if check.wall.Type != WallEmpty || check.wall.Health != 0 {
			t.Fatalf("lethal wall at %+v = %+v, want empty with 0 health", check.room, check.wall)
		}
	}
	if m.DamageWall(Pos{X: 0, Y: 0}, "north", 1) {
		t.Fatal("DamageWall damaged cleared wall")
	}
}

func TestDamageWallInvalidRequestsUnchanged(t *testing.T) {
	m := newWallTestMap()
	if m.DamageWall(Pos{X: 0, Y: 0}, "north", 0) {
		t.Fatal("zero damage accepted")
	}
	if m.DamageWall(Pos{X: 0, Y: 0}, "north", -5) {
		t.Fatal("negative damage accepted")
	}
	if m.DamageWall(Pos{X: 0, Y: 0}, "up", 5) {
		t.Fatal("unknown direction accepted")
	}
	if m.DamageWall(Pos{X: 9, Y: 9}, "north", 5) {
		t.Fatal("missing room accepted")
	}
	if m.DamageWall(Pos{X: 0, Y: 0}, "south", 5) {
		t.Fatal("empty wall accepted")
	}
	m2 := newWallTestMap()
	m2.Rooms[Pos{X: 0, Y: 0}].EWall = Wall{Type: WallIndestructible}
	m2.Rooms[Pos{X: 1, Y: 0}].WWall = Wall{Type: WallIndestructible}
	if m2.DamageWall(Pos{X: 0, Y: 0}, "east", 100) {
		t.Fatal("indestructible wall accepted")
	}
	if m2.Rooms[Pos{X: 0, Y: 0}].EWall.Health != 0 || m2.Rooms[Pos{X: 1, Y: 0}].WWall.Health != 0 {
		t.Fatal("indestructible wall was modified")
	}
	if m.Rooms[Pos{X: 0, Y: 0}].NWall.Health != 30 || m.Rooms[Pos{X: 0, Y: 1}].SWall.Health != 0 {
		t.Fatal("invalid request modified wall health")
	}
	var nilMap *Map
	if nilMap.DamageWall(Pos{}, "north", 5) {
		t.Fatal("nil map accepted damage")
	}
}

func TestDamageWallBoundaryWithoutNeighbor(t *testing.T) {
	m := &Map{
		Width:  1,
		Length: 1,
		Rooms: map[Pos]*Room{
			{X: 0, Y: 0}: {
				NWall: Wall{Type: WallDestructible, Health: 10},
				SWall: Wall{Type: WallDestructible, Health: 10},
				EWall: Wall{Type: WallDestructible, Health: 10},
				WWall: Wall{Type: WallDestructible, Health: 10},
			},
		},
	}
	if !m.DamageWall(Pos{X: 0, Y: 0}, "SOUTH", 4) {
		t.Fatal("boundary destructible wall rejected")
	}
	if m.Rooms[Pos{X: 0, Y: 0}].SWall.Health != 6 {
		t.Fatalf("boundary wall health = %d, want 6", m.Rooms[Pos{X: 0, Y: 0}].SWall.Health)
	}
	if !m.DamageWall(Pos{X: 0, Y: 0}, "East", 20) {
		t.Fatal("boundary destructible east wall rejected")
	}
	if m.Rooms[Pos{X: 0, Y: 0}].EWall.Type != WallEmpty || m.Rooms[Pos{X: 0, Y: 0}].EWall.Health != 0 {
		t.Fatalf("boundary wall not cleared: %+v", m.Rooms[Pos{X: 0, Y: 0}].EWall)
	}
}

func TestToggleDoorAndBreakBarrier(t *testing.T) {
	m := fixtureMap(2, 1)
	setFixtureWall(&m, mapEdge{x: 1, y: 0}, WallDoor)
	open, toggled := m.ToggleDoor(Pos{X: 0, Y: 0}, "east")
	if !toggled || !open {
		t.Fatalf("ToggleDoor closed->open = (%v,%v), want (true,true)", open, toggled)
	}
	if wall, _ := m.WallAt(Pos{X: 1, Y: 0}, "west"); !wall.Open || wall.Broken {
		t.Fatalf("mirrored opened door = %+v", wall)
	}
	open, toggled = m.ToggleDoor(Pos{X: 1, Y: 0}, "west")
	if !toggled || open {
		t.Fatalf("ToggleDoor open->closed = (%v,%v), want (false,true)", open, toggled)
	}
	if !m.BreakBarrier(Pos{X: 0, Y: 0}, "east") {
		t.Fatal("BreakBarrier rejected closed door")
	}
	wall, _ := m.WallAt(Pos{X: 0, Y: 0}, "east")
	if wall.Type != WallDoor || !wall.Open || !wall.Broken {
		t.Fatalf("broken door = %+v, want open broken door", wall)
	}
	if mirror, _ := m.WallAt(Pos{X: 1, Y: 0}, "west"); mirror != wall {
		t.Fatalf("broken door mirror = %+v, want %+v", mirror, wall)
	}
	if _, toggled := m.ToggleDoor(Pos{X: 0, Y: 0}, "east"); toggled {
		t.Fatal("broken door toggled")
	}
	if m.BreakBarrier(Pos{X: 0, Y: 0}, "east") {
		t.Fatal("BreakBarrier accepted already broken door")
	}

	h := fixtureMap(2, 1)
	setFixtureWall(&h, mapEdge{x: 1, y: 0}, WallDestructible)
	if !h.BreakBarrier(Pos{X: 0, Y: 0}, "east") {
		t.Fatal("BreakBarrier rejected destructible wall")
	}
	if wall, _ := h.WallAt(Pos{X: 0, Y: 0}, "east"); wall.Type != WallEmpty {
		t.Fatalf("broken destructible wall = %+v, want empty", wall)
	}
	if h.BreakBarrier(Pos{X: 0, Y: 0}, "south") {
		t.Fatal("BreakBarrier accepted indestructible wall")
	}
}

func TestThrowDestinationChecksPassablePathAndDistance(t *testing.T) {
	m := fixtureMap(3, 1)
	setFixtureWall(&m, mapEdge{x: 1, y: 0}, WallEmpty)
	setFixtureWall(&m, mapEdge{x: 2, y: 0}, WallEmpty)
	start := Pos{X: 0, Y: 0}
	if destination, ok := m.ThrowDestination(start, "east", 1); !ok || destination != (Pos{X: 1, Y: 0}) {
		t.Fatalf("1-room throw = %+v, %v; want {1,0}, true", destination, ok)
	}
	if destination, ok := m.ThrowDestination(start, "east", 2); !ok || destination != (Pos{X: 2, Y: 0}) {
		t.Fatalf("2-room throw = %+v, %v; want {2,0}, true", destination, ok)
	}
	for _, steps := range []int{0, 3, -1} {
		if _, ok := m.ThrowDestination(start, "east", steps); ok {
			t.Fatalf("ThrowDestination accepted steps %d", steps)
		}
	}
	if _, ok := m.ThrowDestination(start, "south", 1); ok {
		t.Fatal("ThrowDestination accepted missing room")
	}
	if _, ok := m.ThrowDestination(start, "up", 1); ok {
		t.Fatal("ThrowDestination accepted invalid direction")
	}

	// Closed door blocks both legs; opening it allows a 2-room throw.
	m = fixtureMap(3, 1)
	setFixtureWall(&m, mapEdge{x: 2, y: 0}, WallEmpty)
	setFixtureWall(&m, mapEdge{x: 1, y: 0}, WallDoor)
	if _, ok := m.ThrowDestination(start, "east", 1); ok {
		t.Fatal("throw passed closed door")
	}
	toggled, _ := m.ToggleDoor(start, "east")
	if !toggled {
		t.Fatal("door did not open")
	}
	if destination, ok := m.ThrowDestination(start, "east", 2); !ok || destination != (Pos{X: 2, Y: 0}) {
		t.Fatalf("throw through open door = %+v, %v; want {2,0}, true", destination, ok)
	}

	// A closed door on the second edge blocks the 2-room throw.
	m = fixtureMap(3, 1)
	setFixtureWall(&m, mapEdge{x: 1, y: 0}, WallEmpty)
	setFixtureWall(&m, mapEdge{x: 2, y: 0}, WallDoor)
	if _, ok := m.ThrowDestination(start, "east", 1); !ok {
		t.Fatal("first leg should remain passable")
	}
	if _, ok := m.ThrowDestination(start, "east", 2); ok {
		t.Fatal("throw passed second-leg closed door")
	}

	// Break a closed door: it becomes passable but stays a door.
	m = fixtureMap(3, 1)
	setFixtureWall(&m, mapEdge{x: 2, y: 0}, WallEmpty)
	setFixtureWall(&m, mapEdge{x: 1, y: 0}, WallHiddenDoor)
	if !m.BreakBarrier(start, "east") {
		t.Fatal("BreakBarrier rejected hidden door")
	}
	if destination, ok := m.ThrowDestination(start, "east", 1); !ok || destination != (Pos{X: 1, Y: 0}) {
		t.Fatalf("throw through broken hidden door = %+v, %v", destination, ok)
	}
	wall, _ := m.WallAt(start, "east")
	if wall.Type != WallHiddenDoor || !wall.Open || !wall.Broken {
		t.Fatalf("broken hidden door = %+v", wall)
	}
}
