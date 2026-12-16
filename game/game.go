package game

import "math/rand/v2"

// A struct that contains player stats
type Player struct {
	Name            string
	Alive           bool
	Health          int
	Strength        float64 // Stength is a multiplier
	Stamina         int
	Position        Pos
	Role            Role
	Inventory       []Item
	FoundKeycard    bool
	IntrudersKilled int
}

type Map struct {
	Width    int
	Length   int
	Rooms    map[Pos]*Room
	StartPos Pos
	Explored map[Pos]*Room
}

type Pos struct {
	X int
	Y int
}

type Room struct {
	NWall Wall
	SWall Wall
	EWall Wall
	WWall Wall
	Items []Item
}

type WallType = string

const (
	WallEmpty          WallType = "empty"
	WallDoor           WallType = "door"
	WallHiddenDoor     WallType = "hidden_door"
	WallIndestructible WallType = "indestructible"
	WallDestructible   WallType = "destructible"
)

type Wall struct {
	Type   WallType
	Health int
	Open   bool
	Broken bool
}

// Passable reports whether the wall currently allows movement and throws.
func (w Wall) Passable() bool {
	switch w.Type {
	case WallEmpty:
		return true
	case WallDoor, WallHiddenDoor:
		return w.Open || w.Broken
	default:
		return false
	}
}

func (w Wall) IsDoor() bool {
	return w.Type == WallDoor || w.Type == WallHiddenDoor
}

func (p *Player) Generate_player(rngs ...*rand.Rand) {
	rng := generationRand(rngs...)
	p.Name = characterNames[rng.IntN(len(characterNames))]
	p.Alive = true
	p.Health = 83 + rng.IntN(18)
	p.Strength = float64(80+rng.IntN(21)) / 100
	p.Stamina = 50 + rng.IntN(51)
	p.Position = Pos{}
	p.Role = Role{}
	p.Inventory = nil
	p.FoundKeycard = false
	p.IntrudersKilled = 0
}

func generationRand(rngs ...*rand.Rand) *rand.Rand {
	if len(rngs) > 0 && rngs[0] != nil {
		return rngs[0]
	}
	return rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64()))
}

func newWall(wallType WallType, rng *rand.Rand) Wall {
	wall := Wall{Type: wallType}
	if wallType == WallDestructible {
		wall.Health = 50 + rng.IntN(51)
	}
	return wall
}

func (r *Room) Generate_room(rngs ...*rand.Rand) {
	rng := generationRand(rngs...)
	// Walls are ordered clockwise so a special wall's endpoint-adjacent sides are its neighbors.
	walls := [4]*Wall{&r.NWall, &r.EWall, &r.SWall, &r.WWall}
	for _, wall := range walls {
		*wall = newWall(randomNonSpecialWallType(rng), rng)
	}
	if side := rng.IntN(len(walls) + 1); side < len(walls) {
		specialTypes := []WallType{WallDoor, WallHiddenDoor, WallDestructible}
		*walls[side] = newWall(specialTypes[rng.IntN(len(specialTypes))], rng)
		*walls[(side+1)%len(walls)] = newWall(WallIndestructible, rng)
		*walls[(side+len(walls)-1)%len(walls)] = newWall(WallIndestructible, rng)
	}
	r.Items = randomItems(rng)
}

func randomNonSpecialWallType(rng *rand.Rand) WallType {
	if rng.IntN(2) == 0 {
		return WallEmpty
	}
	return WallIndestructible
}

func treeEdge(parent map[Pos]Pos, first Pos, second Pos) bool {
	parentOfFirst, firstHasParent := parent[first]
	if firstHasParent && parentOfFirst == second {
		return true
	}
	parentOfSecond, secondHasParent := parent[second]
	return secondHasParent && parentOfSecond == first
}

func isSpecialWall(wallType WallType) bool {
	return isDoor(wallType) || wallType == WallDestructible
}

func isDoor(wallType WallType) bool {
	return wallType == WallDoor || wallType == WallHiddenDoor
}

type mapEdge struct {
	horizontal bool
	x          int
	y          int
}

func (edge mapEdge) endpoints() (Pos, Pos) {
	if edge.horizontal {
		return Pos{X: edge.x, Y: edge.y}, Pos{X: edge.x + 1, Y: edge.y}
	}
	return Pos{X: edge.x, Y: edge.y}, Pos{X: edge.x, Y: edge.y + 1}
}

