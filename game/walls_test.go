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
