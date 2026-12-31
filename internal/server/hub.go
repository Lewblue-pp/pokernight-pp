package server

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/Lewblue-pp/pokernight-pp/internal/poker"
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

type SeatMember struct {
	ID           string
	SessionToken string
	Nickname     string
	Stack        int
	SittingOut   bool
	LastAction   string
	Conn         *websocket.Conn
	WriteMu      sync.Mutex
}

func (m *SeatMember) Send(msg ServerMessage) {
	m.WriteMu.Lock()
	defer m.WriteMu.Unlock()
	if m.Conn != nil {
		_ = m.Conn.WriteJSON(msg)
	}
}

type Room struct {
	mu            sync.Mutex
	Code          string
	HostID        string
	StartStack    int
	SmallBlind    int
	BigBlind      int
	TurnSeconds   int
	Members       []*SeatMember
	ActiveMembers []*SeatMember // maps 1:1 to Game.Players indices
	Game          *poker.Game
	InHand        bool
	Logs          []string
	LastPayouts   []PayoutView
	TurnDeadline  time.Time
	TurnGen       int
}

type Hub struct {
	mu    sync.Mutex
	rooms map[string]*Room
}

func NewHub() *Hub {
	return &Hub{rooms: make(map[string]*Room)}
}

func randomCode(n int) string {
	const chars = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	b := make([]byte, n)
	for i := range b {
		idx, _ := rand.Int(rand.Reader, big.NewInt(int64(len(chars))))
		b[i] = chars[idx.Int64()]
	}
	return string(b)
}

func randomToken() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func (h *Hub) HandleWS(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}

	var currentRoom *Room
	var currentMember *SeatMember

	defer func() {
		conn.Close()
		if currentRoom != nil && currentMember != nil {
			currentRoom.mu.Lock()
			if currentMember.Conn == conn {
				currentMember.Conn = nil
			}
			currentRoom.broadcastLocked()
			currentRoom.mu.Unlock()
		}
	}()

	for {
		var msg ClientMessage
		if err := conn.ReadJSON(&msg); err != nil {
			break
		}

		nick := strings.TrimSpace(msg.Nickname)
		if len(nick) > 18 {
			nick = nick[:18]
		}

		switch msg.Type {
		case "create_room":
			if nick == "" {
				nick = "Player"
			}
			stack := msg.StartStack
			if stack < 100 {
				stack = 1000
			}
			bb := msg.BigBlind
			if bb < 2 {
				bb = 20
			}
			sb := bb / 2
			if sb < 1 {
				sb = 1
			}
			turnSec := msg.TurnSeconds
			if turnSec < 0 {
				turnSec = 0
			}

			h.mu.Lock()
			code := randomCode(5)
			for h.rooms[code] != nil {
				code = randomCode(5)
			}
			member := &SeatMember{
				ID:           randomToken()[:8],
				SessionToken: randomToken(),
				Nickname:     nick,
				Stack:        stack,
				Conn:         conn,
			}
			room := &Room{
				Code:        code,
				HostID:      member.ID,
				StartStack:  stack,
				SmallBlind:  sb,
				BigBlind:    bb,
				TurnSeconds: turnSec,
				Members:     []*SeatMember{member},
			}
			h.rooms[code] = room
			h.mu.Unlock()

			currentRoom = room
			currentMember = member

			room.mu.Lock()
			room.addLog(fmt.Sprintf("%s создал стол %s", member.Nickname, code))
			member.Send(ServerMessage{
				Type:         "joined",
				RoomCode:     code,
				SessionToken: member.SessionToken,
				PlayerID:     member.ID,
			})
			room.broadcastLocked()
			room.mu.Unlock()

		case "join_room":
			code := strings.ToUpper(strings.TrimSpace(msg.RoomCode))
			h.mu.Lock()
			room := h.rooms[code]
			h.mu.Unlock()

			if room == nil {
				_ = conn.WriteJSON(ServerMessage{Type: "error", Error: "Комната не найдена"})
				continue
			}

			room.mu.Lock()
			var found *SeatMember
			if msg.SessionToken != "" {
				for _, m := range room.Members {
					if m.SessionToken == msg.SessionToken {
						found = m
						break
					}
				}
			}

			if found != nil {
				found.Conn = conn
				if nick != "" {
					found.Nickname = nick
				}
				currentRoom = room
				currentMember = found
				found.Send(ServerMessage{
					Type:         "joined",
					RoomCode:     room.Code,
					SessionToken: found.SessionToken,
					PlayerID:     found.ID,
				})
				room.broadcastLocked()
				room.mu.Unlock()
				continue
			}

			if len(room.Members) >= 8 {
				room.mu.Unlock()
				_ = conn.WriteJSON(ServerMessage{Type: "error", Error: "Стол заполнен (макс. 8 игроков)"})
				continue
			}

			if nick == "" {
				nick = fmt.Sprintf("Игрок %d", len(room.Members)+1)
			}
			member := &SeatMember{
				ID:           randomToken()[:8],
				SessionToken: randomToken(),
				Nickname:     nick,
				Stack:        room.StartStack,
				SittingOut:   room.InHand,
				Conn:         conn,
			}
			room.Members = append(room.Members, member)
			currentRoom = room
			currentMember = member

			room.addLog(fmt.Sprintf("%s присоединился к столу", member.Nickname))
			member.Send(ServerMessage{
				Type:         "joined",
				RoomCode:     room.Code,
				SessionToken: member.SessionToken,
				PlayerID:     member.ID,
			})
			room.broadcastLocked()
			room.mu.Unlock()

		case "start_game", "next_hand":
			if currentRoom == nil || currentMember == nil {
				continue
			}
			currentRoom.mu.Lock()
			if currentMember.ID == currentRoom.HostID && !currentRoom.InHand {
				currentRoom.startHandLocked()
			}
			currentRoom.mu.Unlock()

		case "rebuy":
			if currentRoom == nil || currentMember == nil {
				continue
			}
			currentRoom.mu.Lock()
			if !currentRoom.InHand && currentMember.Stack <= 0 {
				currentMember.Stack = currentRoom.StartStack
				currentMember.SittingOut = false
				currentRoom.addLog(fmt.Sprintf("%s докупил %d фишек", currentMember.Nickname, currentRoom.StartStack))
				currentRoom.broadcastLocked()
			}
			currentRoom.mu.Unlock()

		case "action":
			if currentRoom == nil || currentMember == nil {
				continue
			}
			currentRoom.mu.Lock()
			currentRoom.handleActionLocked(currentMember, msg.Action, msg.Amount)
			currentRoom.mu.Unlock()
		}
	}
}