func (m *Map) wallAtEdge(edge mapEdge) (Wall, bool) {
	if edge.horizontal {
		if edge.x < 0 || edge.x >= m.Width || edge.y < 0 || edge.y > m.Length {
			return Wall{}, false
		}
		pos := Pos{X: edge.x, Y: edge.y}
		if edge.y == m.Length {
			return m.Rooms[Pos{X: edge.x, Y: m.Length - 1}].NWall, true
		}
		if edge.y == 0 {
			return m.Rooms[pos].SWall, true
		}
		return m.Rooms[Pos{X: edge.x, Y: edge.y - 1}].NWall, true
	}
	if edge.x < 0 || edge.x > m.Width || edge.y < 0 || edge.y >= m.Length {
		return Wall{}, false
	}
	if edge.x == m.Width {
		return m.Rooms[Pos{X: m.Width - 1, Y: edge.y}].EWall, true
	}
	if edge.x == 0 {
		return m.Rooms[Pos{Y: edge.y}].WWall, true
	}
	return m.Rooms[Pos{X: edge.x - 1, Y: edge.y}].EWall, true
}

func (m *Map) vertexHasIndestructibleWall(x, y int, excluded mapEdge) bool {
	incident := []mapEdge{
		{horizontal: true, x: x - 1, y: y},
		{horizontal: true, x: x, y: y},
		{horizontal: false, x: x, y: y - 1},
		{horizontal: false, x: x, y: y},
	}
	for _, edge := range incident {
		if edge == excluded {
			continue
		}
		wall, exists := m.wallAtEdge(edge)
		if exists && wall.Type == WallIndestructible {
			return true
		}
	}
	return false
}

func (m *Map) wallIsSupported(edge mapEdge) bool {
	first, second := edge.endpoints()
	return m.vertexHasIndestructibleWall(first.X, first.Y, edge) &&
		m.vertexHasIndestructibleWall(second.X, second.Y, edge)
}

// validateSpecialWalls removes unsupported special walls and special walls sharing an endpoint with an earlier accepted special wall.
func (m *Map) validateSpecialWalls() {
	invalid := make([]mapEdge, 0)
	occupied := make(map[Pos]bool)
	for y := 0; y < m.Length; y++ {
		for x := 0; x < m.Width; x++ {
			if x+1 < m.Width {
				edge := mapEdge{x: x + 1, y: y}
				if wall, _ := m.wallAtEdge(edge); isSpecialWall(wall.Type) {
					first, second := edge.endpoints()
					if !m.wallIsSupported(edge) || occupied[first] || occupied[second] {
						invalid = append(invalid, edge)
					} else {
						occupied[first] = true
						occupied[second] = true
					}
				}
			}
			if y+1 < m.Length {
				edge := mapEdge{horizontal: true, x: x, y: y + 1}
				if wall, _ := m.wallAtEdge(edge); isSpecialWall(wall.Type) {
					first, second := edge.endpoints()
					if !m.wallIsSupported(edge) || occupied[first] || occupied[second] {
						invalid = append(invalid, edge)
					} else {
						occupied[first] = true
						occupied[second] = true
					}
				}
			}
		}
	}
	for _, edge := range invalid {
		wall := newWall(WallEmpty, nil)
		if edge.horizontal {
			pos := Pos{X: edge.x, Y: edge.y - 1}
			next := Pos{X: edge.x, Y: edge.y}
			m.Rooms[pos].NWall = wall
			m.Rooms[next].SWall = wall
			continue
		}
		pos := Pos{X: edge.x - 1, Y: edge.y}
		next := Pos{X: edge.x, Y: edge.y}
		m.Rooms[pos].EWall = wall
		m.Rooms[next].WWall = wall
	}
}

func pickWallType(rng *rand.Rand, candidates []WallType, counts map[WallType]int, limits map[WallType]int, allowSpecial bool) WallType {
	available := make([]WallType, 0, len(candidates))
	for _, candidate := range candidates {
		if !allowSpecial && isSpecialWall(candidate) {
			continue
		}
		limit, limited := limits[candidate]
		if !limited || counts[candidate] < limit {
			available = append(available, candidate)
		}
	}
	if len(available) == 0 {
		return WallEmpty
	}
	wallType := available[rng.IntN(len(available))]
	counts[wallType]++
	return wallType
}

