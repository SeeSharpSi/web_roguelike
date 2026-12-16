package game

import "testing"

func TestGetPossibleMovesWallTypes(t *testing.T) {
	tests := []struct {
		name     string
		wallType WallType
		wall     Wall
		want     MoveOption
	}{
		{name: "empty", wallType: WallEmpty, want: MoveOption{Possible: true, ThroughDoor: false, ThroughHiddenDoor: false}},
		{name: "closed door", wallType: WallDoor, want: MoveOption{Possible: false, ThroughDoor: false, ThroughHiddenDoor: false}},
		{name: "open door", wallType: WallDoor, wall: Wall{Type: WallDoor, Open: true}, want: MoveOption{Possible: true, ThroughDoor: true, ThroughHiddenDoor: false}},
		{name: "broken door", wallType: WallDoor, wall: Wall{Type: WallDoor, Broken: true}, want: MoveOption{Possible: true, ThroughDoor: true, ThroughHiddenDoor: false}},
		{name: "hidden door", wallType: WallHiddenDoor, wall: Wall{Type: WallHiddenDoor, Open: true}, want: MoveOption{Possible: true, ThroughDoor: false, ThroughHiddenDoor: true}},
		{name: "indestructible", wallType: WallIndestructible, want: MoveOption{Possible: false, ThroughDoor: false, ThroughHiddenDoor: false}},
		{name: "destructible", wallType: WallDestructible, want: MoveOption{Possible: false, ThroughDoor: false, ThroughHiddenDoor: false}},
		{name: "unknown", wallType: WallType("unknown"), want: MoveOption{Possible: false, ThroughDoor: false, ThroughHiddenDoor: false}},
		{name: "zero", wallType: "", want: MoveOption{Possible: false, ThroughDoor: false, ThroughHiddenDoor: false}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			wall := tt.wall
			if wall.Type == "" {
				wall = Wall{Type: tt.wallType}
			}
			m := Map{Rooms: map[Pos]*Room{
				{X: 1, Y: 1}: {NWall: wall},
				{X: 1, Y: 2}: {},
			}}
			moves := m.GetPossibleMoves(Pos{X: 1, Y: 1})
			if moves.North != tt.want {
				t.Fatalf("North = %+v, want %+v", moves.North, tt.want)
			}
		})
	}
}

func TestGetPossibleMovesDirectionMapping(t *testing.T) {
	m := Map{Rooms: map[Pos]*Room{
		{X: 2, Y: 3}: {
			NWall: Wall{Type: WallDoor, Open: true},
			SWall: Wall{Type: WallIndestructible},
			EWall: Wall{Type: WallEmpty},
			WWall: Wall{Type: WallHiddenDoor, Broken: true},
		},
		{X: 2, Y: 4}: {},
		{X: 2, Y: 2}: {},
		{X: 3, Y: 3}: {},
		{X: 1, Y: 3}: {},
	}}

	got := m.GetPossibleMoves(Pos{X: 2, Y: 3})
	want := PossibleMoves{
		North: MoveOption{Possible: true, ThroughDoor: true},
		East:  MoveOption{Possible: true},
		South: MoveOption{},
		West:  MoveOption{Possible: true, ThroughDoor: false, ThroughHiddenDoor: true},
	}
	if got != want {
		t.Fatalf("GetPossibleMoves() = %+v, want %+v", got, want)
	}
}

func TestGetPossibleMovesMissingRoom(t *testing.T) {
	tests := []struct {
		name string
		m    *Map
		pos  Pos
	}{
		{name: "missing position", m: &Map{Rooms: map[Pos]*Room{}}, pos: Pos{X: 1}},
		{name: "nil room", m: &Map{Rooms: map[Pos]*Room{{}: nil}}, pos: Pos{}},
		{name: "nil map", pos: Pos{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.m.GetPossibleMoves(tt.pos); got != (PossibleMoves{}) {
				t.Fatalf("GetPossibleMoves() = %+v, want zero value", got)
			}
		})
	}
}

func TestGetPossibleMovesRequiresNeighborRoom(t *testing.T) {
	openRoom := func() *Room {
		return &Room{
			NWall: Wall{Type: WallEmpty},
			SWall: Wall{Type: WallEmpty},
			EWall: Wall{Type: WallEmpty},
			WWall: Wall{Type: WallEmpty},
		}
	}

	tests := []struct {
		name string
		m    Map
		pos  Pos
		want PossibleMoves
	}{
		{
			name: "all neighbors missing",
			m:    Map{Rooms: map[Pos]*Room{{X: 1, Y: 1}: openRoom()}},
			pos:  Pos{X: 1, Y: 1},
			want: PossibleMoves{},
		},
		{
			name: "north neighbor missing",
			m: Map{Rooms: map[Pos]*Room{
				{X: 1, Y: 1}: openRoom(),
				{X: 1, Y: 0}: openRoom(),
				{X: 2, Y: 1}: openRoom(),
				{X: 0, Y: 1}: openRoom(),
			}},
			pos: Pos{X: 1, Y: 1},
			want: PossibleMoves{
				South: MoveOption{Possible: true},
				East:  MoveOption{Possible: true},
				West:  MoveOption{Possible: true},
			},
		},
		{
			name: "boundary corner missing south and west",
			m: Map{Width: 3, Length: 3, Rooms: map[Pos]*Room{
				{X: 0, Y: 0}: openRoom(),
				{X: 0, Y: 1}: openRoom(),
				{X: 1, Y: 0}: openRoom(),
			}},
			pos: Pos{X: 0, Y: 0},
			want: PossibleMoves{
				North: MoveOption{Possible: true},
				East:  MoveOption{Possible: true},
			},
		},
		{
			name: "nil neighbor room",
			m: Map{Rooms: map[Pos]*Room{
				{X: 0, Y: 0}: openRoom(),
				{X: 0, Y: 1}: nil,
			}},
			pos:  Pos{X: 0, Y: 0},
			want: PossibleMoves{},
		},
		{
			name: "door with missing neighbor yields zero option",
			m: Map{Rooms: map[Pos]*Room{
				{X: 0, Y: 0}: {NWall: Wall{Type: WallDoor}},
			}},
			pos:  Pos{X: 0, Y: 0},
			want: PossibleMoves{},
		},
		{
			name: "hidden door with missing neighbor yields zero option",
			m: Map{Rooms: map[Pos]*Room{
				{X: 0, Y: 0}: {NWall: Wall{Type: WallHiddenDoor}},
			}},
			pos:  Pos{X: 0, Y: 0},
			want: PossibleMoves{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.m.GetPossibleMoves(tt.pos); got != tt.want {
				t.Fatalf("GetPossibleMoves() = %+v, want %+v", got, tt.want)
			}
		})
	}
}