func (r *Room) addLog(text string) {
	r.Logs = append(r.Logs, text)
	if len(r.Logs) > 8 {
		r.Logs = r.Logs[len(r.Logs)-8:]
	}
}

func (r *Room) startHandLocked() {
	var eligible []*SeatMember
	var names []string
	for _, m := range r.Members {
		m.LastAction = ""
		if m.Stack > 0 {
			m.SittingOut = false
			eligible = append(eligible, m)
			names = append(names, m.Nickname)
		} else {
			m.SittingOut = true
		}
	}

	if len(eligible) < 2 {
		r.addLog("Нужно минимум 2 игрока с фишками для старта")
		r.broadcastLocked()
		return
	}

	prevDealer := -1
	if r.Game != nil {
		prevDealer = r.Game.DealerIdx
	}

	g := poker.NewGame(poker.Blinds{SB: r.SmallBlind, BB: r.BigBlind}, names)
	if prevDealer >= 0 {
		g.DealerIdx = prevDealer % len(eligible)
	}
	for i, m := range eligible {
		g.Players[i].Stack = m.Stack
	}
	g.Start()

	r.Game = g
	r.ActiveMembers = eligible
	r.InHand = true
	r.LastPayouts = nil

	for i, m := range eligible {
		m.Stack = g.Players[i].Stack
	}

	r.addLog(fmt.Sprintf("--- Новая раздача (Блайнды %d/%d) ---", r.SmallBlind, r.BigBlind))
	r.scheduleTurnTimerLocked()
	r.broadcastLocked()
}

