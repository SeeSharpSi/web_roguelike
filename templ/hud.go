package templ

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"seesharpsi/web_roguelike/game"
	"seesharpsi/web_roguelike/match"
)

type hudWall struct {
	Direction string
	Label     string
	Class     string
}

type hudItem struct {
	Type           string
	Name           string
	Glyph          string
	Class          string
	Description    string
	StackLabel     string
	CanUse         bool
	NeedsDirection bool
	NeedsDistance  bool
	Unusable       bool
}

type hudHealTarget struct {
	ID    string
	Label string
}

type hudAttackTarget struct {
	Kind   string
	ID     string
	Label  string
	Detail string
}

type hudIntruder struct {
	ID            string
	Type          string
	Health        int
	PositionLabel string
	SameRoom      bool
}

func playerNumber(snapshot match.Snapshot, playerID string) int {
	for index, player := range snapshot.Players {
		if player.ID == playerID {
			if player.Seat > 0 {
				return player.Seat
			}
			return index + 1
		}
	}
	return 0
}

func coordinateLabel(position game.Pos, length int) string {
	column := position.X + 1
	letters := ""
	for column > 0 {
		column--
		letters = string(rune('A'+column%26)) + letters
		column /= 26
	}
	return letters + strconv.Itoa(length-position.Y)
}

func mapProgressStyle(snapshot match.Snapshot) string {
	total := snapshot.World.Width * snapshot.World.Length
	if total < 1 {
		return "width: 0%"
	}
	progress := math.Min(100, float64(len(snapshot.World.Explored))*100/float64(total))
	return fmt.Sprintf("width: %.2f%%", progress)
}

func currentRoom(snapshot match.Snapshot) *game.Room {
	return snapshot.World.Rooms[snapshot.Viewer.Player.Position]
}

func currentRoomWalls(snapshot match.Snapshot) []hudWall {
	room := currentRoom(snapshot)
	if room == nil {
		return []hudWall{{Direction: "Current room", Label: "Room data unavailable", Class: "unknown"}}
	}
	return []hudWall{
		{Direction: "N", Label: wallDescription(room.NWall), Class: wallClass(room.NWall.Type)},
		{Direction: "S", Label: wallDescription(room.SWall), Class: wallClass(room.SWall.Type)},
		{Direction: "E", Label: wallDescription(room.EWall), Class: wallClass(room.EWall.Type)},
		{Direction: "W", Label: wallDescription(room.WWall), Class: wallClass(room.WWall.Type)},
	}
}

func roomDescription(snapshot match.Snapshot) string {
	walls := currentRoomWalls(snapshot)
	if len(walls) == 1 && walls[0].Class == "unknown" {
		return walls[0].Label + "."
	}
	descriptions := make([]string, 0, len(walls))
	for _, wall := range walls {
		descriptions = append(descriptions, wall.Direction+": "+wall.Label)
	}
	return strings.Join(descriptions, ". ") + "."
}

func wallDescription(wall game.Wall) string {
	switch wall.Type {
	case game.WallEmpty:
		return "Open passage"
	case game.WallDoor:
		if wall.Broken {
			return "Broken door"
		}
		if wall.Open {
			return "Open door"
		}
		return "Closed door"
	case game.WallHiddenDoor:
		if wall.Broken {
			return "Broken hidden door"
		}
		if wall.Open {
			return "Open hidden door"
		}
		return "Closed hidden door"
	case game.WallIndestructible:
		return "Standard wall"
	case game.WallDestructible:
		return fmt.Sprintf("Destructible wall · %d integrity", wall.Health)
	default:
		return "Unknown wall"
	}
}

func wallClass(wallType game.WallType) string {
	switch wallType {
	case game.WallEmpty:
		return "open"
	case game.WallDoor, game.WallHiddenDoor:
		return "door"
	case game.WallDestructible:
		return "damaged"
	case game.WallIndestructible:
		return "normal"
	default:
		return "unknown"
	}
}

func roomDamageCount(snapshot match.Snapshot) int {
	room := currentRoom(snapshot)
	if room == nil {
		return 0
	}
	count := 0
	for _, wall := range [...]game.Wall{room.NWall, room.EWall, room.SWall, room.WWall} {
		if wall.Type == game.WallDestructible {
			count++
		}
	}
	return count
}

func roomSignalClass(snapshot match.Snapshot) string {
	if roomDamageCount(snapshot) > 0 {
		return "room-signal room-signal-warning"
	}
	return "room-signal"
}

