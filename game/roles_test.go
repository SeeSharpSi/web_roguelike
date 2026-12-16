package game

import (
	"math/rand/v2"
	"reflect"
	"strings"
	"testing"
)

func TestRoleLabelsAndObjectives(t *testing.T) {
	tests := []struct {
		role      Role
		label     string
		objective string
	}{
		{Role{Kind: RoleKillPlayer, TargetSeat: 3}, "Kill player 3", "Eliminate player 3 indirectly: direct attacks on players are forbidden; the target must die to intruders, hazards, or area effects."},
		{Role{Kind: RoleKillIntruder}, "Kill an intruder", "Kill at least one intruder."},
		{Role{Kind: RoleExploreSector}, "Explore the sector", "Chart at least 20 rooms as a crew."},
		{Role{Kind: RoleFindKeycard}, "Find a keycard", "Recover a keycard and stay alive until the end."},
		{Role{Kind: RoleSurvive}, "Survive the expedition", "Stay alive until the game ends."},
		{Role{}, "", ""},
		{Role{Kind: RoleKind("unknown")}, "", ""},
		{Role{Kind: RoleKillPlayer}, "", ""},
	}
	for _, tt := range tests {
		if got := tt.role.Label(); got != tt.label {
			t.Errorf("Role%+v.Label() = %q, want %q", tt.role, got, tt.label)
		}
		if got := tt.role.ObjectiveText(); got != tt.objective {
			t.Errorf("Role%+v.ObjectiveText() = %q, want %q", tt.role, got, tt.objective)
		}
	}
}

func TestRoleComplete(t *testing.T) {
	tests := []struct {
		name    string
		role    Role
		alive   bool
		target  bool
		kills   int
		charted int
		keycard bool
		want    bool
	}{
		{"kill player target dead", Role{Kind: RoleKillPlayer, TargetSeat: 2}, true, false, 0, 0, false, true},
		{"kill player target alive", Role{Kind: RoleKillPlayer, TargetSeat: 2}, true, true, 0, 0, false, false},
		{"kill player no target", Role{Kind: RoleKillPlayer}, true, false, 0, 0, false, false},
		{"kill intruder none", Role{Kind: RoleKillIntruder}, true, true, 0, 0, false, false},
		{"kill intruder one", Role{Kind: RoleKillIntruder}, false, true, 1, 0, false, true},
		{"explore below threshold", Role{Kind: RoleExploreSector}, true, true, 0, RequiredExploreRooms - 1, false, false},
		{"explore at threshold", Role{Kind: RoleExploreSector}, false, true, 0, RequiredExploreRooms, false, true},
		{"find keycard missing alive", Role{Kind: RoleFindKeycard}, true, true, 0, 0, false, false},
		{"find keycard found alive", Role{Kind: RoleFindKeycard}, true, true, 0, 0, true, true},
		{"find keycard found dead", Role{Kind: RoleFindKeycard}, false, true, 0, 0, true, false},
		{"find keycard missing dead", Role{Kind: RoleFindKeycard}, false, true, 0, 0, false, false},
		{"survive alive", Role{Kind: RoleSurvive}, true, true, 0, 0, false, true},
		{"survive dead", Role{Kind: RoleSurvive}, false, true, 0, 0, false, false},
		{"zero role", Role{}, true, true, 5, 100, true, false},
		{"unknown role", Role{Kind: RoleKind("x")}, true, true, 5, 100, true, false},
	}
	for _, tt := range tests {
		if got := tt.role.Complete(tt.alive, tt.target, tt.kills, tt.charted, tt.keycard); got != tt.want {
			t.Errorf("%s: Complete() = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestAssignRolesReturnsOnePerSeat(t *testing.T) {
	if roles := AssignRoles(0); roles != nil {
		t.Fatalf("AssignRoles(0) = %v, want nil", roles)
	}
	if roles := AssignRoles(-3); roles != nil {
		t.Fatalf("AssignRoles(-3) = %v, want nil", roles)
	}
	for count := 1; count <= 8; count++ {
		roles := AssignRoles(count, rand.New(rand.NewPCG(7, uint64(count))))
		if len(roles) != count {
			t.Fatalf("AssignRoles(%d) length = %d", count, len(roles))
		}
		for seat, role := range roles {
			valid := false
			for _, kind := range roleKinds {
				if role.Kind == kind {
					valid = true
					break
				}
			}
			if !valid {
				t.Fatalf("count %d seat %d has invalid kind %q", count, seat+1, role.Kind)
			}
			if role.Kind == RoleKillPlayer {
				if count < 2 {
					t.Fatalf("single player received kill player role")
				}
				if role.TargetSeat < 1 || role.TargetSeat > count || role.TargetSeat == seat+1 {
					t.Fatalf("count %d seat %d invalid target seat %d", count, seat+1, role.TargetSeat)
				}
			} else if role.TargetSeat != 0 {
				t.Fatalf("count %d seat %d non-target role has target %d", count, seat+1, role.TargetSeat)
			}
		}
	}
}

func TestAssignRolesDeterministicAndVaried(t *testing.T) {
	first := AssignRoles(5, rand.New(rand.NewPCG(13, 29)))
	second := AssignRoles(5, rand.New(rand.NewPCG(13, 29)))
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("same seed produced different roles: %+v vs %+v", first, second)
	}

	rng := rand.New(rand.NewPCG(99, 101))
	seen := map[RoleKind]bool{}
	sawKillPlayer := false
	for range 500 {
		for _, role := range AssignRoles(4, rng) {
			seen[role.Kind] = true
			if role.Kind == RoleKillPlayer {
				sawKillPlayer = true
			}
		}
	}
	for _, kind := range roleKinds {
		if !seen[kind] {
			t.Errorf("AssignRoles did not produce role kind %q", kind)
		}
	}
	if !sawKillPlayer {
		t.Fatal("AssignRoles never produced RoleKillPlayer for multiplayer")
	}

	rng = rand.New(rand.NewPCG(3, 5))
	for range 100 {
		roles := AssignRoles(1, rng)
		if roles[0].Kind == RoleKillPlayer {
			t.Fatalf("single player assigned kill player: %+v", roles[0])
		}
		if !strings.Contains(roles[0].Label(), roles[0].Label()) || roles[0].Label() == "" {
			t.Fatalf("single player role has empty label: %+v", roles[0])
		}
	}
}