func (r *Room) scheduleTurnTimerLocked() {
	r.TurnGen++
	if !r.InHand || r.TurnSeconds <= 0 || r.Game == nil {
		r.TurnDeadline = time.Time{}
		return
	}
	gen := r.TurnGen
	r.TurnDeadline = time.Now().Add(time.Duration(r.TurnSeconds) * time.Second)
	delay := time.Duration(r.TurnSeconds) * time.Second

	time.AfterFunc(delay, func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		if !r.InHand || r.TurnGen != gen || r.Game == nil {
			return
		}
		actor := r.Game.PlayerToAct()
		member := r.ActiveMembers[actor.ID]
		if r.Game.CanCheck(actor) {
			r.handleActionLocked(member, "check", 0)
		} else {
			r.handleActionLocked(member, "fold", 0)
		}
	})
}

func (r *Room) handleActionLocked(member *SeatMember, actStr string, amount int) {
	if !r.InHand || r.Game == nil {
		return
	}
	actor := r.Game.PlayerToAct()
	if r.ActiveMembers[actor.ID].ID != member.ID {
		return
	}

	var act poker.Action
	switch actStr {
	case "fold":
		act = poker.ActionFold
	case "check":
		act = poker.ActionCheck
	case "call":
		act = poker.ActionCall
	case "raise":
		act = poker.ActionRaise
	case "all_in":
		act = poker.ActionAllIn
	default:
		return
	}

	if err := r.Game.PlayerAction(act, amount); err != nil {
		member.Send(ServerMessage{Type: "error", Error: err.Error()})
		return
	}

	member.Stack = actor.Stack
	switch act {
	case poker.ActionFold:
		member.LastAction = "Fold"
		r.addLog(fmt.Sprintf("%s: Fold", member.Nickname))
	case poker.ActionCheck:
		member.LastAction = "Check"
		r.addLog(fmt.Sprintf("%s: Check", member.Nickname))
	case poker.ActionCall:
		member.LastAction = fmt.Sprintf("Call %d", actor.LastBet)
		r.addLog(fmt.Sprintf("%s: Call", member.Nickname))
	case poker.ActionRaise:
		member.LastAction = fmt.Sprintf("Raise %d", actor.LastBet)
		r.addLog(fmt.Sprintf("%s: Raise до %d", member.Nickname, actor.LastBet))
	case poker.ActionAllIn:
		member.LastAction = "All-In!"
		r.addLog(fmt.Sprintf("%s пошел All-In (%d)", member.Nickname, actor.TotalBet))
	}

	r.advanceGameStateLocked()
}

func (r *Room) advanceGameStateLocked() {
	g := r.Game

	nonFolded := 0
	for _, p := range g.Players {
		if !p.Folded {
			nonFolded++
		}
	}
	if nonFolded <= 1 {
		r.finishHandLocked(false)
		return
	}

	if g.StreetBetsMatched() {
		canActCount := len(g.ActivePlayers())
		if canActCount <= 1 {
			for g.Phase != poker.Showdown {
				g.NextPhase()
			}
			r.finishHandLocked(true)
			return
		}

		for _, m := range r.ActiveMembers {
			if !g.Players[0].Folded {
				m.LastAction = ""
			}
		}
		g.NextPhase()
		if g.Phase == poker.Showdown {
			r.finishHandLocked(true)
			return
		}
		r.addLog(fmt.Sprintf("Открыт %s", g.Phase.String()))
	}

	r.scheduleTurnTimerLocked()
	r.broadcastLocked()
}

func (r *Room) finishHandLocked(showdown bool) {
	r.TurnGen++
	r.TurnDeadline = time.Time{}
	if showdown {
		r.Game.Phase = poker.Showdown
	} else {
		r.Game.Phase = poker.Complete
	}
	payouts := r.Game.ResolveShowdown()
	r.LastPayouts = nil

	for i, m := range r.ActiveMembers {
		m.Stack = r.Game.Players[i].Stack
	}

	for _, pay := range payouts {
		handLabel := ""
		if showdown && pay.HandRank > 0 {
			handLabel = pay.HandRank.String()
		}
		r.LastPayouts = append(r.LastPayouts, PayoutView{
			Nickname: pay.Player.Name,
			Amount:   pay.Amount,
			HandName: handLabel,
		})
		if handLabel != "" {
			r.addLog(fmt.Sprintf("🏆 %s забирает %d (%s)", pay.Player.Name, pay.Amount, handLabel))
		} else {
			r.addLog(fmt.Sprintf("🏆 %s забирает %d", pay.Player.Name, pay.Amount))
		}
	}

	r.InHand = false
	r.broadcastLocked()

	// Автоматически начинаем следующую раздачу через 4.5 секунды, если есть >= 2 игроков с фишками
	gen := r.TurnGen
	time.AfterFunc(4500*time.Millisecond, func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.InHand || r.TurnGen != gen {
			return
		}
		readyCount := 0
		for _, m := range r.Members {
			if m.Stack > 0 {
				readyCount++
			}
		}
		if readyCount >= 2 {
			r.startHandLocked()
		}
	})
}

