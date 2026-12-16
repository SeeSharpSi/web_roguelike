package match

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"seesharpsi/web_roguelike/game"
)

func setSharedWall(world game.Map, from, to game.Pos, wall game.Wall) game.Map {
	fromRoom := world.Rooms[from]
	toRoom := world.Rooms[to]
	switch {
	case to.X == from.X+1:
		fromRoom.EWall = wall
		toRoom.WWall = wall
	case to.X == from.X-1:
		fromRoom.WWall = wall
		toRoom.EWall = wall
	case to.Y == from.Y+1:
		fromRoom.NWall = wall
		toRoom.SWall = wall
	case to.Y == from.Y-1:
		fromRoom.SWall = wall
		toRoom.NWall = wall
	}
	return world
}

func logContains(log []string, want string) bool {
	for _, entry := range log {
		if entry == want {
			return true
		}
	}
	return false
}

func TestBandageHealsAndCanTargetTeammate(t *testing.T) {
	t.Run("self heal uses rolled amount and caps at 100", func(t *testing.T) {
		world := mvpGridWorld(1, 1, game.Pos{X: 0, Y: 0})
		registry, _, participants, sessions := mvpActiveFixture(t, 1, world)
		participants[0].player.Health = 50
		participants[0].player.Inventory = []game.Item{{Type: game.ItemBandage, Power: 15}}
		snapshot := mvpSubmit(t, registry, sessions[0], Action{Kind: ActionUseItem, Item: game.ItemBandage})
		if snapshot.Viewer.Player.Health != 65 {
			t.Fatalf("health = %d, want 65", snapshot.Viewer.Player.Health)
		}
		if len(snapshot.Viewer.Player.Inventory) != 0 {
			t.Fatalf("bandage not consumed: %+v", snapshot.Viewer.Player.Inventory)
		}
		if !logContains(snapshot.Log, "Seat 1 used a bandage and healed 15 health.") {
			t.Fatalf("bandage log missing: %v", snapshot.Log)
		}

		registry, _, participants, sessions = mvpActiveFixture(t, 1, world)
		participants[0].player.Health = 95
		participants[0].player.Inventory = []game.Item{{Type: game.ItemBandage, Power: 18}}
		snapshot = mvpSubmit(t, registry, sessions[0], Action{Kind: ActionUseItem, Item: game.ItemBandage})
		if snapshot.Viewer.Player.Health != 100 {
			t.Fatalf("capped health = %d, want 100", snapshot.Viewer.Player.Health)
		}
	})

	t.Run("heal living teammate in same room", func(t *testing.T) {
		world := mvpGridWorld(1, 1, game.Pos{X: 0, Y: 0})
		registry, _, participants, sessions := mvpActiveFixture(t, 2, world)
		participants[0].player.Health = 40
		participants[0].player.Inventory = []game.Item{{Type: game.ItemBandage, Power: 20}}
		participants[1].player.Health = 30
		legal, ok := FindLegalAction(registrySnapshot(t, registry, sessions[0]), "use_item:bandage:player:"+participants[1].id)
		if !ok || legal.Action.TargetKind != TargetPlayer || legal.Action.TargetID != participants[1].id {
			t.Fatalf("teammate bandage legal action = %+v, %v", legal, ok)
		}
		mvpSubmit(t, registry, sessions[0], Action{Kind: ActionUseItem, Item: game.ItemBandage, TargetKind: TargetPlayer, TargetID: participants[1].id})
		after := mvpSubmit(t, registry, sessions[1], Action{Kind: ActionWait})
		if participants[0].player.Health != 40 {
			t.Fatalf("actor health = %d, want 40", participants[0].player.Health)
		}
		if participants[1].player.Health != 50 {
			t.Fatalf("target health = %d, want 50", participants[1].player.Health)
		}
		if len(participants[0].player.Inventory) != 0 {
			t.Fatalf("bandage not consumed: %+v", participants[0].player.Inventory)
		}
		if !logContains(after.Log, "Seat 1 used a bandage on Seat 2, healing 20 health.") {
			t.Fatalf("teammate bandage log missing: %v", after.Log)
		}
	})

	t.Run("rejects distant or invalid target", func(t *testing.T) {
		world := mvpGridWorld(2, 1, game.Pos{X: 0, Y: 0})
		registry, room, participants, sessions := mvpActiveFixture(t, 2, world)
		participants[0].player.Position = game.Pos{X: 0, Y: 0}
		participants[1].player.Position = game.Pos{X: 1, Y: 0}
		participants[0].player.Inventory = []game.Item{{Type: game.ItemBandage, Power: 15}}
		before := room.revision
		for _, action := range []Action{
			{Kind: ActionUseItem, Item: game.ItemBandage, TargetKind: TargetPlayer, TargetID: participants[1].id},
			{Kind: ActionUseItem, Item: game.ItemBandage, TargetKind: TargetPlayer, TargetID: "ghost"},
			{Kind: ActionUseItem, Item: game.ItemBandage, TargetKind: TargetIntruder, TargetID: participants[1].id},
		} {
			if _, err := registry.SubmitAction("TEST01", sessions[0], action); !errors.Is(err, ErrInvalidAction) {
				t.Fatalf("SubmitAction(%+v) error = %v, want ErrInvalidAction", action, err)
			}
		}
		if room.revision != before || participants[0].locked != nil {
			t.Fatal("invalid bandage target mutated match")
		}
		if len(participants[0].player.Inventory) != 1 {
			t.Fatal("invalid bandage target consumed item")
		}
	})
}