func roomSignalTitle(snapshot match.Snapshot) string {
	if roomDamageCount(snapshot) > 0 {
		return "LOCAL WARNING"
	}
	return "LOCAL SCAN"
}

func roomSignalCopy(snapshot match.Snapshot) string {
	if count := roomDamageCount(snapshot); count > 0 {
		if count == 1 {
			return "1 destructible wall detected in this room."
		}
		return fmt.Sprintf("%d destructible walls detected in this room.", count)
	}
	return "No destructible walls detected in this room."
}

func directiveCopy(snapshot match.Snapshot) string {
	if roleLabel(snapshot.Viewer.Player.Role) != "" {
		if objective := roleObjective(snapshot.Viewer.Player.Role); objective != "" {
			return objective
		}
		return "Follow your assigned objective while exploring the shared sector."
	}
	return "No role assigned. Explore to reveal more of the shared sector."
}

func directiveStatus(snapshot match.Snapshot) string {
	if roleLabel(snapshot.Viewer.Player.Role) == "" {
		return "AWAITING DIRECTIVE"
	}
	switch snapshot.Status {
	case match.Finished:
		if snapshot.Viewer.Winner {
			return "WINNER · OBJECTIVE COMPLETE"
		}
		if snapshot.Viewer.ObjectiveComplete {
			return "OBJECTIVE COMPLETE"
		}
		return "OBJECTIVE INCOMPLETE"
	case match.Active:
		if !snapshot.Viewer.Player.Alive {
			return "INACTIVE"
		}
		if snapshot.Viewer.Locked {
			return "ACTION LOCKED"
		}
		return "IN PROGRESS"
	case match.Lobby:
		return "PENDING START"
	default:
		return ""
	}
}

func roleLabel(role game.Role) string {
	return strings.TrimSpace(role.Label())
}

func roleObjective(role game.Role) string {
	return strings.TrimSpace(role.ObjectiveText())
}

func livingPlayerCount(snapshot match.Snapshot) int {
	count := 0
	for _, participant := range snapshot.Players {
		if participant.Player.Alive {
			count++
		}
	}
	return count
}

func lockedLivingCount(snapshot match.Snapshot) int {
	count := 0
	for _, participant := range snapshot.Players {
		if participant.Player.Alive && participant.Locked {
			count++
		}
	}
	return count
}

func roundStatusLabel(snapshot match.Snapshot) string {
	if snapshot.MaxRounds > 0 {
		return fmt.Sprintf("Round %d / %d", snapshot.Round, snapshot.MaxRounds)
	}
	return fmt.Sprintf("Round %d", snapshot.Round)
}

func roundCompactLabel(snapshot match.Snapshot) string {
	if snapshot.MaxRounds > 0 {
		return fmt.Sprintf("ROUND %d / %d", snapshot.Round, snapshot.MaxRounds)
	}
	return fmt.Sprintf("ROUND %d", snapshot.Round)
}

func lockedStatusLabel(snapshot match.Snapshot) string {
	return fmt.Sprintf("%d / %d LOCKED IN", lockedLivingCount(snapshot), livingPlayerCount(snapshot))
}

func viewerCanAct(snapshot match.Snapshot) bool {
	return snapshot.Status == match.Active && snapshot.Viewer.Player.Alive && !snapshot.Viewer.Locked
}

func hostCanResolvePending(snapshot match.Snapshot) bool {
	return snapshot.Status == match.Active &&
		snapshot.Viewer.ID == snapshot.HostPlayerID &&
		livingPlayerCount(snapshot) > lockedLivingCount(snapshot)
}

func roomItemCount(snapshot match.Snapshot) int {
	room := currentRoom(snapshot)
	if room == nil {
		return 0
	}
	return len(room.Items)
}

func roomFullForDrop(snapshot match.Snapshot) bool {
	return roomItemCount(snapshot) >= match.MaxRoomItems
}

func dropDisabled(snapshot match.Snapshot) bool {
	return !viewerCanAct(snapshot) || roomFullForDrop(snapshot)
}

func actionBannerClass(snapshot match.Snapshot) string {
	if snapshot.Status == match.Active {
		if !snapshot.Viewer.Player.Alive {
			return "action-status-panel action-banner action-banner-inactive"
		}
		if snapshot.Viewer.Locked {
			return "action-status-panel action-banner action-banner-locked"
		}
		return "action-status-panel action-banner action-banner-open"
	}
	if snapshot.Status == match.Finished {
		return "action-status-panel action-banner action-banner-finished"
	}
	return "action-status-panel action-banner"
}

