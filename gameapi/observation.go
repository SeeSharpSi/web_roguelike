package gameapi

import (
	"fmt"
	"sort"

	"seesharpsi/web_roguelike/game"
	"seesharpsi/web_roguelike/match"
)

// SchemaVersion identifies the JSON observation shape exposed by the API.
const SchemaVersion = 1

// Observation is the complete, viewer-specific JSON view of a room aimed at
// clients and AI players. New game mechanics should be added to this shape and
// to match.LegalActions/HostActions so they are immediately discoverable over
// the HTTP API.
type Observation struct {
	SchemaVersion    int               `json:"schema_version"`
	Room             RoomView          `json:"room"`
	Viewer           ViewerInfo        `json:"viewer"`
	Crew             []CrewMemberView  `json:"crew"`
	CurrentRoom      CurrentRoomView   `json:"current_room"`
	VisibleIntruders []IntruderView    `json:"visible_intruders"`
	VisibleNoise     []NoiseView       `json:"visible_noise"`
	LegalActions     []LegalActionView `json:"legal_actions"`
	HostActions      []HostActionView  `json:"host_actions"`
	ArmedCharges     []ArmedChargeView `json:"armed_charges"`
	Results          []ResultView      `json:"results,omitempty"`
}

type RoomView struct {
	Code         string   `json:"code"`
	Status       string   `json:"status"`
	Round        int      `json:"round"`
	MaxRounds    int      `json:"max_rounds"`
	Revision     uint64   `json:"revision"`
	HostSeat     int      `json:"host_seat"`
	ChartedRooms int      `json:"charted_rooms"`
	TotalRooms   int      `json:"total_rooms"`
	Width        int      `json:"width"`
	Length       int      `json:"length"`
	EndReason    string   `json:"end_reason,omitempty"`
	Log          []string `json:"log"`
}

type PositionView struct {
	X          int    `json:"x"`
	Y          int    `json:"y"`
	Coordinate string `json:"coordinate"`
}

