package match

import (
	"math/rand/v2"
	"testing"

	"seesharpsi/web_roguelike/game"
)

func TestEnderlinMovesThroughClosedDoorsAndPhasesWalls(t *testing.T) {
	world := mvpGridWorld(2, 1, game.Pos{X: 0, Y: 0})
	world = setSharedWall(world, game.Pos{X: 0, Y: 0}, game.Pos{X: 1, Y: 0}, game.Wall{Type: game.WallDoor})
	_, room, _, _ := mvpActiveFixture(t, 1, world)
	enemy := game.NewEnemy("e", game.EnemyEnderlin, game.Pos{X: 0, Y: 0})
	room.intruders = []game.Enemy{enemy}
	room.moveIntruderLocked(&room.intruders[0], game.Pos{X: 1, Y: 0})
	if room.intruders[0].Position != (game.Pos{X: 1, Y: 0}) {
		t.Fatalf("enderlin did not move through closed door: %+v", room.intruders[0].Position)
	}
	door, _ := room.world.WallAt(game.Pos{X: 0, Y: 0}, "east")
	if door.Open || door.Broken {
		t.Fatalf("enderlin should pass through closed door without opening it: %+v", door)
	}

	wallWorld := mvpGridWorld(2, 1, game.Pos{X: 0, Y: 0})
	wallWorld = setSharedWall(wallWorld, game.Pos{X: 0, Y: 0}, game.Pos{X: 1, Y: 0}, game.Wall{Type: game.WallIndestructible})
	_, wallRoom, _, _ := mvpActiveFixture(t, 1, wallWorld)
	var blocked, phased bool
	for seed := uint64(1); seed <= 100 && !(blocked && phased); seed++ {
		wallRoom.intruders = []game.Enemy{game.NewEnemy("e", game.EnemyEnderlin, game.Pos{X: 0, Y: 0})}
		wallRoom.rng = rand.New(rand.NewPCG(seed, seed*31+7))
		wallRoom.moveIntruderLocked(&wallRoom.intruders[0], game.Pos{X: 1, Y: 0})
		if wallRoom.intruders[0].Position == (game.Pos{X: 1, Y: 0}) {
			phased = true
		} else if wallRoom.intruders[0].Position == (game.Pos{X: 0, Y: 0}) {
			blocked = true
		}
	}
	if !blocked || !phased {
		t.Fatalf("enderlin wall attempt outcomes blocked=%v phased=%v, want both", blocked, phased)
	}
}

func TestMotherBreaksClosedDoorsWithoutMoving(t *testing.T) {
	world := mvpGridWorld(2, 1, game.Pos{X: 0, Y: 0})
	world = setSharedWall(world, game.Pos{X: 0, Y: 0}, game.Pos{X: 1, Y: 0}, game.Wall{Type: game.WallDoor})
	_, room, _, _ := mvpActiveFixture(t, 1, world)
	room.intruders = []game.Enemy{game.NewEnemy("m", game.EnemyMother, game.Pos{X: 0, Y: 0})}
	room.moveIntruderLocked(&room.intruders[0], game.Pos{X: 1, Y: 0})
	if room.intruders[0].Position != (game.Pos{X: 0, Y: 0}) {
		t.Fatalf("mother moved while breaking door: %+v", room.intruders[0].Position)
	}
	east, _ := room.world.WallAt(game.Pos{X: 0, Y: 0}, "east")
	west, _ := room.world.WallAt(game.Pos{X: 1, Y: 0}, "west")
	if !east.Broken || !east.Open || east != west {
		t.Fatalf("mother did not break mirrored door: east=%+v west=%+v", east, west)
	}
	foundLog := false
	for _, entry := range room.log {
		if entry == "An intruder broke a door." {
			foundLog = true
		}
	}
	if !foundLog {
		t.Fatalf("missing broken-door log: %v", room.log)
	}
}