func registrySnapshot(t *testing.T, registry *Registry, session string) Snapshot {
	t.Helper()
	snapshot, err := registry.Snapshot("TEST01", session)
	if err != nil {
		t.Fatal(err)
	}
	return snapshot
}

func TestChargeArmsThenExplodesAndBreaksBarrier(t *testing.T) {
	world := mvpGridWorld(2, 2, game.Pos{X: 0, Y: 0})
	start := game.Pos{X: 0, Y: 0}
	east := game.Pos{X: 1, Y: 0}
	north := game.Pos{X: 0, Y: 1}
	world = setSharedWall(world, start, east, game.Wall{Type: game.WallDestructible, Health: 40})
	registry, room, participants, sessions := mvpActiveFixture(t, 2, world)
	participants[0].player.Inventory = []game.Item{{Type: game.ItemCharge, Power: 23}}
	participants[1].player.Health = 50
	room.intruders = []game.Enemy{game.NewIntruder("intruder-1", start)}
	room.intruders[0].Strength = 0
	room.intruders[0].Health = 20

	locked := mvpSubmit(t, registry, sessions[0], Action{Kind: ActionUseItem, Item: game.ItemCharge, Direction: "east"})
	if locked.Round != 1 || len(locked.ArmedCharges) != 0 {
		t.Fatalf("partial lock state = round %d charges %+v", locked.Round, locked.ArmedCharges)
	}
	afterPlace := mvpSubmit(t, registry, sessions[1], Action{Kind: ActionWait})
	if len(afterPlace.ArmedCharges) != 1 || afterPlace.ArmedCharges[0].ExplodesRound != 2 || afterPlace.ArmedCharges[0].Damage != 23 {
		t.Fatalf("armed charge state = %+v", afterPlace.ArmedCharges)
	}
	if len(participants[0].player.Inventory) != 0 {
		t.Fatalf("charge not consumed on arming: %+v", participants[0].player.Inventory)
	}
	if room.world.Rooms[start].EWall.Type != game.WallDestructible {
		t.Fatal("charge broke wall immediately instead of after one turn")
	}
	if !logContains(afterPlace.Log, "Seat 1 armed a charge on the east side.") {
		t.Fatalf("arming log missing: %v", afterPlace.Log)
	}
	if participants[1].player.Health != 50 || room.world.Rooms[start].EWall.Type != game.WallDestructible {
		t.Fatal("charge detonated on the same round it was placed")
	}

	mvpSubmit(t, registry, sessions[0], Action{Kind: ActionMove, Direction: "north"})
	healthAfterRoundOne := participants[0].player.Health
	after := mvpSubmit(t, registry, sessions[1], Action{Kind: ActionWait})
	if participants[0].player.Position != north || participants[0].player.Health != healthAfterRoundOne {
		t.Fatalf("placer after fleeing = %+v health %d, want %d", participants[0].player.Position, participants[0].player.Health, healthAfterRoundOne)
	}
	if participants[1].player.Health != 27 {
		t.Fatalf("same-room teammate health = %d, want 27", participants[1].player.Health)
	}
	if len(room.intruders) != 0 || participants[0].player.IntrudersKilled != 1 {
		t.Fatalf("intruder blast result = %+v kills=%d", room.intruders, participants[0].player.IntrudersKilled)
	}
	if room.world.Rooms[start].EWall.Type != game.WallEmpty || room.world.Rooms[east].WWall.Type != game.WallEmpty {
		t.Fatalf("destructible wall not cleared on both sides: %+v %+v", room.world.Rooms[start].EWall, room.world.Rooms[east].WWall)
	}
	if room.noise[start] != game.ChargeExplosionNoise-1 {
		t.Fatalf("explosion noise = %d, want %d", room.noise[start], game.ChargeExplosionNoise-1)
	}
	if len(after.ArmedCharges) != 0 {
		t.Fatalf("detonated charge retained: %+v", after.ArmedCharges)
	}
	for _, want := range []string{
		"A charge exploded on the east side.",
		"Seat 2 took 23 damage from the charge.",
		"An intruder died.",
	} {
		if !logContains(after.Log, want) {
			t.Fatalf("explosion log missing %q: %v", want, after.Log)
		}
	}
	if logContains(after.Log, "Seat 1 took 23 damage from the charge.") {
		t.Fatalf("fleeing placer was damaged by explosion: %v", after.Log)
	}
}

