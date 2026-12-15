package game

import "testing"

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
