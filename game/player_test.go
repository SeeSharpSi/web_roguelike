package game

import (
	"math/rand/v2"
	"reflect"
	"testing"
)

func TestGeneratePlayerReproducesWholePlayerFromSeed(t *testing.T) {
	first := Player{}
	first.Generate_player(rand.New(rand.NewPCG(31, 47)))

	second := Player{}
	second.Generate_player(rand.New(rand.NewPCG(31, 47)))

	if !reflect.DeepEqual(first, second) {
		t.Fatalf("same seeded RNG generated different players: first=%+v second=%+v", first, second)
	}
}

func TestGeneratePlayerResetsPositionFromSeed(t *testing.T) {
	fresh := Player{}
	fresh.Generate_player(rand.New(rand.NewPCG(59, 83)))

	reused := Player{
		Position:        Pos{X: 4, Y: 9},
		Role:            Role{Kind: RoleKillPlayer, TargetSeat: 2},
		Inventory:       []Item{{Type: ItemKeycard}},
		FoundKeycard:    true,
		IntrudersKilled: 3,
	}
	reused.Generate_player(rand.New(rand.NewPCG(59, 83)))

	if reused.Position != (Pos{}) {
		t.Fatalf("regenerated player position = %+v, want zero", reused.Position)
	}
	if reused.Role != (Role{}) {
		t.Fatalf("regenerated player role = %+v, want zero", reused.Role)
	}
	if reused.Inventory != nil {
		t.Fatalf("regenerated player inventory = %+v, want nil", reused.Inventory)
	}
	if reused.FoundKeycard || reused.IntrudersKilled != 0 {
		t.Fatalf("regenerated player status not reset: found=%v kills=%d", reused.FoundKeycard, reused.IntrudersKilled)
	}
	if !reflect.DeepEqual(reused, fresh) {
		t.Fatalf("regenerated player differs from fresh player: reused=%+v fresh=%+v", reused, fresh)
	}
}

func TestGeneratePlayerProducesValidVariedCharacters(t *testing.T) {
	const generations = 2048
	rng := rand.New(rand.NewPCG(101, 203))
	names := make(map[string]bool)
	health := make(map[int]bool)
	stamina := make(map[int]bool)

	for index := range generations {
		player := Player{}
		player.Generate_player(rng)

		nameIsValid := false
		for _, name := range characterNames {
			if player.Name == name {
				nameIsValid = true
				break
			}
		}
		if !nameIsValid {
			t.Fatalf("generation %d produced unknown character name %q", index, player.Name)
		}
		if player.Role != (Role{}) {
			t.Fatalf("generation %d assigned role %+v, want zero", index, player.Role)
		}
		if player.Position != (Pos{}) || player.Inventory != nil || player.FoundKeycard || player.IntrudersKilled != 0 {
			t.Fatalf("generation %d did not leave role-specific state empty: %+v", index, player)
		}
		if !player.Alive {
			t.Fatalf("generation %d produced inactive player %+v", index, player)
		}
		if player.Health < 83 || player.Health > 100 {
			t.Fatalf("generation %d health = %d, want 83..100", index, player.Health)
		}
		if player.Stamina < 50 || player.Stamina > 100 {
			t.Fatalf("generation %d stamina = %d, want 50..100", index, player.Stamina)
		}
		if player.Strength < 0.80 || player.Strength > 1.00 {
			t.Fatalf("generation %d strength = %.2f, want 0.80..1.00", index, player.Strength)
		}

		names[player.Name] = true
		health[player.Health] = true
		stamina[player.Stamina] = true
	}

	if len(names) < 2 {
		t.Fatalf("generated names did not vary: %v", names)
	}
	if len(health) < 2 {
		t.Fatalf("generated health values did not vary: %v", health)
	}
	if len(stamina) < 2 {
		t.Fatalf("generated stamina values did not vary: %v", stamina)
	}
}