func TestCyborgOpensDoorsWithKeycardUntilItBreaks(t *testing.T) {
	world := mvpGridWorld(2, 1, game.Pos{X: 0, Y: 0})
	world = setSharedWall(world, game.Pos{X: 0, Y: 0}, game.Pos{X: 1, Y: 0}, game.Wall{Type: game.WallDoor})
	_, room, _, _ := mvpActiveFixture(t, 1, world)
	cyborg := game.NewEnemy("c", game.EnemyCyborg, game.Pos{X: 0, Y: 0})
	cyborg.DisguiseSeat = 1
	cyborg.KeycardUses = 2
	room.intruders = []game.Enemy{cyborg}
	room.moveIntruderLocked(&room.intruders[0], game.Pos{X: 1, Y: 0})
	east, _ := room.world.WallAt(game.Pos{X: 0, Y: 0}, "east")
	if !east.Open || east.Broken {
		t.Fatalf("cyborg keycard should open door, not break it: %+v", east)
	}
	if room.intruders[0].Position != (game.Pos{X: 0, Y: 0}) || room.intruders[0].KeycardUses != 1 {
		t.Fatalf("cyborg after opening door = %+v", room.intruders[0])
	}

	room.moveIntruderLocked(&room.intruders[0], game.Pos{X: 1, Y: 0})
	if room.intruders[0].Position != (game.Pos{X: 1, Y: 0}) {
		t.Fatalf("cyborg did not move through opened door: %+v", room.intruders[0].Position)
	}

	closedWorld := mvpGridWorld(2, 1, game.Pos{X: 0, Y: 0})
	closedWorld = setSharedWall(closedWorld, game.Pos{X: 0, Y: 0}, game.Pos{X: 1, Y: 0}, game.Wall{Type: game.WallDoor})
	_, closedRoom, _, _ := mvpActiveFixture(t, 1, closedWorld)
	brokenCard := game.NewEnemy("c", game.EnemyCyborg, game.Pos{X: 0, Y: 0})
	brokenCard.KeycardUses = 0
	closedRoom.intruders = []game.Enemy{brokenCard}
	closedRoom.moveIntruderLocked(&closedRoom.intruders[0], game.Pos{X: 1, Y: 0})
	closedDoor, _ := closedRoom.world.WallAt(game.Pos{X: 0, Y: 0}, "east")
	if closedRoom.intruders[0].Position != (game.Pos{X: 0, Y: 0}) || closedDoor.Open || closedDoor.Broken {
		t.Fatalf("cyborg without keycard passed/opened door: enemy=%+v door=%+v", closedRoom.intruders[0], closedDoor)
	}
}

func TestCyborgKeycardBreaksAfterLastUse(t *testing.T) {
	world := mvpGridWorld(2, 1, game.Pos{X: 0, Y: 0})
	world = setSharedWall(world, game.Pos{X: 0, Y: 0}, game.Pos{X: 1, Y: 0}, game.Wall{Type: game.WallDoor})
	_, room, _, _ := mvpActiveFixture(t, 1, world)
	cyborg := game.NewEnemy("c", game.EnemyCyborg, game.Pos{X: 0, Y: 0})
	cyborg.KeycardUses = 1
	room.intruders = []game.Enemy{cyborg}
	room.moveIntruderLocked(&room.intruders[0], game.Pos{X: 1, Y: 0})
	if room.intruders[0].KeycardUses != 0 || room.intruders[0].HasUsableKeycard() {
		t.Fatalf("cyborg keycard did not break after last use: %+v", room.intruders[0])
	}
}

func TestCyborgSnapshotDisguiseIsViewerSpecific(t *testing.T) {
	world := mvpGridWorld(1, 1, game.Pos{X: 0, Y: 0})
	registry, room, _, sessions := mvpActiveFixture(t, 3, world)
	cyborg := game.NewEnemy("c", game.EnemyCyborg, game.Pos{X: 0, Y: 0})
	cyborg.DisguiseSeat = 2
	cyborg.AlternateDisguiseSeat = 1
	room.intruders = []game.Enemy{cyborg}

	want := []int{2, 1, 2}
	for index, session := range sessions {
		snapshot, err := registry.Snapshot("TEST01", session)
		if err != nil {
			t.Fatal(err)
		}
		if len(snapshot.Intruders) != 1 {
			t.Fatalf("viewer %d intruders = %+v", index+1, snapshot.Intruders)
		}
		visible := snapshot.Intruders[0]
		if visible.DisguiseSeat != want[index] {
			t.Fatalf("viewer seat %d sees disguise %d, want %d", index+1, visible.DisguiseSeat, want[index])
		}
		if visible.DisguiseSeat == index+1 {
			t.Fatalf("viewer seat %d sees cyborg as itself", index+1)
		}
		if visible.AlternateDisguiseSeat != 0 {
			t.Fatalf("snapshot leaked alternate disguise: %+v", visible)
		}
	}
}