func (r *Room) currentMaxBet() int {
	if r.Game == nil {
		return 0
	}
	max := 0
	for _, p := range r.Game.Players {
		if p.LastBet > max {
			max = p.LastBet
		}
	}
	return max
}

func (r *Room) broadcastLocked() {
	for _, viewer := range r.Members {
		if viewer.Conn == nil {
			continue
		}
		state := r.buildStateFor(viewer)
		viewer.Send(ServerMessage{
			Type:  "state",
			State: state,
		})
	}
}

func (r *Room) buildStateFor(viewer *SeatMember) *TableState {
	phase := "Lobby"
	pot := 0
	var comm []string
	var activePlayerID string
	if r.Game != nil {
		phase = r.Game.Phase.String()
		pot = r.Game.Pot
		for _, c := range r.Game.Community {
			comm = append(comm, c.String())
		}
		if r.InHand {
			actP := r.Game.PlayerToAct()
			activePlayerID = r.ActiveMembers[actP.ID].ID
		}
	}

	activeLookup := make(map[string]int)
	for idx, m := range r.ActiveMembers {
		activeLookup[m.ID] = idx
	}

	var players []PlayerView
	for seatIdx, m := range r.Members {
		pv := PlayerView{
			ID:         m.ID,
			Seat:       seatIdx,
			Nickname:   m.Nickname,
			Stack:      m.Stack,
			LastAction: m.LastAction,
			IsHost:     m.ID == r.HostID,
			Connected:  m.Conn != nil,
			SittingOut: m.SittingOut,
		}
		if r.Game != nil {
			if pIdx, ok := activeLookup[m.ID]; ok {
				gp := r.Game.Players[pIdx]
				pv.Stack = gp.Stack
				pv.Folded = gp.Folded
				pv.AllIn = gp.AllIn
				pv.CurrentBet = gp.LastBet
				pv.IsDealer = (pIdx == r.Game.DealerIdx)
				pv.IsTurn = r.InHand && (m.ID == activePlayerID)
				reveal := (m.ID == viewer.ID) || (!r.InHand && r.Game.Phase == poker.Showdown && !gp.Folded)
				for _, c := range gp.Hand {
					if reveal {
						pv.Cards = append(pv.Cards, c.String())
					} else {
						pv.Cards = append(pv.Cards, "??")
					}
				}
			}
		}
		players = append(players, pv)
	}

	timeRem := 0
	if !r.TurnDeadline.IsZero() {
		rem := int(time.Until(r.TurnDeadline).Seconds())
		if rem > 0 {
			timeRem = rem
		}
	}

	maxBet := r.currentMaxBet()
	toCall := 0
	canCheck := false
	minRaise := maxBet + r.BigBlind
	if minRaise < r.BigBlind {
		minRaise = r.BigBlind
	}
	if r.InHand && r.Game != nil {
		if pIdx, ok := activeLookup[viewer.ID]; ok {
			gp := r.Game.Players[pIdx]
			canCheck = r.Game.CanCheck(gp)
			if maxBet > gp.LastBet {
				toCall = maxBet - gp.LastBet
			}
		}
	}

	return &TableState{
		RoomCode:      r.Code,
		Phase:         phase,
		Pot:           pot,
		Community:     comm,
		Players:       players,
		Logs:          r.Logs,
		StartStack:    r.StartStack,
		SmallBlind:    r.SmallBlind,
		BigBlind:      r.BigBlind,
		TurnSeconds:   r.TurnSeconds,
		TimeRemaining: timeRem,
		MinRaise:      minRaise,
		ToCall:        toCall,
		CanCheck:      canCheck,
		CanRebuy:      !r.InHand && viewer.Stack <= 0,
		IsHost:        viewer.ID == r.HostID,
		Payouts:       r.LastPayouts,
	}
}