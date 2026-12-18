package game

import (
	"math/rand/v2"
	"testing"
)

func TestNewIntruder(t *testing.T) {
	pos := Pos{X: 4, Y: 7}
	e := NewIntruder("intruder-1", pos)
	if e.ID != "intruder-1" || !e.Alive || e.Type != EnemyAlien || e.Position != pos {
		t.Fatalf("unexpected intruder identity/state: %+v", e)
	}
	if e.Health != IntruderHealth || e.Strength != IntruderStrength || e.Stamina != 100 {
		t.Fatalf("unexpected intruder stats: %+v", e)
	}
}

func TestEnemyBaseAndMotherStats(t *testing.T) {
	rng := rand.New(rand.NewPCG(11, 22))
	for i := 0; i < 200; i++ {
		for _, enemyType := range []EnemyType{EnemyBasic, EnemyEnderlin, EnemyCyborg} {
			enemy := NewEnemy("e", enemyType, Pos{}, rng)
			if enemy.Health < EnemyBaseHealthMin || enemy.Health > EnemyBaseHealthMax {
				t.Fatalf("%s health = %d, want %d-%d", enemyType, enemy.Health, EnemyBaseHealthMin, EnemyBaseHealthMax)
			}
			if enemy.Strength != EnemyBaseStrength || enemy.Stamina != EnemyBaseStamina {
				t.Fatalf("%s stats = %+v, want base strength/stamina", enemyType, enemy)
			}
		}
		mother := NewEnemy("m", EnemyMother, Pos{}, rng)
		if mother.Health < 2*EnemyBaseHealthMin || mother.Health > 2*EnemyBaseHealthMax {
			t.Fatalf("mother health = %d, want %d-%d", mother.Health, 2*EnemyBaseHealthMin, 2*EnemyBaseHealthMax)
		}
		if mother.Strength != 2*EnemyBaseStrength || mother.Stamina != 2*EnemyBaseStamina {
			t.Fatalf("mother stats = %+v, want double base", mother)
		}
	}
}

func TestCyborgKeycardChanceAndDisguiseSeats(t *testing.T) {
	rng := rand.New(rand.NewPCG(101, 202))
	withKeycard := 0
	const rolls = 2000
	for i := 0; i < rolls; i++ {
		enemy := NewCyborg("c", Pos{}, 2, 1, rng)
		if enemy.Type != EnemyCyborg || enemy.Health < EnemyBaseHealthMin || enemy.Health > EnemyBaseHealthMax {
			t.Fatalf("cyborg stats/type = %+v", enemy)
		}
		if enemy.DisguiseSeat != 2 || enemy.AlternateDisguiseSeat != 1 {
			t.Fatalf("cyborg disguise = %+v", enemy)
		}
		if enemy.HasUsableKeycard() {
			withKeycard++
			if enemy.KeycardUses < KeycardUsesMin || enemy.KeycardUses > KeycardUsesMax {
				t.Fatalf("cyborg keycard uses = %d, want %d-%d", enemy.KeycardUses, KeycardUsesMin, KeycardUsesMax)
			}
		}
	}
	if withKeycard < 350 || withKeycard > 650 {
		t.Fatalf("cyborg keycard spawns = %d/%d, want roughly 25%%", withKeycard, rolls)
	}
}

func TestRandomEnemyAlwaysUsesValidDisguiseAndExcludesCyborgSolo(t *testing.T) {
	seats := []int{1, 2, 3}
	seen := map[EnemyType]bool{}
	rng := rand.New(rand.NewPCG(7, 9))
	for i := 0; i < 500; i++ {
		enemy := NewRandomEnemy("e", Pos{}, seats, rng)
		seen[enemy.Type] = true
		switch enemy.Type {
		case EnemyBasic, EnemyEnderlin, EnemyMother:
		case EnemyCyborg:
			if enemy.DisguiseSeat < 1 || enemy.DisguiseSeat > 3 {
				t.Fatalf("cyborg disguise seat = %d, want existing seat", enemy.DisguiseSeat)
			}
			if enemy.AlternateDisguiseSeat < 1 || enemy.AlternateDisguiseSeat > 3 || enemy.AlternateDisguiseSeat == enemy.DisguiseSeat {
				t.Fatalf("cyborg alternate disguise = %d, base = %d", enemy.AlternateDisguiseSeat, enemy.DisguiseSeat)
			}
		default:
			t.Fatalf("unexpected random enemy type %q", enemy.Type)
		}
	}
	for _, enemyType := range []EnemyType{EnemyBasic, EnemyEnderlin, EnemyMother, EnemyCyborg} {
		if !seen[enemyType] {
			t.Fatalf("random spawn sample never produced %q", enemyType)
		}
	}

	soloRng := rand.New(rand.NewPCG(3, 4))
	for i := 0; i < 200; i++ {
		if enemy := NewRandomEnemy("e", Pos{}, []int{1}, soloRng); enemy.Type == EnemyCyborg {
			t.Fatalf("solo spawn produced cyborg: %+v", enemy)
		}
	}
}

func TestAttackDamageFormulas(t *testing.T) {
	tests := []struct {
		name     string
		strength float64
		player   int
		intruder int
	}{
		{"zero floors at one", 0, 1, 1},
		{"negative floors at one", -2, 1, 1},
		{"half", 0.5, 10, 5},
		{"base", 1.0, 20, 10},
		{"fractional round", 0.82, 16, 8},
		{"high", 2.5, 50, 25},
	}
	for _, tt := range tests {
		if got := PlayerAttackDamage(tt.strength); got != tt.player {
			t.Errorf("%s: PlayerAttackDamage(%v) = %d, want %d", tt.name, tt.strength, got, tt.player)
		}
		if got := IntruderAttackDamage(tt.strength); got != tt.intruder {
			t.Errorf("%s: IntruderAttackDamage(%v) = %d, want %d", tt.name, tt.strength, got, tt.intruder)
		}
	}
}