func TestChargeBarrierValidationAndBrokenDoor(t *testing.T) {
	world := mvpGridWorld(2, 1, game.Pos{X: 0, Y: 0})
	start := game.Pos{X: 0, Y: 0}
	east := game.Pos{X: 1, Y: 0}
	registry, room, participants, sessions := mvpActiveFixture(t, 1, world)
	participants[0].player.Inventory = []game.Item{{Type: game.ItemCharge, Power: 20}}

	// Closed door is legal and breaks into a permanently open broken door.
	world = setSharedWall(world, start, east, game.Wall{Type: game.WallDoor})
	room.world.Rooms[start].EWall = game.Wall{Type: game.WallDoor}
	room.world.Rooms[east].WWall = game.Wall{Type: game.WallDoor}
	legal := registrySnapshot(t, registry, sessions[0])
	found, ok := FindLegalAction(legal, "use_item:charge:east")
	if !ok || !strings.Contains(found.Label, "closed door") {
		t.Fatalf("closed-door charge legal action = %+v, %v", found, ok)
	}
	mvpSubmit(t, registry, sessions[0], Action{Kind: ActionUseItem, Item: game.ItemCharge, Direction: "east"})
	mvpSubmit(t, registry, sessions[0], Action{Kind: ActionWait})
	if wall := room.world.Rooms[start].EWall; wall.Type != game.WallDoor || !wall.Open || !wall.Broken {
		t.Fatalf("broken door wall = %+v, want open broken door", wall)
	}
	if wall := room.world.Rooms[east].WWall; wall != room.world.Rooms[start].EWall {
		t.Fatalf("broken door mirror mismatch: %+v vs %+v", wall, room.world.Rooms[start].EWall)
	}

	// Broken door cannot be targeted by a new charge or toggled by a keycard.
	participants[0].player.Inventory = []game.Item{{Type: game.ItemCharge, Power: 20}, {Type: game.ItemKeycard, Uses: 2}}
	if _, err := registry.SubmitAction("TEST01", sessions[0], Action{Kind: ActionUseItem, Item: game.ItemCharge, Direction: "east"}); !errors.Is(err, ErrInvalidAction) {
		t.Fatalf("charge on broken door error = %v, want ErrInvalidAction", err)
	}
	if _, err := registry.SubmitAction("TEST01", sessions[0], Action{Kind: ActionUseItem, Item: game.ItemKeycard, Direction: "east"}); !errors.Is(err, ErrInvalidAction) {
		t.Fatalf("keycard on broken door error = %v, want ErrInvalidAction", err)
	}

	// Open doors, indestructible walls, and empty passages reject charges.
	for _, tc := range []struct {
		name string
		wall game.Wall
	}{
		{"open door", game.Wall{Type: game.WallDoor, Open: true}},
		{"indestructible", game.Wall{Type: game.WallIndestructible}},
		{"empty", game.Wall{Type: game.WallEmpty}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			world2 := mvpGridWorld(2, 1, game.Pos{X: 0, Y: 0})
			world2 = setSharedWall(world2, start, east, tc.wall)
			reg2, _, parts2, sess2 := mvpActiveFixture(t, 1, world2)
			parts2[0].player.Inventory = []game.Item{{Type: game.ItemCharge, Power: 20}}
			if _, err := reg2.SubmitAction("TEST01", sess2[0], Action{Kind: ActionUseItem, Item: game.ItemCharge, Direction: "east"}); !errors.Is(err, ErrInvalidAction) {
				t.Fatalf("bad charge target error = %v, want ErrInvalidAction", err)
			}
		})
	}
}