// Generate_map creates every room, then assigns each shared edge once.
func (m *Map) Generate_map(rngs ...*rand.Rand) {
	rng := generationRand(rngs...)
	m.Width = 0
	m.Length = 0
	m.Rooms = nil
	m.Explored = nil
	m.StartPos = Pos{}
	m.Width = 13
	m.Length = 13
	m.Rooms = make(map[Pos]*Room)
	m.Explored = make(map[Pos]*Room)

	for y := 0; y < m.Length; y++ {
		for x := 0; x < m.Width; x++ {
			m.Rooms[Pos{X: x, Y: y}] = &Room{}
		}
	}

	m.StartPos = Pos{X: rng.IntN(m.Width), Y: rng.IntN(m.Length)}
	parent := make(map[Pos]Pos)
	visited := map[Pos]bool{m.StartPos: true}
	stack := []Pos{m.StartPos}
	for len(stack) > 0 {
		current := stack[len(stack)-1]
		neighbors := []Pos{
			{X: current.X, Y: current.Y + 1},
			{X: current.X + 1, Y: current.Y},
			{X: current.X, Y: current.Y - 1},
			{X: current.X - 1, Y: current.Y},
		}
		for i := len(neighbors) - 1; i > 0; i-- {
			j := rng.IntN(i + 1)
			neighbors[i], neighbors[j] = neighbors[j], neighbors[i]
		}
		advanced := false
		for _, next := range neighbors {
			if next.X < 0 || next.X >= m.Width || next.Y < 0 || next.Y >= m.Length || visited[next] {
				continue
			}
			visited[next] = true
			parent[next] = current
			stack = append(stack, next)
			advanced = true
			break
		}
		if !advanced {
			stack = stack[:len(stack)-1]
		}
	}

	// Wall limit rules:
	//   - A missing limit means the wall type is unlimited.
	//   - A zero limit means the wall type cannot appear.
	//   - A shared wall counts once, despite being stored in two rooms.
	//   - Counts reset for each generated map.
	//   - Limits are maxima, so generation may produce fewer walls.
	//   - Perimeter walls do not count toward limits.
	limits := map[WallType]int{WallDoor: 2, WallHiddenDoor: 2, WallDestructible: 5}
	counts := make(map[WallType]int)
	passages := []WallType{WallEmpty}
	wallTypes := []WallType{WallEmpty, WallDoor, WallHiddenDoor, WallIndestructible, WallDestructible}
	interiorEdgeCount := (m.Width-1)*m.Length + m.Width*(m.Length-1)
	specialWallBudget := limits[WallDoor] + limits[WallHiddenDoor] + limits[WallDestructible]
	cooldown := 1
	if specialWallBudget > 0 {
		cooldown = interiorEdgeCount / specialWallBudget
		if cooldown < 1 {
			cooldown = 1
		}
	}
	// Delay first special wall until halfway through initial cooldown interval.
	nextSpecialEdge := cooldown / 2
	edgeIndex := 0
	for y := 0; y < m.Length; y++ {
		for x := 0; x < m.Width; x++ {
			pos := Pos{X: x, Y: y}
			room := m.Rooms[pos]
			if y == m.Length-1 {
				room.NWall = newWall(WallIndestructible, rng)
			}
			if x == m.Width-1 {
				room.EWall = newWall(WallIndestructible, rng)
			}
			if x+1 < m.Width {
				next := Pos{X: x + 1, Y: y}
				var wallType WallType
				allowSpecial := edgeIndex >= nextSpecialEdge
				if treeEdge(parent, pos, next) {
					wallType = pickWallType(rng, passages, counts, limits, allowSpecial)
				} else {
					wallType = pickWallType(rng, wallTypes, counts, limits, allowSpecial)
				}
				if isSpecialWall(wallType) {
					nextSpecialEdge = edgeIndex + cooldown
				}
				edgeIndex++
				wall := newWall(wallType, rng)
				room.EWall = wall
				m.Rooms[next].WWall = wall
			}
			if y+1 < m.Length {
				next := Pos{X: x, Y: y + 1}
				var wallType WallType
				allowSpecial := edgeIndex >= nextSpecialEdge
				if treeEdge(parent, pos, next) {
					wallType = pickWallType(rng, passages, counts, limits, allowSpecial)
				} else {
					wallType = pickWallType(rng, wallTypes, counts, limits, allowSpecial)
				}
				if isSpecialWall(wallType) {
					nextSpecialEdge = edgeIndex + cooldown
				}
				edgeIndex++
				wall := newWall(wallType, rng)
				room.NWall = wall
				m.Rooms[next].SWall = wall
			}
			if y == 0 {
				room.SWall = newWall(WallIndestructible, rng)
			}
			if x == 0 {
				room.WWall = newWall(WallIndestructible, rng)
			}
		}
	}
	m.validateSpecialWalls()
	for y := 0; y < m.Length; y++ {
		for x := 0; x < m.Width; x++ {
			m.Rooms[Pos{X: x, Y: y}].Items = randomItems(rng)
		}
	}
	m.Explored[m.StartPos] = m.Rooms[m.StartPos]
}
