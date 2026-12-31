package poker

import (
	"testing"
)

func testBestHand(t *testing.T, hole []Card, community []Card, expected HandRank, name string) {
	t.Helper()
	all := make([]Card, 0, len(hole)+len(community))
	all = append(all, hole...)
	all = append(all, community...)
	result := EvaluateBestHand(all)
	if result.Rank != expected {
		t.Errorf("%s: expected %v, got %v (comparators: %v)",
			name, expected, result.Rank, result.comparators)
	}
}

func TestHandCategories(t *testing.T) {
	testBestHand(t,
		[]Card{{Spades, RankAce}, {Spades, RankKing}},
		[]Card{{Hearts, RankQueen}, {Clubs, RankJack}, {Diamonds, Rank9}},
		HighCard, "AK high card")

	testBestHand(t,
		[]Card{{Spades, RankAce}, {Hearts, RankAce}},
		[]Card{{Clubs, RankKing}, {Diamonds, RankQueen}, {Spades, RankJack}},
		OnePair, "pair of Aces")

	testBestHand(t,
		[]Card{{Spades, RankAce}, {Hearts, RankKing}},
		[]Card{{Clubs, RankAce}, {Diamonds, RankKing}, {Spades, RankQueen}},
		TwoPair, "two pair Aces and Kings")

	testBestHand(t,
		[]Card{{Spades, RankQueen}, {Hearts, RankQueen}},
		[]Card{{Clubs, RankQueen}, {Diamonds, RankJack}, {Spades, Rank10}},
		ThreeOfAKind, "three Queens")

	testBestHand(t,
		[]Card{{Spades, Rank10}, {Hearts, RankJack}},
		[]Card{{Clubs, RankQueen}, {Diamonds, RankKing}, {Spades, RankAce}},
		Straight, "10-J-Q-K-A straight")

	testBestHand(t,
		[]Card{{Spades, RankAce}, {Hearts, Rank2}},
		[]Card{{Clubs, Rank3}, {Diamonds, Rank4}, {Spades, Rank5}},
		Straight, "A-2-3-4-5 wheel")

	testBestHand(t,
		[]Card{{Spades, RankAce}, {Spades, RankKing}},
		[]Card{{Spades, RankQueen}, {Spades, RankJack}, {Spades, Rank9}},
		Flush, "spade flush")

	testBestHand(t,
		[]Card{{Spades, RankAce}, {Hearts, RankAce}},
		[]Card{{Clubs, RankAce}, {Diamonds, RankKing}, {Spades, RankKing}},
		FullHouse, "aces full of kings")

	testBestHand(t,
		[]Card{{Spades, RankAce}, {Hearts, RankAce}},
		[]Card{{Clubs, RankAce}, {Diamonds, RankAce}, {Spades, RankKing}},
		FourOfAKind, "four Aces")

	testBestHand(t,
		[]Card{{Spades, Rank9}, {Spades, Rank10}},
		[]Card{{Spades, RankJack}, {Spades, RankQueen}, {Spades, RankKing}},
		StraightFlush, "9-K straight flush")

	testBestHand(t,
		[]Card{{Spades, RankAce}, {Spades, RankKing}},
		[]Card{{Spades, RankQueen}, {Spades, RankJack}, {Spades, Rank10}},
		RoyalFlush, "royal flush")
}

func TestTwoPairComparison(t *testing.T) {
	// AA KK 3 beats AA 22 K
	h1 := EvaluateBestHand([]Card{
		{Spades, RankAce}, {Hearts, RankAce},
		{Clubs, RankKing}, {Diamonds, RankKing}, {Spades, Rank3},
	})
	h2 := EvaluateBestHand([]Card{
		{Spades, RankAce}, {Hearts, RankAce},
		{Clubs, Rank2}, {Diamonds, Rank2}, {Spades, RankKing},
	})
	if !h1.WinAgainst(h2) {
		t.Errorf("AA KK 3 must beat AA 22 K")
	}
}

func Test7CardFullHouse(t *testing.T) {
	hole := []Card{{Spades, RankAce}, {Hearts, RankKing}}
	community := []Card{
		{Clubs, RankAce}, {Diamonds, RankKing},
		{Spades, RankQueen}, {Hearts, RankQueen}, {Clubs, RankQueen},
	}
	testBestHand(t, hole, community, FullHouse, "QQQAA full house from 7 cards")
}

func TestUniqueCardsInHandAndBoard(t *testing.T) {
	g := NewGame(Blinds{SB: 5, BB: 10}, []string{"Alice", "Bob", "Charlie"})
	g.Start()
	g.NextPhase() // Flop
	g.NextPhase() // Turn
	g.NextPhase() // River

	seen := make(map[Card]bool)
	for _, p := range g.Players {
		for _, c := range p.Hand {
			if seen[c] {
				t.Fatalf("duplicate card dealt: %v", c)
			}
			seen[c] = true
		}
	}
	for _, c := range g.Community {
		if seen[c] {
			t.Fatalf("duplicate community card dealt: %v", c)
		}
		seen[c] = true
	}
}

func TestSidePotsAndSplitPot(t *testing.T) {
	g := NewGame(Blinds{SB: 5, BB: 10}, []string{"Alice", "Bob", "Charlie"})
	g.Players[0].Stack = 100
	g.Players[1].Stack = 300
	g.Players[2].Stack = 300
	g.Start()

	// Simulate all-in bets: Alice=100, Bob=300, Charlie=300
	g.Players[0].Stack, g.Players[0].TotalBet, g.Players[0].AllIn = 0, 100, true
	g.Players[1].Stack, g.Players[1].TotalBet, g.Players[1].AllIn = 0, 300, true
	g.Players[2].Stack, g.Players[2].TotalBet, g.Players[2].AllIn = 0, 300, true
	g.Pot = 700

	// Alice has best hand (Trip Aces), Bob & Charlie tie for side pot (Two Pair)
	g.Players[0].Hand = []Card{{Spades, RankAce}, {Hearts, RankAce}}
	g.Players[1].Hand = []Card{{Spades, RankKing}, {Hearts, Rank2}}
	g.Players[2].Hand = []Card{{Clubs, RankKing}, {Diamonds, Rank3}}
	g.Community = []Card{
		{Clubs, RankAce}, {Diamonds, RankKing},
		{Spades, Rank9}, {Hearts, Rank8}, {Clubs, Rank7},
	}
	g.Phase = Showdown

	payouts := g.ResolveShowdown()
	if len(payouts) != 3 {
		t.Fatalf("expected 3 payouts, got %d", len(payouts))
	}
	// Alice wins main pot (300), Bob & Charlie split side pot (400 / 2 = 200 each)
	if g.Players[0].Stack != 300 || g.Players[1].Stack != 200 || g.Players[2].Stack != 200 {
		t.Errorf("unexpected stacks after side/split pot: Alice=%d Bob=%d Charlie=%d",
			g.Players[0].Stack, g.Players[1].Stack, g.Players[2].Stack)
	}
}