func TestClapperThrowPathAndDistance(t *testing.T) {
	world := mvpGridWorld(3, 1, game.Pos{X: 0, Y: 0})
	registry, room, participants, sessions := mvpActiveFixture(t, 1, world)
	participants[0].player.Inventory = []game.Item{{Type: game.ItemClapper}}
	before := registrySnapshot(t, registry, sessions[0])
	for _, want := range []string{"use_item:clapper:east:1", "use_item:clapper:east:2"} {
		if _, ok := FindLegalAction(before, want); !ok {
			t.Fatalf("missing clapper legal action %q", want)
		}
	}
	if _, ok := FindLegalAction(before, "use_item:clapper:east:3"); ok {
		t.Fatal("clapper offered throw beyond 2 rooms")
	}
	snapshot := mvpSubmit(t, registry, sessions[0], Action{Kind: ActionUseItem, Item: game.ItemClapper, Direction: "east", Distance: 2})
	if room.noise[game.Pos{X: 2, Y: 0}] != game.ClapperNoise-1 {
		t.Fatalf("distance-2 clapper noise = %d, want %d", room.noise[game.Pos{X: 2, Y: 0}], game.ClapperNoise-1)
	}
	if len(snapshot.Viewer.Player.Inventory) != 0 {
		t.Fatalf("clapper not consumed: %+v", snapshot.Viewer.Player.Inventory)
	}
	if !logContains(snapshot.Log, "Seat 1 threw a clapper east (2 rooms).") {
		t.Fatalf("clapper log missing: %v", snapshot.Log)
	}

	// Closed door blocks throws; open door allows them.
	for _, open := range []bool{false, true} {
		world := mvpGridWorld(3, 1, game.Pos{X: 0, Y: 0})
		start := game.Pos{X: 0, Y: 0}
		middle := game.Pos{X: 1, Y: 0}
		world = setSharedWall(world, start, middle, game.Wall{Type: game.WallDoor, Open: open})
		reg, room, parts, sess := mvpActiveFixture(t, 1, world)
		parts[0].player.Inventory = []game.Item{{Type: game.ItemClapper}}
		if !open {
			if _, err := reg.SubmitAction("TEST01", sess[0], Action{Kind: ActionUseItem, Item: game.ItemClapper, Direction: "east", Distance: 2}); !errors.Is(err, ErrInvalidAction) {
				t.Fatalf("closed-door clapper error = %v, want ErrInvalidAction", err)
			}
			if room.noise[game.Pos{X: 1, Y: 0}] != 0 || len(parts[0].player.Inventory) != 1 {
				t.Fatal("closed-door clapper mutated state")
			}
			continue
		}
		mvpSubmit(t, reg, sess[0], Action{Kind: ActionUseItem, Item: game.ItemClapper, Direction: "east", Distance: 2})
		if room.noise[game.Pos{X: 2, Y: 0}] != game.ClapperNoise-1 {
			t.Fatalf("open-door clapper noise = %+v", room.noise)
		}
	}

	// A closed door on the second leg also blocks a 2-room throw.
	world2 := mvpGridWorld(3, 1, game.Pos{X: 0, Y: 0})
	world2 = setSharedWall(world2, game.Pos{X: 1, Y: 0}, game.Pos{X: 2, Y: 0}, game.Wall{Type: game.WallDoor})
	reg2, _, parts2, sess2 := mvpActiveFixture(t, 1, world2)
	parts2[0].player.Inventory = []game.Item{{Type: game.ItemClapper}}
	if _, err := reg2.SubmitAction("TEST01", sess2[0], Action{Kind: ActionUseItem, Item: game.ItemClapper, Direction: "east", Distance: 2}); !errors.Is(err, ErrInvalidAction) {
		t.Fatalf("second-leg closed-door clapper error = %v, want ErrInvalidAction", err)
	}
	snapshot2 := mvpSubmit(t, reg2, sess2[0], Action{Kind: ActionUseItem, Item: game.ItemClapper, Direction: "east", Distance: 1})
	if snapshot2.Viewer.Player.Position != (game.Pos{X: 0, Y: 0}) {
		t.Fatal("clapper moved player")
	}
}

