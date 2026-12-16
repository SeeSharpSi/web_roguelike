package game

import "math/rand/v2"

type RoleKind string

const (
	RoleKillPlayer    RoleKind = "kill_player"
	RoleKillIntruder  RoleKind = "kill_intruder"
	RoleExploreSector RoleKind = "explore_sector"
	RoleFindKeycard   RoleKind = "find_keycard"
	RoleSurvive       RoleKind = "survive"
)

// RequiredExploreRooms is the placeholder exploration objective threshold.
const RequiredExploreRooms = 20

// Role is a player objective assigned at game start.
type Role struct {
	Kind       RoleKind
	TargetSeat int // 1-based target seat, only for RoleKillPlayer
}

func (r Role) Label() string {
	switch r.Kind {
	case RoleKillPlayer:
		if r.TargetSeat < 1 {
			return ""
		}
		return "Kill player " + itoa(r.TargetSeat)
	case RoleKillIntruder:
		return "Kill an intruder"
	case RoleExploreSector:
		return "Explore the sector"
	case RoleFindKeycard:
		return "Find a keycard"
	case RoleSurvive:
		return "Survive the expedition"
	default:
		return ""
	}
}

func (r Role) ObjectiveText() string {
	switch r.Kind {
	case RoleKillPlayer:
		if r.TargetSeat < 1 {
			return ""
		}
		return "Eliminate player " + itoa(r.TargetSeat) + " indirectly: direct attacks on players are forbidden; the target must die to intruders, hazards, or area effects."
	case RoleKillIntruder:
		return "Kill at least one intruder."
	case RoleExploreSector:
		return "Chart at least 20 rooms as a crew."
	case RoleFindKeycard:
		return "Recover a keycard and stay alive until the end."
	case RoleSurvive:
		return "Stay alive until the game ends."
	default:
		return ""
	}
}

func (r Role) Complete(alive bool, targetAlive bool, intrudersKilled int, chartedRooms int, foundKeycard bool) bool {
	switch r.Kind {
	case RoleKillPlayer:
		return r.TargetSeat >= 1 && !targetAlive
	case RoleKillIntruder:
		return intrudersKilled > 0
	case RoleExploreSector:
		return chartedRooms >= RequiredExploreRooms
	case RoleFindKeycard:
		return alive && foundKeycard
	case RoleSurvive:
		return alive
	default:
		return false
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	negative := n < 0
	if negative {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if negative {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

var roleKinds = []RoleKind{
	RoleKillPlayer,
	RoleKillIntruder,
	RoleExploreSector,
	RoleFindKeycard,
	RoleSurvive,
}

var nonTargetRoleKinds = []RoleKind{
	RoleKillIntruder,
	RoleExploreSector,
	RoleFindKeycard,
	RoleSurvive,
}

// AssignRoles returns one role per player; index i is seat i+1.
func AssignRoles(playerCount int, rngs ...*rand.Rand) []Role {
	if playerCount < 1 {
		return nil
	}
	rng := generationRand(rngs...)
	roles := make([]Role, playerCount)
	for i := range roles {
		seat := i + 1
		if playerCount < 2 {
			kind := nonTargetRoleKinds[rng.IntN(len(nonTargetRoleKinds))]
			roles[i] = Role{Kind: kind}
			continue
		}
		kind := roleKinds[rng.IntN(len(roleKinds))]
		if kind == RoleKillPlayer {
			target := rng.IntN(playerCount-1) + 1
			if target >= seat {
				target++
			}
			roles[i] = Role{Kind: kind, TargetSeat: target}
			continue
		}
		roles[i] = Role{Kind: kind}
	}
	return roles
}

var characterNames = []string{
	"Eli Rane",
	"Mira Voss",
	"Sana Quill",
	"Orrin Vale",
	"Niko Sable",
	"Tessa Wren",
	"Kael Dorne",
	"Lena Vey",
	"Arin Locke",
	"Iona Reed",
	"Dax Mercer",
	"Vera Flint",
	"Ren Ash",
	"Lyra Holt",
	"Silas Kest",
	"Nessa Ward",
	"Torin Hale",
	"Ada Venn",
	"Kira Thorne",
	"Ezra Marr",
}