func actionBannerTitle(snapshot match.Snapshot) string {
	if snapshot.Status == match.Active {
		if !snapshot.Viewer.Player.Alive {
			return "INACTIVE"
		}
		if snapshot.Viewer.Locked {
			return "ACTION LOCKED — WAITING FOR CREW"
		}
		return "SELECT AN ACTION"
	}
	switch snapshot.Status {
	case match.Lobby:
		return "LOBBY"
	case match.Finished:
		return "GAME FINISHED"
	case match.Closed:
		return "ROOM CLOSED"
	default:
		return string(snapshot.Status)
	}
}

func actionBannerCopy(snapshot match.Snapshot) string {
	if snapshot.Status == match.Active {
		if !snapshot.Viewer.Player.Alive {
			return "You are inactive. Spectating the remaining crew."
		}
		if snapshot.Viewer.Locked {
			return "Your action is locked in. Waiting for the living crew to lock in."
		}
		return "Choose one action. It locks in until the round resolves."
	}
	switch snapshot.Status {
	case match.Lobby:
		return "Waiting for the host to start the expedition."
	case match.Finished:
		if strings.TrimSpace(snapshot.EndReason) != "" {
			return snapshot.EndReason
		}
		return "Final results are posted."
	case match.Closed:
		return "This room is no longer available."
	default:
		return ""
	}
}

func playerRowClass(player match.ParticipantView, snapshot match.Snapshot) string {
	if player.ID == snapshot.Viewer.ID {
		return "player-row player-row-viewer"
	}
	return "player-row"
}

func playerBadgeClass(player match.ParticipantView, snapshot match.Snapshot) string {
	if player.ID == snapshot.Viewer.ID {
		return "crew-badge crew-badge-viewer"
	}
	return "crew-badge"
}

func vitalFillStyle(value int) string {
	value = max(0, min(100, value))
	return fmt.Sprintf("width: %d%%", value)
}

func playerVitalsStatus(player game.Player) string {
	if player.Alive {
		return "ALIVE"
	}
	return "INACTIVE"
}

func roomItems(snapshot match.Snapshot) []hudItem {
	room := currentRoom(snapshot)
	if room == nil || len(room.Items) == 0 {
		return nil
	}
	items := make([]hudItem, 0, min(len(room.Items), 6))
	for _, item := range room.Items {
		if len(items) == 6 {
			break
		}
		view, ok := describeItem(item)
		if ok {
			items = append(items, view)
		}
	}
	return items
}

func inventoryItems(snapshot match.Snapshot) []hudItem {
	inventory := snapshot.Viewer.Player.Inventory
	items := make([]hudItem, 0, len(inventory))
	for _, item := range inventory {
		view, ok := describeItem(item)
		if ok {
			items = append(items, view)
		}
	}
	return items
}

func bandageTargets(snapshot match.Snapshot) []hudHealTarget {
	position := snapshot.Viewer.Player.Position
	targets := make([]hudHealTarget, 0)
	for _, participant := range snapshot.Players {
		if participant.ID == snapshot.Viewer.ID || !participant.Player.Alive || participant.Player.Position != position {
			continue
		}
		number := participant.Seat
		if number <= 0 {
			number = playerNumber(snapshot, participant.ID)
		}
		targets = append(targets, hudHealTarget{
			ID:    participant.ID,
			Label: fmt.Sprintf("P%d %s", number, participant.Player.Name),
		})
	}
	return targets
}

func reloadMaxForInventory(inventory []game.Item) int {
	ammoCount := 0
	for _, item := range inventory {
		if item.Type == game.ItemAmmo38 {
			if count := item.EffectiveCount(); count > 0 {
				ammoCount = count
			}
			break
		}
	}
	if ammoCount == 0 {
		return 0
	}
	for _, item := range inventory {
		if item.Type != game.ItemRevolver {
			continue
		}
		loaded := item.Loaded
		if loaded < 0 {
			loaded = 0
		}
		capacity := game.WeaponCapacity(item.Type)
		if loaded >= capacity {
			continue
		}
		free := capacity - loaded
		if ammoCount < free {
			return ammoCount
		}
		return free
	}
	return 0
}

func pickupDisabled(snapshot match.Snapshot) bool {
	return !viewerCanAct(snapshot) || len(snapshot.Viewer.Player.Inventory) >= game.MaxInventory
}