func TestKeycardTogglesDoorsAndDepletes(t *testing.T) {
	world := mvpGridWorld(2, 1, game.Pos{X: 0, Y: 0})
	start := game.Pos{X: 0, Y: 0}
	east := game.Pos{X: 1, Y: 0}
	world = setSharedWall(world, start, east, game.Wall{Type: game.WallDoor})
	registry, room, participants, sessions := mvpActiveFixture(t, 1, world)
	participants[0].player.Inventory = []game.Item{{Type: game.ItemKeycard, Uses: 2}}
	participants[0].player.FoundKeycard = true

	before := registrySnapshot(t, registry, sessions[0])
	if _, ok := FindLegalAction(before, "use_item:keycard:east"); !ok {
		t.Fatal("missing keycard open action")
	}
	snapshot := mvpSubmit(t, registry, sessions[0], Action{Kind: ActionUseItem, Item: game.ItemKeycard, Direction: "east"})
	wall := room.world.Rooms[start].EWall
	if wall.Type != game.WallDoor || !wall.Open || wall.Broken || room.world.Rooms[east].WWall != wall {
		t.Fatalf("opened door = %+v mirror=%+v", wall, room.world.Rooms[east].WWall)
	}
	if got := snapshot.Viewer.Player.Inventory[0].Uses; got != 1 {
		t.Fatalf("keycard uses after open = %d, want 1", got)
	}
	if !logContains(snapshot.Log, "Seat 1 opened the east door.") {
		t.Fatalf("open log missing: %v", snapshot.Log)
	}

	afterOpen := registrySnapshot(t, registry, sessions[0])
	if found, ok := FindLegalAction(afterOpen, "use_item:keycard:east"); !ok || !strings.Contains(found.Label, "Close") {
		t.Fatalf("keycard close legal action = %+v, %v", found, ok)
	}
	snapshot = mvpSubmit(t, registry, sessions[0], Action{Kind: ActionUseItem, Item: game.ItemKeycard, Direction: "east"})
	wall = room.world.Rooms[start].EWall
	if wall.Open || wall.Broken {
		t.Fatalf("closed door = %+v, want closed unbroken", wall)
	}
	if got := snapshot.Viewer.Player.Inventory[0].Uses; got != 0 {
		t.Fatalf("keycard uses after close = %d, want 0", got)
	}
	if !logContains(snapshot.Log, "Seat 1 closed the east door.") {
		t.Fatalf("close log missing: %v", snapshot.Log)
	}

	afterClose := registrySnapshot(t, registry, sessions[0])
	if _, ok := FindLegalAction(afterClose, "use_item:keycard:east"); ok {
		t.Fatal("depleted keycard offered use action")
	}
	if _, err := registry.SubmitAction("TEST01", sessions[0], Action{Kind: ActionUseItem, Item: game.ItemKeycard, Direction: "east"}); !errors.Is(err, ErrInvalidAction) {
		t.Fatalf("0-use keycard error = %v, want ErrInvalidAction", err)
	}
	if len(participants[0].player.Inventory) != 1 || participants[0].player.Inventory[0].Type != game.ItemKeycard || !participants[0].player.FoundKeycard {
		t.Fatalf("depleted keycard inventory state = %+v found=%v", participants[0].player.Inventory, participants[0].player.FoundKeycard)
	}

	// Non-door walls are rejected.
	world2 := mvpGridWorld(2, 1, game.Pos{X: 0, Y: 0})
	world2 = setSharedWall(world2, start, east, game.Wall{Type: game.WallIndestructible})
	reg2, _, parts2, sess2 := mvpActiveFixture(t, 1, world2)
	parts2[0].player.Inventory = []game.Item{{Type: game.ItemKeycard, Uses: 2}}
	if _, err := reg2.SubmitAction("TEST01", sess2[0], Action{Kind: ActionUseItem, Item: game.ItemKeycard, Direction: "east"}); !errors.Is(err, ErrInvalidAction) {
		t.Fatalf("keycard on solid wall error = %v, want ErrInvalidAction", err)
	}
}

func TestGrenadeThrowDamagesTargetRoomOnly(t *testing.T) {
	world := mvpGridWorld(3, 1, game.Pos{X: 0, Y: 0})
	registry, room, participants, sessions := mvpActiveFixture(t, 3, world)
	target := game.Pos{X: 2, Y: 0}
	participants[0].player.Position = game.Pos{X: 0, Y: 0}
	participants[1].player.Position = target
	participants[1].player.Health = 20
	participants[2].player.Position = target
	participants[2].player.Health = 60
	participants[0].player.Inventory = []game.Item{{Type: game.ItemGrenade, Power: 27}}
	room.intruders = []game.Enemy{game.NewIntruder("intruder-1", target)}
	room.intruders[0].Strength = 0
	room.intruders[0].Health = 20
	participants[0].player.Strength = 1

	legal := registrySnapshot(t, registry, sessions[0])
	for _, want := range []string{"use_item:grenade:east:1", "use_item:grenade:east:2"} {
		if _, ok := FindLegalAction(legal, want); !ok {
			t.Fatalf("missing grenade legal action %q", want)
		}
	}
	mvpSubmit(t, registry, sessions[0], Action{Kind: ActionUseItem, Item: game.ItemGrenade, Direction: "east", Distance: 2})
	mvpSubmit(t, registry, sessions[1], Action{Kind: ActionWait})
	after := mvpSubmit(t, registry, sessions[2], Action{Kind: ActionWait})
	if participants[0].player.Health != 100 || !participants[0].player.Alive {
		t.Fatalf("thrower harmed: %+v", participants[0].player)
	}
	if participants[1].player.Alive || participants[1].player.Health != 0 {
		t.Fatalf("lethal target state = alive %v health %d", participants[1].player.Alive, participants[1].player.Health)
	}
	if !participants[2].player.Alive || participants[2].player.Health != 33 {
		t.Fatalf("target bystander state = alive %v health %d", participants[2].player.Alive, participants[2].player.Health)
	}
	if len(room.intruders) != 0 || participants[0].player.IntrudersKilled != 1 {
		t.Fatalf("grenade intruder result = %+v kills=%d", room.intruders, participants[0].player.IntrudersKilled)
	}
	if len(participants[0].player.Inventory) != 0 {
		t.Fatalf("grenade not consumed: %+v", participants[0].player.Inventory)
	}
	if room.noise[target] != game.GrenadeNoise-1 {
		t.Fatalf("grenade noise = %d, want %d", room.noise[target], game.GrenadeNoise-1)
	}
	for _, want := range []string{
		"Seat 1 threw a grenade east (2 rooms).",
		"Seat 2 took 27 damage from the grenade.",
		"Seat 2 died.",
		"Seat 3 took 27 damage from the grenade.",
		"An intruder died.",
	} {
		if !logContains(after.Log, want) {
			t.Fatalf("grenade log missing %q: %v", want, after.Log)
		}
	}
	if after.Status != Active || after.Round != 2 {
		t.Fatalf("after grenade status=%v round=%d", after.Status, after.Round)
	}
}

