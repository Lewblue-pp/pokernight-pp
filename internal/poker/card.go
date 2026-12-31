package poker

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"sort"
)

// Suit represents a playing card suit.
type Suit int

const (
	Spades   Suit = iota // ♠
	Clubs                // ♣
	Hearts               // ♥
	Diamonds             // ♦
)

func (s Suit) String() string {
	switch s {
	case Spades:
		return "♠"
	case Clubs:
		return "♣"
	case Hearts:
		return "♥"
	case Diamonds:
		return "♦"
	default:
		return "?"
	}
}

// Rank represents a playing card rank.
type Rank int

const (
	Rank2  Rank = iota + 2 // 2
	Rank3                  // 3
	Rank4                  // 4
	Rank5                  // 5
	Rank6                  // 6
	Rank7                  // 7
	Rank8                  // 8
	Rank9                  // 9
	Rank10                 // 10
	RankJack               // J
	RankQueen              // Q
	RankKing               // K
	RankAce                // A
)

func (r Rank) String() string {
	switch r {
	case Rank10:
		return "T"
	case RankJack:
		return "J"
	case RankQueen:
		return "Q"
	case RankKing:
		return "K"
	case RankAce:
		return "A"
	default:
		return fmt.Sprintf("%d", r)
	}
}

// Card is a single playing card.
type Card struct {
	Suit Suit
	Rank Rank
}

func (c Card) String() string {
	return c.Rank.String() + c.Suit.String()
}

// Deck is a standard 52-card deck.
type Deck []Card

// NewDeck creates a fresh deck ordered by suit then rank.
func NewDeck() Deck {
	d := make(Deck, 0, 52)
	for s := Spades; s <= Diamonds; s++ {
		for r := Rank2; r <= RankAce; r++ {
			d = append(d, Card{Suit: s, Rank: r})
		}
	}
	return d
}

// Shuffle shuffles the deck in place using crypto/rand.
func (d Deck) Shuffle() {
	n := big.NewInt(0)
	for i := len(d) - 1; i > 0; i-- {
		n.SetInt64(int64(i + 1))
		k, err := rand.Int(rand.Reader, n)
		if err != nil {
			panic(err) // crypto/rand failure — unrecoverable
		}
		j := int(k.Int64())
		d[i], d[j] = d[j], d[i]
	}
}

// Hand sorts cards in descending rank order (for display and evaluation).
func Hand(cards []Card) []Card {
	sorted := make([]Card, len(cards))
	copy(sorted, cards)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].Rank > sorted[j].Rank
	})
	return sorted
}