func describeItem(item game.Item) (hudItem, bool) {
	view := hudItem{
		Type:        string(item.Type),
		Name:        game.ItemName(item.Type),
		Description: game.ItemDescription(item),
		StackLabel:  "×1",
	}
	switch item.Type {
	case game.ItemKeycard:
		view.Glyph = "K"
		view.Class = "keycard"
		view.StackLabel = fmt.Sprintf("%d uses", item.Uses)
		if item.Uses > 0 {
			view.CanUse = true
			view.NeedsDirection = true
		} else {
			view.Unusable = true
		}
		return view, true
	case game.ItemBandage:
		view.Glyph = "+"
		view.Class = "med-gel"
		view.CanUse = true
		return view, true
	case game.ItemCharge:
		view.Glyph = "II"
		view.Class = "charge"
		view.CanUse = true
		view.NeedsDirection = true
		return view, true
	case game.ItemClapper:
		view.Glyph = "O"
		view.Class = "clapper"
		view.CanUse = true
		view.NeedsDirection = true
		view.NeedsDistance = true
		return view, true
	case game.ItemGrenade:
		view.Glyph = "*"
		view.Class = "grenade"
		view.CanUse = true
		view.NeedsDirection = true
		view.NeedsDistance = true
		return view, true
	case game.ItemAmmo38:
		view.Glyph = "A"
		view.Class = "ammo38"
		view.StackLabel = fmt.Sprintf("×%d", item.EffectiveCount())
		return view, true
	case game.ItemRevolver:
		view.Glyph = "R"
		view.Class = "revolver"
		view.StackLabel = fmt.Sprintf("%d/%d", item.Loaded, game.WeaponCapacity(item.Type))
		return view, true
	default:
		return hudItem{}, false
	}
}

func attackTargets(snapshot match.Snapshot) []hudAttackTarget {
	if !viewerCanAct(snapshot) {
		return nil
	}
	position := snapshot.Viewer.Player.Position
	targets := make([]hudAttackTarget, 0)
	for _, intruder := range snapshot.Intruders {
		if !intruder.Alive || intruder.Position != position {
			continue
		}
		targets = append(targets, hudAttackTarget{
			Kind:   string(match.TargetIntruder),
			ID:     intruder.ID,
			Label:  "Intruder",
			Detail: fmt.Sprintf("%s · %d HP", intruder.ID, intruder.Health),
		})
	}
	return targets
}

func visibleIntruders(snapshot match.Snapshot) []hudIntruder {
	intruders := make([]hudIntruder, 0, len(snapshot.Intruders))
	for _, intruder := range snapshot.Intruders {
		if !intruder.Alive {
			continue
		}
		kind := "Intruder"
		switch intruder.Type {
		case game.EnemyBasic:
			kind = "Basic intruder"
		case game.EnemyEnderlin:
			kind = "Enderlin intruder"
		case game.EnemyMother:
			kind = "Mother intruder"
		case game.EnemyCyborg:
			kind = "Cyborg intruder"
		case game.EnemyHuman:
			kind = "Human intruder"
		case game.EnemyAlien:
			kind = "Alien intruder"
		}
		intruders = append(intruders, hudIntruder{
			ID:            intruder.ID,
			Type:          kind,
			Health:        intruder.Health,
			PositionLabel: coordinateLabel(intruder.Position, snapshot.World.Length),
			SameRoom:      intruder.Position == snapshot.Viewer.Player.Position,
		})
	}
	return intruders
}

func recentLog(snapshot match.Snapshot) []string {
	const maxVisibleLogEntries = 20
	start := 0
	if len(snapshot.Log) > maxVisibleLogEntries {
		start = len(snapshot.Log) - maxVisibleLogEntries
	}
	entries := make([]string, 0, len(snapshot.Log)-start)
	for i := len(snapshot.Log) - 1; i >= start; i-- {
		entries = append(entries, snapshot.Log[i])
	}
	return entries
}

func resultRowClass(participant match.ParticipantView) string {
	class := "result-row"
	if participant.Winner {
		class += " result-row-winner"
	} else if participant.ObjectiveComplete {
		class += " result-row-complete"
	}
	if !participant.Player.Alive {
		class += " result-row-dead"
	}
	return class
}

func quickSlotClass(slot int) string {
	if slot == 0 {
		return "quick-slot quick-slot-selected"
	}
	return "quick-slot"
}