func TestGrenadeRespectsDoorsAndDistance(t *testing.T) {
	start := game.Pos{X: 0, Y: 0}
	middle := game.Pos{X: 1, Y: 0}
	for _, open := range []bool{false, true} {
		world := mvpGridWorld(3, 1, start)
		world = setSharedWall(world, start, middle, game.Wall{Type: game.WallDoor, Open: open})
		registry, _, participants, sessions := mvpActiveFixture(t, 1, world)
		participants[0].player.Inventory = []game.Item{{Type: game.ItemGrenade, Power: 25}}
		snapshot := registrySnapshot(t, registry, sessions[0])
		_, hasEast1 := FindLegalAction(snapshot, "use_item:grenade:east:1")
		if hasEast1 != open {
			t.Fatalf("open=%v east1 legal=%v", open, hasEast1)
		}
		_, hasEast2 := FindLegalAction(snapshot, "use_item:grenade:east:2")
		if hasEast2 != open {
			t.Fatalf("open=%v east2 legal=%v", open, hasEast2)
		}
		if !open {
			if _, err := registry.SubmitAction("TEST01", sessions[0], Action{Kind: ActionUseItem, Item: game.ItemGrenade, Direction: "east", Distance: 1}); !errors.Is(err, ErrInvalidAction) {
				t.Fatalf("closed-door grenade error = %v, want ErrInvalidAction", err)
			}
		}
	}
	world := mvpGridWorld(3, 1, start)
	world = setSharedWall(world, middle, game.Pos{X: 2, Y: 0}, game.Wall{Type: game.WallDoor})
	registry, _, participants, sessions := mvpActiveFixture(t, 1, world)
	participants[0].player.Inventory = []game.Item{{Type: game.ItemGrenade, Power: 25}}
	snapshot := registrySnapshot(t, registry, sessions[0])
	if _, ok := FindLegalAction(snapshot, "use_item:grenade:east:2"); ok {
		t.Fatal("grenade offered throw through second-leg closed door")
	}
	if _, ok := FindLegalAction(snapshot, "use_item:grenade:east:1"); !ok {
		t.Fatal("grenade missing first-leg throw")
	}
	if _, err := registry.SubmitAction("TEST01", sessions[0], Action{Kind: ActionUseItem, Item: game.ItemGrenade, Direction: "east", Distance: 3}); !errors.Is(err, ErrInvalidAction) {
		t.Fatalf("distance-3 grenade error = %v, want ErrInvalidAction", err)
	}
}

