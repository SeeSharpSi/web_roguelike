package game

import (
	"math/rand/v2"
	"testing"
)

func TestGenerateRoomObeysLocalWallInvariants(t *testing.T) {
	const generations = 4096
	specialSeen := false

	for seed := range generations {
		rng := rand.New(rand.NewPCG(uint64(seed+1), uint64(seed)*2+7))
		room := Room{}
		room.Generate_room(rng)

		type namedWall struct {
			name string
			wall Wall
		}
		walls := []namedWall{
			{name: "N", wall: room.NWall},
			{name: "E", wall: room.EWall},
			{name: "S", wall: room.SWall},
			{name: "W", wall: room.WWall},
		}

		specialCount := 0
		specialSide := ""
		for _, entry := range walls {
			switch entry.wall.Type {
			case WallEmpty, WallIndestructible:
				continue
			case WallDoor, WallHiddenDoor:
				specialCount++
				specialSide = entry.name
			case WallDestructible:
				specialCount++
				specialSide = entry.name
				if entry.wall.Health < 50 || entry.wall.Health > 100 {
					t.Fatalf("seed %d: destructible %s wall health = %d, want 50..100", seed, entry.name, entry.wall.Health)
				}
			default:
				t.Fatalf("seed %d: wall %s has invalid type %q", seed, entry.name, entry.wall.Type)
			}
		}

		if specialCount > 1 {
			t.Fatalf("seed %d: room has %d special walls, want at most 1: %+v", seed, specialCount, room)
		}
		if specialCount == 0 {
			continue
		}
		specialSeen = true

		// Special walls on N/S require perpendicular E/W walls indestructible, and vice versa.
		switch specialSide {
		case "N", "S":
			if room.EWall.Type != WallIndestructible || room.WWall.Type != WallIndestructible {
				t.Fatalf("seed %d: special %s wall requires E/W indestructible, got E=%q W=%q", seed, specialSide, room.EWall.Type, room.WWall.Type)
			}
		case "E", "W":
			if room.NWall.Type != WallIndestructible || room.SWall.Type != WallIndestructible {
				t.Fatalf("seed %d: special %s wall requires N/S indestructible, got N=%q S=%q", seed, specialSide, room.NWall.Type, room.SWall.Type)
			}
		}
	}

	if !specialSeen {
		t.Fatal("generated rooms did not exercise special walls")
	}
}

func TestGenerateRoomReproducesFromSeed(t *testing.T) {
	first := Room{}
	first.Generate_room(rand.New(rand.NewPCG(17, 29)))

	second := Room{}
	second.Generate_room(rand.New(rand.NewPCG(17, 29)))

	if first.NWall != second.NWall || first.EWall != second.EWall || first.SWall != second.SWall || first.WWall != second.WWall {
		t.Fatalf("same seeded RNG generated different walls: first=%+v second=%+v", first, second)
	}
	if len(first.Items) != len(second.Items) {
		t.Fatalf("same seeded RNG generated different items: first=%+v second=%+v", first.Items, second.Items)
	}
	for i := range first.Items {
		if first.Items[i] != second.Items[i] {
			t.Fatalf("same seeded RNG generated different items: first=%+v second=%+v", first.Items, second.Items)
		}
	}
}
