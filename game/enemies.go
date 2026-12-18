package game

import (
	"math"
	"math/rand/v2"
)

type Enemy struct {
	ID       string
	Alive    bool
	Strength float64
	Stamina  int
	Health   int
	Type     EnemyType
	Position Pos

	// Cyborg disguise fields. DisguiseSeat is the player seat the cyborg
	// appears as to most viewers; AlternateDisguiseSeat is shown instead to
	// DisguiseSeat's player. Snapshots replace DisguiseSeat with the
	// viewer-specific visible seat and clear AlternateDisguiseSeat.
	DisguiseSeat          int
	AlternateDisguiseSeat int

	// KeycardUses is the remaining number of doors a cyborg keycard can open.
	// Zero means the cyborg has no usable keycard.
	KeycardUses int
}

type EnemyType = string

const (
	EnemyBasic    EnemyType = "basic"
	EnemyEnderlin EnemyType = "enderlin"
	EnemyMother   EnemyType = "mother"
	EnemyCyborg   EnemyType = "cyborg"

	// Legacy placeholder types retained for existing fixtures.
	EnemyAlien EnemyType = "enemy_alien"
	EnemyHuman EnemyType = "enemy_human"
)

const (
	EnemyBaseHealthMin = 30
	EnemyBaseHealthMax = 40
	EnemyBaseStrength  = 1.0
	EnemyBaseStamina   = 100

	EnemyPhaseChancePercent         = 25
	EnemyCyborgKeycardChancePercent = 25

	IntruderHealth     = 50
	IntruderStrength   = 1.0
	IntruderBaseDamage = 10
	PlayerBaseDamage   = 20
)

// NewIntruder creates the legacy placeholder intruder used by older fixtures.
// Game rooms spawn NewRandomEnemy instances instead.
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

func rollBaseEnemyStats(rng *rand.Rand) (health int, strength float64, stamina int) {
	health = EnemyBaseHealthMin + rng.IntN(EnemyBaseHealthMax-EnemyBaseHealthMin+1)
	return health, EnemyBaseStrength, EnemyBaseStamina
}

// NewEnemy creates an enemy of enemyType with rolled base stats. Mother rolls
// base stats and doubles health, strength, and stamina.
func NewEnemy(id string, enemyType EnemyType, pos Pos, rngs ...*rand.Rand) Enemy {
	rng := generationRand(rngs...)
	health, strength, stamina := rollBaseEnemyStats(rng)
	if enemyType == EnemyMother {
		health *= 2
		strength *= 2
		stamina *= 2
	}
	enemy := Enemy{
		ID:       id,
		Alive:    true,
		Strength: strength,
		Stamina:  stamina,
		Health:   health,
		Type:     enemyType,
		Position: pos,
	}
	if enemyType == EnemyCyborg && RollChance(EnemyCyborgKeycardChancePercent, rng) {
		enemy.KeycardUses = NewItem(ItemKeycard, rng).Uses
	}
	return enemy
}

// NewCyborg creates a cyborg with base stats, disguise seats, and a 25% chance
// to spawn with a usable keycard.
func NewCyborg(id string, pos Pos, disguiseSeat, alternateSeat int, rngs ...*rand.Rand) Enemy {
	rng := generationRand(rngs...)
	enemy := NewEnemy(id, EnemyCyborg, pos, rng)
	enemy.DisguiseSeat = disguiseSeat
	enemy.AlternateDisguiseSeat = alternateSeat
	return enemy
}

// NewRandomEnemy creates a random enemy type for a match. Cyborgs are only
// eligible when at least two player seats exist so they can satisfy their
// disguise constraints. Seeded rooms pass their room RNG to keep spawns
// reproducible.
func NewRandomEnemy(id string, pos Pos, playerSeats []int, rngs ...*rand.Rand) Enemy {
	rng := generationRand(rngs...)
	types := []EnemyType{EnemyBasic, EnemyEnderlin, EnemyMother}
	if len(playerSeats) >= 2 {
		types = append(types, EnemyCyborg)
	}
	enemyType := types[rng.IntN(len(types))]
	if enemyType != EnemyCyborg {
		return NewEnemy(id, enemyType, pos, rng)
	}
	disguiseIndex := rng.IntN(len(playerSeats))
	disguiseSeat := playerSeats[disguiseIndex]
	alternatives := make([]int, 0, len(playerSeats)-1)
	for _, seat := range playerSeats {
		if seat != disguiseSeat {
			alternatives = append(alternatives, seat)
		}
	}
	alternateSeat := alternatives[rng.IntN(len(alternatives))]
	return NewCyborg(id, pos, disguiseSeat, alternateSeat, rng)
}

// RollChance returns true percent of the time. Passing an RNG makes the roll
// deterministic for seeded rooms and tests.
func RollChance(percent int, rngs ...*rand.Rand) bool {
	if percent <= 0 {
		return false
	}
	if percent >= 100 {
		return true
	}
	rng := generationRand(rngs...)
	return rng.IntN(100) < percent
}

func (e Enemy) HasUsableKeycard() bool {
	return e.Type == EnemyCyborg && e.KeycardUses > 0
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