func TestReloadRevolverWithAmmoStack(t *testing.T) {
	t.Run("loads partial stack in one action and keeps remainder", func(t *testing.T) {
		world := mvpGridWorld(1, 1, game.Pos{X: 0, Y: 0})
		registry, _, participants, sessions := mvpActiveFixture(t, 1, world)
		participants[0].player.Inventory = []game.Item{
			{Type: game.ItemAmmo38, Count: 7},
			{Type: game.ItemRevolver},
		}
		before := registrySnapshot(t, registry, sessions[0])
		ids := make([]string, 0)
		for _, action := range LegalActions(before) {
			if action.Kind == ActionReload {
				ids = append(ids, action.ID)
			}
		}
		wantIDs := []string{
			"reload:ammo_38:revolver_38:1",
			"reload:ammo_38:revolver_38:2",
			"reload:ammo_38:revolver_38:3",
			"reload:ammo_38:revolver_38:4",
			"reload:ammo_38:revolver_38:5",
			"reload:ammo_38:revolver_38:6",
		}
		if !reflect.DeepEqual(ids, wantIDs) {
			t.Fatalf("reload legal actions = %v, want %v", ids, wantIDs)
		}
		chosen, ok := FindLegalAction(before, "reload:ammo_38:revolver_38:4")
		if !ok {
			t.Fatal("missing reload count 4 action")
		}
		after := mvpSubmit(t, registry, sessions[0], chosen.Action)
		if after.Round != 2 || len(after.Viewer.Player.Inventory) != 2 {
			t.Fatalf("reload result round=%d inventory=%+v", after.Round, after.Viewer.Player.Inventory)
		}
		if after.Viewer.Player.Inventory[0].Type != game.ItemAmmo38 || after.Viewer.Player.Inventory[0].Count != 3 {
			t.Fatalf("ammo after partial reload = %+v, want count 3", after.Viewer.Player.Inventory[0])
		}
		if after.Viewer.Player.Inventory[1].Type != game.ItemRevolver || after.Viewer.Player.Inventory[1].Loaded != 4 {
			t.Fatalf("revolver after reload = %+v, want loaded 4", after.Viewer.Player.Inventory[1])
		}
		if !logContains(after.Log, "Seat 1 reloaded a .38 revolver with 4 round(s).") {
			t.Fatalf("reload log missing: %v", after.Log)
		}
	})

	t.Run("full reload consumes stack and caps capacity", func(t *testing.T) {
		world := mvpGridWorld(1, 1, game.Pos{X: 0, Y: 0})
		registry, _, participants, sessions := mvpActiveFixture(t, 1, world)
		participants[0].player.Inventory = []game.Item{
			{Type: game.ItemRevolver, Loaded: 1},
			{Type: game.ItemAmmo38, Count: 5},
		}
		snapshot := mvpSubmit(t, registry, sessions[0], Action{Kind: ActionReload, Item: game.ItemAmmo38, Weapon: game.ItemRevolver, Count: 5})
		if len(snapshot.Viewer.Player.Inventory) != 1 || snapshot.Viewer.Player.Inventory[0].Type != game.ItemRevolver || snapshot.Viewer.Player.Inventory[0].Loaded != 6 {
			t.Fatalf("full reload inventory = %+v", snapshot.Viewer.Player.Inventory)
		}
	})

	t.Run("rejects invalid reloads", func(t *testing.T) {
		cases := []struct {
			name      string
			inventory []game.Item
			action    Action
		}{
			{"no revolver", []game.Item{{Type: game.ItemAmmo38, Count: 5}}, Action{Kind: ActionReload, Item: game.ItemAmmo38, Weapon: game.ItemRevolver, Count: 1}},
			{"no ammo", []game.Item{{Type: game.ItemRevolver}}, Action{Kind: ActionReload, Item: game.ItemAmmo38, Weapon: game.ItemRevolver, Count: 1}},
			{"full revolver", []game.Item{{Type: game.ItemRevolver, Loaded: 6}, {Type: game.ItemAmmo38, Count: 5}}, Action{Kind: ActionReload, Item: game.ItemAmmo38, Weapon: game.ItemRevolver, Count: 1}},
			{"zero count", []game.Item{{Type: game.ItemRevolver}, {Type: game.ItemAmmo38, Count: 5}}, Action{Kind: ActionReload, Item: game.ItemAmmo38, Weapon: game.ItemRevolver}},
			{"too many rounds", []game.Item{{Type: game.ItemRevolver}, {Type: game.ItemAmmo38, Count: 5}}, Action{Kind: ActionReload, Item: game.ItemAmmo38, Weapon: game.ItemRevolver, Count: 6}},
			{"wrong ammo", []game.Item{{Type: game.ItemRevolver}, {Type: game.ItemAmmo38, Count: 5}}, Action{Kind: ActionReload, Item: game.ItemCharge, Weapon: game.ItemRevolver, Count: 1}},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				world := mvpGridWorld(1, 1, game.Pos{X: 0, Y: 0})
				registry, room, participants, sessions := mvpActiveFixture(t, 1, world)
				participants[0].player.Inventory = tc.inventory
				before := room.revision
				if _, err := registry.SubmitAction("TEST01", sessions[0], tc.action); !errors.Is(err, ErrInvalidAction) {
					t.Fatalf("error = %v, want ErrInvalidAction", err)
				}
				if room.revision != before || participants[0].locked != nil {
					t.Fatal("invalid reload mutated match")
				}
			})
		}
	})
}

func TestItemInstanceStateSurvivesDropAndPickup(t *testing.T) {
	world := mvpGridWorld(1, 1, game.Pos{X: 0, Y: 0})
	registry, _, participants, sessions := mvpActiveFixture(t, 1, world)
	original := []game.Item{
		{Type: game.ItemBandage, Power: 19},
		{Type: game.ItemAmmo38, Count: 6},
		{Type: game.ItemKeycard, Uses: 4},
		{Type: game.ItemRevolver, Loaded: 3},
	}
	participants[0].player.Inventory = append([]game.Item(nil), original...)
	for _, item := range original {
		mvpSubmit(t, registry, sessions[0], Action{Kind: ActionDropItem, Item: item.Type})
	}
	// Pick up every dropped item type in deterministic order.
	for _, itemType := range []game.ItemType{game.ItemBandage, game.ItemAmmo38, game.ItemKeycard, game.ItemRevolver} {
		mvpSubmit(t, registry, sessions[0], Action{Kind: ActionPickup, Item: itemType})
	}
	got := participants[0].player.Inventory
	if len(got) != len(original) {
		t.Fatalf("restored inventory = %+v, want %+v", got, original)
	}
	byType := map[game.ItemType]game.Item{}
	for _, item := range got {
		byType[item.Type] = item
	}
	for _, want := range original {
		if byType[want.Type] != want {
			t.Fatalf("%s state after drop/pickup = %+v, want %+v", want.Type, byType[want.Type], want)
		}
	}
}

