package game

import "math"

type Enemy struct {
	ID       string
	Alive    bool
	Strength float64
	Stamina  int
	Health   int
	Type     EnemyType
	Position Pos
}

type EnemyType = string

const (
	EnemyAlien EnemyType = "enemy_alien"
	EnemyHuman EnemyType = "enemy_human"
)

const (
	IntruderHealth     = 50
	IntruderStrength   = 1.0
	IntruderBaseDamage = 10
	PlayerBaseDamage   = 20
)

func NewIntruder(id string, pos Pos) Enemy {
	return Enemy{
		ID:       id,
		Alive:    true,
		Type:     EnemyAlien,
		Strength: IntruderStrength,
		Stamina:  100,
		Health:   IntruderHealth,
		Position: pos,
	}
}

func PlayerAttackDamage(strength float64) int {
	damage := int(math.Round(PlayerBaseDamage * strength))
	if damage < 1 {
		return 1
	}
	return damage
}

func IntruderAttackDamage(strength float64) int {
	damage := int(math.Round(IntruderBaseDamage * strength))
	if damage < 1 {
		return 1
	}
	return damage
}
