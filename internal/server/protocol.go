package server

// ClientMessage represents incoming JSON actions from browser.
type ClientMessage struct {
	Type         string `json:"type"`          // create_room, join_room, start_game, action, rebuy, next_hand
	Nickname     string `json:"nickname"`      // player name
	RoomCode     string `json:"room_code"`     // 5-char code
	SessionToken string `json:"session_token"` // for auto-reconnect
	StartStack   int    `json:"start_stack"`   // host setting (default 1000)
	BigBlind     int    `json:"big_blind"`     // host setting (default 20)
	TurnSeconds  int    `json:"turn_seconds"`  // host setting (0 = unlimited, 30, 60)
	Action       string `json:"action"`        // fold, check, call, raise, all_in
	Amount       int    `json:"amount"`        // target total bet for raise
}

// ServerMessage wraps outgoing payloads to client.
type ServerMessage struct {
	Type         string      `json:"type"`                    // state, error, joined
	RoomCode     string      `json:"room_code,omitempty"`     // room code
	SessionToken string      `json:"session_token,omitempty"` // assigned token
	PlayerID     string      `json:"player_id,omitempty"`     // client's persistent ID
	Error        string      `json:"error,omitempty"`         // error description
	State        *TableState `json:"state,omitempty"`         // personalized table snapshot
}

type PlayerView struct {
	ID         string   `json:"id"`
	Seat       int      `json:"seat"`
	Nickname   string   `json:"nickname"`
	Stack      int      `json:"stack"`
	Cards      []string `json:"cards"`
	Folded     bool     `json:"folded"`
	AllIn      bool     `json:"all_in"`
	CurrentBet int      `json:"current_bet"`
	LastAction string   `json:"last_action"`
	IsDealer   bool     `json:"is_dealer"`
	IsTurn     bool     `json:"is_turn"`
	IsHost     bool     `json:"is_host"`
	Connected  bool     `json:"connected"`
	SittingOut bool     `json:"sitting_out"`
}

type PayoutView struct {
	Nickname string `json:"nickname"`
	Amount   int    `json:"amount"`
	HandName string `json:"hand_name"`
}

type TableState struct {
	RoomCode      string       `json:"room_code"`
	Phase         string       `json:"phase"` // Lobby, Pre-Flop, Flop, Turn, River, Showdown
	Pot           int          `json:"pot"`
	Community     []string     `json:"community"`
	Players       []PlayerView `json:"players"`
	Logs          []string     `json:"logs"`
	StartStack    int          `json:"start_stack"`
	SmallBlind    int          `json:"small_blind"`
	BigBlind      int          `json:"big_blind"`
	TurnSeconds   int          `json:"turn_seconds"`
	TimeRemaining int          `json:"time_remaining"`
	MinRaise      int          `json:"min_raise"`
	ToCall        int          `json:"to_call"`
	CanCheck      bool         `json:"can_check"`
	CanRebuy      bool         `json:"can_rebuy"`
	IsHost        bool         `json:"is_host"`
	Payouts       []PayoutView `json:"payouts,omitempty"`
}