func TestEnsureKeycardRollsUses(t *testing.T) {
	world := mvpGridWorld(3, 3, game.Pos{X: 1, Y: 1})
	_, room, participants, _ := mvpLobbyFixture(t, 1, world)
	room.rng = newSeededRand(99)
	participants[0].player.Role = game.Role{Kind: game.RoleFindKeycard}
	room.ensureKeycardLocked()
	for _, roomAt := range world.Rooms {
		for _, item := range roomAt.Items {
			if item.Type != game.ItemKeycard {
				continue
			}
			if item.Uses < game.KeycardUsesMin || item.Uses > game.KeycardUsesMax {
				t.Fatalf("placed keycard uses = %d, want %d..%d", item.Uses, game.KeycardUsesMin, game.KeycardUsesMax)
			}
			return
		}
	}
	t.Fatal("ensureKeycardLocked did not place a keycard")
}

func TestViewerLastActionOutcomeReportsContestedPickupAndWait(t *testing.T) {
	world := mvpGridWorld(1, 1, game.Pos{X: 0, Y: 0})
	registry, room, participants, sessions := mvpActiveFixture(t, 2, world)
	start := game.Pos{X: 0, Y: 0}
	room.world.Rooms[start].Items = []game.Item{{Type: game.ItemAmmo38, Count: 6}}

	mvpSubmit(t, registry, sessions[0], Action{Kind: ActionPickup, Item: game.ItemAmmo38})
	after := mvpSubmit(t, registry, sessions[1], Action{Kind: ActionPickup, Item: game.ItemAmmo38})
	if after.Viewer.LastActionOutcome != "Failed to pick up .38 special: it was already taken or is no longer in the room." ||
		after.Viewer.LastActionRound != 1 {
		t.Fatalf("loser outcome = %q round %d", after.Viewer.LastActionOutcome, after.Viewer.LastActionRound)
	}
	winner := registrySnapshot(t, registry, sessions[0])
	if winner.Viewer.LastActionOutcome != "Picked up .38 special." || winner.Viewer.LastActionRound != 1 {
		t.Fatalf("winner outcome = %q round %d", winner.Viewer.LastActionOutcome, winner.Viewer.LastActionRound)
	}
	if !participants[0].player.HasItem(game.ItemAmmo38) || participants[1].player.HasItem(game.ItemAmmo38) {
		t.Fatalf("contested pickup inventories: p1=%+v p2=%+v", participants[0].player.Inventory, participants[1].player.Inventory)
	}

	// An uncontested pickup succeeds for the viewer who took it.
	room.world.Rooms[start].Items = []game.Item{{Type: game.ItemBandage, Power: 16}}
	mvpSubmit(t, registry, sessions[0], Action{Kind: ActionWait})
	afterPickup := mvpSubmit(t, registry, sessions[1], Action{Kind: ActionPickup, Item: game.ItemBandage})
	if afterPickup.Viewer.LastActionOutcome != "Picked up Bandage." || afterPickup.Viewer.LastActionRound != 2 {
		t.Fatalf("second pickup outcome = %q round %d", afterPickup.Viewer.LastActionOutcome, afterPickup.Viewer.LastActionRound)
	}

	// Wait outcomes are explicit too.
	mvpSubmit(t, registry, sessions[0], Action{Kind: ActionWait})
	waited := mvpSubmit(t, registry, sessions[1], Action{Kind: ActionWait})
	if waited.Viewer.LastActionOutcome != "Waited." || waited.Viewer.LastActionRound != 3 {
		t.Fatalf("wait outcome = %q round %d", waited.Viewer.LastActionOutcome, waited.Viewer.LastActionRound)
	}
}

func TestGrenadeExplosionLogAndOutcomeConfirmDestination(t *testing.T) {
	world := mvpGridWorld(2, 1, game.Pos{X: 0, Y: 0})
	registry, _, participants, sessions := mvpActiveFixture(t, 1, world)
	participants[0].player.Inventory = []game.Item{{Type: game.ItemGrenade, Power: 25}}
	after := mvpSubmit(t, registry, sessions[0], Action{Kind: ActionUseItem, Item: game.ItemGrenade, Direction: "east", Distance: 1})
	if after.Viewer.LastActionOutcome != "Threw grenade east (1 room); it exploded at (1, 0)." {
		t.Fatalf("grenade outcome = %q", after.Viewer.LastActionOutcome)
	}
	if !logContains(after.Log, "A grenade exploded at (1, 0).") {
		t.Fatalf("grenade explosion log missing: %v", after.Log)
	}
}
