package poker

import (
	"fmt"
	"sort"
)

type Phase int

const (
	PreFlop Phase = iota
	Flop
	Turn
	River
	Showdown
	Complete
)

func (p Phase) String() string {
	switch p {
	case PreFlop:
		return "Pre-Flop"
	case Flop:
		return "Flop"
	case Turn:
		return "Turn"
	case River:
		return "River"
	case Showdown:
		return "Showdown"
	case Complete:
		return "Complete"
	default:
		return "Unknown"
	}
}

type Action int

const (
	ActionFold Action = iota
	ActionCheck
	ActionCall
	ActionRaise
	ActionAllIn
)

func (a Action) String() string {
	switch a {
	case ActionFold:
		return "Fold"
	case ActionCheck:
		return "Check"
	case ActionCall:
		return "Call"
	case ActionRaise:
		return "Raise"
	case ActionAllIn:
		return "All-In"
	default:
		return "Unknown"
	}
}

type Player struct {
	ID       int
	Name     string
	Stack    int
	Hand     []Card
	Folded   bool
	AllIn    bool
	LastBet  int
	TotalBet int
	HasActed bool
}

func (p *Player) IsActive() bool {
	return !p.Folded
}

type Blinds struct {
	SB int
	BB int
}

type SidePot struct {
	Amount       int
	Contributors []int
}

type Payout struct {
	Player   *Player
	Amount   int
	HandRank HandRank
}

type Game struct {
	Blinds    Blinds
	Deck      Deck
	deckPos   int
	Community []Card
	Players   []*Player
	ActiveIdx int
	DealerIdx int
	Pot       int
	SidePots  []SidePot
	Phase     Phase
	BB        int
	SB        int
}

func NewGame(blinds Blinds, playerNames []string) *Game {
	if len(playerNames) < 2 {
		panic("need at least 2 players")
	}
	if blinds.BB < 1 {
		panic("big blind must be >= 1")
	}
	if blinds.SB <= 0 {
		blinds.SB = blinds.BB / 2
		if blinds.SB < 1 {
			blinds.SB = 1
		}
	}

	players := make([]*Player, len(playerNames))
	for i, name := range playerNames {
		players[i] = &Player{
			ID:    i,
			Name:  name,
			Stack: 1000,
		}
	}

	return &Game{
		Blinds:    blinds,
		BB:        blinds.BB,
		SB:        blinds.SB,
		Deck:      NewDeck(),
		Players:   players,
		DealerIdx: -1,
		Phase:     PreFlop,
	}
}

func (g *Game) drawCard() Card {
	c := g.Deck[g.deckPos]
	g.deckPos++
	return c
}

func (g *Game) Start() {
	g.DealerIdx = (g.DealerIdx + 1) % len(g.Players)
	g.Phase = PreFlop

	for _, p := range g.Players {
		p.Folded = false
		p.AllIn = false
		p.LastBet = 0
		p.TotalBet = 0
		p.HasActed = false
		p.Hand = nil
	}
	g.Pot = 0
	g.SidePots = nil
	g.Community = nil

	g.Deck.Shuffle()
	g.deckPos = 0

	for j := 0; j < 2; j++ {
		for i := 0; i < len(g.Players); i++ {
			g.Players[i].Hand = append(g.Players[i].Hand, g.drawCard())
		}
	}

	var sbIdx, bbIdx int
	if len(g.Players) == 2 {
		sbIdx = g.DealerIdx
		bbIdx = (g.DealerIdx + 1) % 2
	} else {
		sbIdx = (g.DealerIdx + 1) % len(g.Players)
		bbIdx = (g.DealerIdx + 2) % len(g.Players)
	}

	g.postBlind(g.Players[sbIdx], g.SB)
	g.postBlind(g.Players[bbIdx], g.BB)

	g.ActiveIdx = (bbIdx + 1) % len(g.Players)
}

func (g *Game) postBlind(p *Player, amount int) {
	posted := amount
	if posted >= p.Stack {
		posted = p.Stack
		p.AllIn = true
	}
	p.Stack -= posted
	p.LastBet = posted
	p.TotalBet += posted
	g.Pot += posted
}

func (g *Game) DealCommunity(count int) {
	_ = g.drawCard()
	for i := 0; i < count; i++ {
		g.Community = append(g.Community, g.drawCard())
	}
}

func (g *Game) NextPhase() {
	switch g.Phase {
	case PreFlop:
		g.Phase = Flop
		g.DealCommunity(3)
	case Flop:
		g.Phase = Turn
		g.DealCommunity(1)
	case Turn:
		g.Phase = River
		g.DealCommunity(1)
	case River:
		g.Phase = Showdown
	case Showdown:
		g.Phase = Complete
	}
	g.resetBetting()
}

func (g *Game) resetBetting() {
	for _, p := range g.Players {
		p.LastBet = 0
		p.HasActed = false
	}
	g.ActiveIdx = (g.DealerIdx + 1) % len(g.Players)
	if g.Players[g.ActiveIdx].Folded || g.Players[g.ActiveIdx].AllIn {
		g.AdvanceActor()
	}
}

func (g *Game) ActivePlayers() []*Player {
	var active []*Player
	for _, p := range g.Players {
		if p.IsActive() && !p.AllIn {
			active = append(active, p)
		}
	}
	return active
}

func (g *Game) AllInPlayers() []*Player {
	var ai []*Player
	for _, p := range g.Players {
		if p.IsActive() && p.AllIn {
			ai = append(ai, p)
		}
	}
	return ai
}

func (g *Game) PlayerToAct() *Player {
	return g.Players[g.ActiveIdx]
}