type ItemView struct {
	Type        string `json:"type"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Count       int    `json:"count,omitempty"`
	Uses        *int   `json:"uses,omitempty"`
	Power       int    `json:"power,omitempty"`
	Loaded      int    `json:"loaded,omitempty"`
	Capacity    int    `json:"capacity,omitempty"`
}

type RoleView struct {
	Kind       string `json:"kind"`
	Label      string `json:"label"`
	Objective  string `json:"objective"`
	TargetSeat int    `json:"target_seat,omitempty"`
}

type ViewerInfo struct {
	Seat              int               `json:"seat"`
	Username          string            `json:"username"`
	CharacterName     string            `json:"character_name"`
	Alive             bool              `json:"alive"`
	Health            int               `json:"health"`
	Stamina           int               `json:"stamina"`
	Strength          float64           `json:"strength"`
	Position          PositionView      `json:"position"`
	Locked            bool              `json:"locked"`
	IsHost            bool              `json:"is_host"`
	Role              *RoleView         `json:"role,omitempty"`
	Inventory         []ItemView        `json:"inventory"`
	FoundKeycard      bool              `json:"found_keycard"`
	IntrudersKilled   int               `json:"intruders_killed"`
	LastActionOutcome string            `json:"last_action_outcome,omitempty"`
	LastActionRound   int               `json:"last_action_round,omitempty"`
	LegalActions      []LegalActionView `json:"legal_actions"`
}

type CrewMemberView struct {
	Seat          int          `json:"seat"`
	Username      string       `json:"username"`
	CharacterName string       `json:"character_name"`
	Alive         bool         `json:"alive"`
	Health        int          `json:"health"`
	Position      PositionView `json:"position"`
	Locked        bool         `json:"locked"`
	IsHost        bool         `json:"is_host"`
	IsViewer      bool         `json:"is_viewer"`
}

type WallView struct {
	Type         string `json:"type"`
	Health       int    `json:"health,omitempty"`
	Passable     bool   `json:"passable"`
	Door         bool   `json:"door"`
	Destructible bool   `json:"destructible"`
	Open         bool   `json:"open"`
	Broken       bool   `json:"broken"`
}

type WallsView struct {
	North WallView `json:"north"`
	South WallView `json:"south"`
	East  WallView `json:"east"`
	West  WallView `json:"west"`
}

type IntruderView struct {
	ID           string       `json:"id"`
	Type         string       `json:"type"`
	Health       int          `json:"health"`
	Strength     float64      `json:"strength"`
	Position     PositionView `json:"position"`
	DisguiseSeat int          `json:"disguise_seat,omitempty"`
	HasKeycard   bool         `json:"has_keycard,omitempty"`
	KeycardUses  int          `json:"keycard_uses,omitempty"`
}

type CurrentRoomView struct {
	Position  PositionView   `json:"position"`
	Walls     WallsView      `json:"walls"`
	Items     []ItemView     `json:"items"`
	Noise     int            `json:"noise"`
	Intruders []IntruderView `json:"intruders"`
}

type NoiseView struct {
	Position PositionView `json:"position"`
	Amount   int          `json:"amount"`
}

type ActionRequest struct {
	Action     string `json:"action,omitempty"`
	Direction  string `json:"direction,omitempty"`
	Item       string `json:"item,omitempty"`
	Weapon     string `json:"weapon,omitempty"`
	Distance   int    `json:"distance,omitempty"`
	Count      int    `json:"count,omitempty"`
	TargetKind string `json:"target_kind,omitempty"`
	TargetID   string `json:"target_id,omitempty"`
}

type ArmedChargeView struct {
	Position      PositionView `json:"position"`
	Direction     string       `json:"direction"`
	Damage        int          `json:"damage"`
	ExplodesRound int          `json:"explodes_round"`
	OwnerSeat     int          `json:"owner_seat,omitempty"`
}

type LegalActionView struct {
	ID      string        `json:"id"`
	Kind    string        `json:"kind"`
	Label   string        `json:"label"`
	Request ActionRequest `json:"request"`
}

type HostActionView struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

type ResultView struct {
	Seat              int      `json:"seat"`
	Username          string   `json:"username"`
	CharacterName     string   `json:"character_name"`
	Alive             bool     `json:"alive"`
	Role              RoleView `json:"role"`
	ObjectiveComplete bool     `json:"objective_complete"`
	Winner            bool     `json:"winner"`
}

// Build converts a viewer-specific match snapshot into the JSON API view.
// It never adds hidden information: other players' roles and outcomes are only
// present in Results after the match is Finished, matching the snapshot.
func Build(snapshot match.Snapshot) Observation {
	hostSeat := 0
	for _, participant := range snapshot.Players {
		if participant.ID == snapshot.HostPlayerID {
			hostSeat = participant.Seat
		}
	}

	crew := make([]CrewMemberView, 0, len(snapshot.Players))
	for _, participant := range snapshot.Players {
		crew = append(crew, CrewMemberView{
			Seat:          participant.Seat,
			Username:      participant.Username,
			CharacterName: participant.Player.Name,
			Alive:         participant.Player.Alive,
			Health:        participant.Player.Health,
			Position:      positionView(participant.Player.Position, snapshot.World.Length),
			Locked:        participant.Locked,
			IsHost:        participant.ID == snapshot.HostPlayerID,
			IsViewer:      participant.ID == snapshot.Viewer.ID,
		})
	}

	viewer := snapshot.Viewer
	inventory := make([]ItemView, 0, len(viewer.Player.Inventory))
	for _, item := range viewer.Player.Inventory {
		inventory = append(inventory, itemView(item))
	}

	observer := Observation{
		SchemaVersion: SchemaVersion,
		Room: RoomView{
			Code:         snapshot.Code,
			Status:       string(snapshot.Status),
			Round:        snapshot.Round,
			MaxRounds:    snapshot.MaxRounds,
			Revision:     snapshot.Revision,
			HostSeat:     hostSeat,
			ChartedRooms: len(snapshot.World.Explored),
			TotalRooms:   snapshot.World.Width * snapshot.World.Length,
			Width:        snapshot.World.Width,
			Length:       snapshot.World.Length,
			EndReason:    snapshot.EndReason,
			Log:          append([]string(nil), snapshot.Log...),
		},
		Viewer: ViewerInfo{
			Seat:              viewer.Seat,
			Username:          viewer.Username,
			CharacterName:     viewer.Player.Name,
			Alive:             viewer.Player.Alive,
			Health:            viewer.Player.Health,
			Stamina:           viewer.Player.Stamina,
			Strength:          viewer.Player.Strength,
			Position:          positionView(viewer.Player.Position, snapshot.World.Length),
			Locked:            viewer.Locked,
			IsHost:            viewer.ID == snapshot.HostPlayerID,
			Role:              ownRoleView(viewer.Player.Role),
			Inventory:         inventory,
			FoundKeycard:      viewer.Player.FoundKeycard,
			IntrudersKilled:   viewer.Player.IntrudersKilled,
			LastActionOutcome: viewer.LastActionOutcome,
			LastActionRound:   viewer.LastActionRound,
		},
		Crew: crew,
	}

	legal := match.LegalActions(snapshot)
	legalActions := make([]LegalActionView, 0, len(legal))
	for _, action := range legal {
		legalActions = append(legalActions, LegalActionView{
			ID:      action.ID,
			Kind:    string(action.Kind),
			Label:   action.Label,
			Request: actionRequest(action.Action),
		})
	}
	observer.LegalActions = legalActions
	observer.Viewer.LegalActions = append([]LegalActionView(nil), legalActions...)

	hostActions := match.HostActions(snapshot)
	observer.HostActions = make([]HostActionView, 0, len(hostActions))
	for _, action := range hostActions {
		observer.HostActions = append(observer.HostActions, HostActionView{ID: action.ID, Label: action.Label})
	}

	intruders := make([]IntruderView, 0, len(snapshot.Intruders))
	for _, intruder := range snapshot.Intruders {
		if !intruder.Alive {
			continue
		}
		intruders = append(intruders, IntruderView{
			ID:           intruder.ID,
			Type:         intruder.Type,
			Health:       intruder.Health,
			Strength:     intruder.Strength,
			Position:     positionView(intruder.Position, snapshot.World.Length),
			DisguiseSeat: intruder.DisguiseSeat,
			HasKeycard:   intruder.HasUsableKeycard(),
			KeycardUses:  intruder.KeycardUses,
		})
	}
	sort.Slice(intruders, func(i, j int) bool { return intruders[i].ID < intruders[j].ID })
	observer.VisibleIntruders = intruders

	noise := make([]NoiseView, 0, len(snapshot.Noise))
	for pos, amount := range snapshot.Noise {
		if amount <= 0 {
			continue
		}
		noise = append(noise, NoiseView{
			Position: positionView(pos, snapshot.World.Length),
			Amount:   amount,
		})
	}
	sort.Slice(noise, func(i, j int) bool {
		if noise[i].Position.X != noise[j].Position.X {
			return noise[i].Position.X < noise[j].Position.X
		}
		return noise[i].Position.Y < noise[j].Position.Y
	})
	observer.VisibleNoise = noise

	currentPos := viewer.Player.Position
	currentRoom := snapshot.World.Rooms[currentPos]
	roomView := CurrentRoomView{
		Position:  positionView(currentPos, snapshot.World.Length),
		Items:     []ItemView{},
		Intruders: []IntruderView{},
		Noise:     snapshot.Noise[currentPos],
	}
	if currentRoom != nil {
		roomView.Walls = WallsView{
			North: wallView(currentRoom.NWall),
			South: wallView(currentRoom.SWall),
			East:  wallView(currentRoom.EWall),
			West:  wallView(currentRoom.WWall),
		}
		for _, item := range currentRoom.Items {
			roomView.Items = append(roomView.Items, itemView(item))
		}
		for _, intruder := range intruders {
			if intruder.Position.X == currentPos.X && intruder.Position.Y == currentPos.Y {
				roomView.Intruders = append(roomView.Intruders, intruder)
			}
		}
	}
	observer.CurrentRoom = roomView

	observer.ArmedCharges = make([]ArmedChargeView, 0, len(snapshot.ArmedCharges))
	for _, charge := range snapshot.ArmedCharges {
		observer.ArmedCharges = append(observer.ArmedCharges, ArmedChargeView{
			Position:      positionView(charge.Position, snapshot.World.Length),
			Direction:     charge.Direction,
			Damage:        charge.Damage,
			ExplodesRound: charge.ExplodesRound,
			OwnerSeat:     charge.OwnerSeat,
		})
	}

	if snapshot.Status == match.Finished {
		observer.Results = make([]ResultView, 0, len(snapshot.Players))
		for _, participant := range snapshot.Players {
			role := roleView(participant.Player.Role)
			observer.Results = append(observer.Results, ResultView{
				Seat:              participant.Seat,
				Username:          participant.Username,
				CharacterName:     participant.Player.Name,
				Alive:             participant.Player.Alive,
				Role:              role,
				ObjectiveComplete: participant.ObjectiveComplete,
				Winner:            participant.Winner,
			})
		}
	}

	return observer
}

func ownRoleView(role game.Role) *RoleView {
	if role.Kind == "" {
		return nil
	}
	view := roleView(role)
	return &view
}

func roleView(role game.Role) RoleView {
	return RoleView{
		Kind:       string(role.Kind),
		Label:      role.Label(),
		Objective:  role.ObjectiveText(),
		TargetSeat: role.TargetSeat,
	}
}

func actionRequest(action match.Action) ActionRequest {
	return ActionRequest{
		Action:     string(action.Kind),
		Direction:  action.Direction,
		Item:       string(action.Item),
		Weapon:     string(action.Weapon),
		Distance:   action.Distance,
		Count:      action.Count,
		TargetKind: string(action.TargetKind),
		TargetID:   action.TargetID,
	}
}

func wallView(wall game.Wall) WallView {
	return WallView{
		Type:         wall.Type,
		Health:       wall.Health,
		Passable:     wall.Passable(),
		Door:         wall.IsDoor(),
		Destructible: wall.Type == game.WallDestructible,
		Open:         wall.Open,
		Broken:       wall.Broken,
	}
}

func itemView(item game.Item) ItemView {
	view := ItemView{
		Type:        string(item.Type),
		Name:        game.ItemName(item.Type),
		Description: game.ItemDescription(item),
		Power:       item.Power,
	}
	switch item.Type {
	case game.ItemAmmo38:
		view.Count = item.EffectiveCount()
	case game.ItemKeycard:
		uses := item.Uses
		view.Uses = &uses
	case game.ItemRevolver:
		view.Loaded = item.Loaded
		view.Capacity = game.WeaponCapacity(item.Type)
	case game.ItemBandage, game.ItemCharge, game.ItemGrenade:
		view.Power = item.EffectivePower()
	}
	return view
}

func positionView(pos game.Pos, mapLength int) PositionView {
	return PositionView{
		X:          pos.X,
		Y:          pos.Y,
		Coordinate: coordinateLabel(pos, mapLength),
	}
}

func coordinateLabel(pos game.Pos, mapLength int) string {
	column := pos.X + 1
	letters := ""
	for column > 0 {
		column--
		letters = string(rune('A'+column%26)) + letters
		column /= 26
	}
	return fmt.Sprintf("%s%d", letters, mapLength-pos.Y)
}