func (g *Game) CanCheck(p *Player) bool {
	if p.Folded || p.AllIn {
		return false
	}
	return p.LastBet >= g.maxBet()
}

func (g *Game) PlayerAction(action Action, amount int) error {
	p := g.Players[g.ActiveIdx]

	switch action {
	case ActionFold:
		p.Folded = true
		p.HasActed = true
	case ActionCheck:
		if !g.CanCheck(p) {
			return fmt.Errorf("cannot check, bet required")
		}
		p.HasActed = true
	case ActionCall:
		toCall := g.maxBet() - p.LastBet
		if toCall <= 0 {
			return fmt.Errorf("nothing to call")
		}
		posted := toCall
		if posted >= p.Stack {
			posted = p.Stack
			p.AllIn = true
		}
		p.Stack -= posted
		p.LastBet += posted
		p.TotalBet += posted
		g.Pot += posted
		p.HasActed = true
	case ActionRaise:
		maxBet := g.maxBet()
		if amount <= maxBet {
			return fmt.Errorf("raise must exceed current bet (%d)", maxBet)
		}
		toPut := amount - p.LastBet
		if toPut >= p.Stack {
			toPut = p.Stack
			p.AllIn = true
		}
		p.Stack -= toPut
		p.LastBet += toPut
		p.TotalBet += toPut
		g.Pot += toPut
		for _, other := range g.Players {
			other.HasActed = false
		}
		p.HasActed = true
	case ActionAllIn:
		prevMax := g.maxBet()
		posted := p.Stack
		p.LastBet += posted
		p.TotalBet += posted
		g.Pot += posted
		p.Stack = 0
		p.AllIn = true
		if p.LastBet > prevMax {
			for _, other := range g.Players {
				other.HasActed = false
			}
		}
		p.HasActed = true
	default:
		return fmt.Errorf("unknown action: %v", action)
	}

	g.AdvanceActor()
	return nil
}

func (g *Game) AdvanceActor() {
	for i := 1; i <= len(g.Players); i++ {
		idx := (g.ActiveIdx + i) % len(g.Players)
		if g.Players[idx].IsActive() && !g.Players[idx].AllIn {
			g.ActiveIdx = idx
			return
		}
	}
}

func (g *Game) maxBet() int {
	max := 0
	for _, p := range g.Players {
		if p.LastBet > max {
			max = p.LastBet
		}
	}
	return max
}

func (g *Game) StreetBetsMatched() bool {
	maxBet := g.maxBet()
	for _, p := range g.Players {
		if p.IsActive() && !p.AllIn {
			if !p.HasActed || p.LastBet < maxBet {
				return false
			}
		}
	}
	return true
}

func (g *Game) CalculateSidePots() []SidePot {
	levelMap := make(map[int]bool)
	for _, p := range g.Players {
		if p.TotalBet > 0 {
			levelMap[p.TotalBet] = true
		}
	}
	levels := make([]int, 0, len(levelMap))
	for lvl := range levelMap {
		levels = append(levels, lvl)
	}
	sort.Ints(levels)

	var pots []SidePot
	prevLevel := 0
	for _, lvl := range levels {
		diff := lvl - prevLevel
		potAmount := 0
		var eligible []int
		for i, p := range g.Players {
			if p.TotalBet >= lvl {
				potAmount += diff
				if !p.Folded {
					eligible = append(eligible, i)
				}
			} else if p.TotalBet > prevLevel {
				potAmount += p.TotalBet - prevLevel
			}
		}
		if potAmount > 0 && len(eligible) > 0 {
			pots = append(pots, SidePot{Amount: potAmount, Contributors: eligible})
		}
		prevLevel = lvl
	}
	g.SidePots = pots
	return pots
}

func (g *Game) ResolveShowdown() []Payout {
	var nonFolded []*Player
	for _, p := range g.Players {
		if !p.Folded {
			nonFolded = append(nonFolded, p)
		}
	}
	if len(nonFolded) == 1 {
		nonFolded[0].Stack += g.Pot
		return []Payout{{Player: nonFolded[0], Amount: g.Pot}}
	}

	pots := g.CalculateSidePots()
	evals := make(map[int]HandResult, len(nonFolded))
	for _, p := range nonFolded {
		cards := make([]Card, 0, len(p.Hand)+len(g.Community))
		cards = append(cards, p.Hand...)
		cards = append(cards, g.Community...)
		evals[p.ID] = EvaluateBestHand(cards)
	}

	payoutMap := make(map[int]*Payout)
	for _, pot := range pots {
		var winners []*Player
		var bestRes HandResult
		for _, idx := range pot.Contributors {
			p := g.Players[idx]
			res := evals[p.ID]
			if len(winners) == 0 || res.Compare(bestRes) > 0 {
				winners = []*Player{p}
				bestRes = res
			} else if res.Compare(bestRes) == 0 {
				winners = append(winners, p)
			}
		}
		share := pot.Amount / len(winners)
		rem := pot.Amount % len(winners)
		for i, w := range winners {
			won := share
			if i < rem {
				won++
			}
			w.Stack += won
			if existing, ok := payoutMap[w.ID]; ok {
				existing.Amount += won
			} else {
				payoutMap[w.ID] = &Payout{Player: w, Amount: won, HandRank: bestRes.Rank}
			}
		}
	}

	var result []Payout
	for _, p := range g.Players {
		if pay, ok := payoutMap[p.ID]; ok {
			result = append(result, *pay)
		}
	}
	return result
}

func (g *Game) Winner() (*Player, []SidePot) {
	payouts := g.ResolveShowdown()
	if len(payouts) == 0 {
		return nil, g.SidePots
	}
	return payouts[0].Player, g.SidePots
}
