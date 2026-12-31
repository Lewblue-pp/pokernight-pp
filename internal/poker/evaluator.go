package poker

import (
	"sort"
)

type HandRank int

const (
	HighCard HandRank = iota
	OnePair
	TwoPair
	ThreeOfAKind
	Straight
	Flush
	FullHouse
	FourOfAKind
	StraightFlush
	RoyalFlush
)

func (r HandRank) String() string {
	switch r {
	case HighCard:
		return "High Card"
	case OnePair:
		return "One Pair"
	case TwoPair:
		return "Two Pair"
	case ThreeOfAKind:
		return "Three of a Kind"
	case Straight:
		return "Straight"
	case Flush:
		return "Flush"
	case FullHouse:
		return "Full House"
	case FourOfAKind:
		return "Four of a Kind"
	case StraightFlush:
		return "Straight Flush"
	case RoyalFlush:
		return "Royal Flush"
	default:
		return "Unknown"
	}
}

type HandResult struct {
	Rank        HandRank
	comparators []Rank
	cards       []Card
}

// Compare returns 1 if hr wins, -1 if other wins, 0 on exact tie.
func (hr HandResult) Compare(other HandResult) int {
	if hr.Rank > other.Rank {
		return 1
	}
	if hr.Rank < other.Rank {
		return -1
	}
	for i := 0; i < len(hr.comparators) && i < len(other.comparators); i++ {
		if hr.comparators[i] > other.comparators[i] {
			return 1
		}
		if hr.comparators[i] < other.comparators[i] {
			return -1
		}
	}
	return 0
}

func (hr HandResult) WinAgainst(other HandResult) bool {
	return hr.Compare(other) > 0
}

func EvaluateBestHand(cards []Card) HandResult {
	if len(cards) < 5 {
		return evaluateHighCard(cards)
	}
	subsets := subsets5(cards)
	best := evaluateFiveCard(subsets[0])
	for _, h := range subsets[1:] {
		res := evaluateFiveCard(h)
		if res.WinAgainst(best) {
			best = res
		}
	}
	return best
}

func evaluateFiveCard(cards []Card) HandResult {
	sorted := sortedCards(cards)
	isFlush := isFlushHand(sorted)
	isStraight, straightHigh := isStraightHand(sorted)
	counts := rankCounts(sorted)

	if isFlush && isStraight {
		if straightHigh == RankAce {
			return HandResult{Rank: RoyalFlush, comparators: []Rank{straightHigh}, cards: sorted}
		}
		return HandResult{Rank: StraightFlush, comparators: []Rank{straightHigh}, cards: sorted}
	}

	for rank, cnt := range counts {
		if cnt == 4 {
			kicker := findKicker(sorted, rank)
			return HandResult{
				Rank:        FourOfAKind,
				comparators: []Rank{rank, kicker},
				cards:       sorted,
			}
		}
	}

	tripRank, pairRank := Rank(-1), Rank(-1)
	for rank, cnt := range counts {
		if cnt == 3 {
			tripRank = rank
		} else if cnt == 2 {
			pairRank = rank
		}
	}
	if tripRank != Rank(-1) && pairRank != Rank(-1) {
		return HandResult{
			Rank:        FullHouse,
			comparators: []Rank{tripRank, pairRank},
			cards:       sorted,
		}
	}

	if isFlush {
		return HandResult{
			Rank:        Flush,
			comparators: []Rank{sorted[0].Rank, sorted[1].Rank, sorted[2].Rank, sorted[3].Rank, sorted[4].Rank},
			cards:       sorted,
		}
	}

	if isStraight {
		return HandResult{
			Rank:        Straight,
			comparators: []Rank{straightHigh},
			cards:       sorted,
		}
	}

	if tripRank != Rank(-1) {
		kickers := findKickers(sorted, tripRank, 2)
		return HandResult{
			Rank:        ThreeOfAKind,
			comparators: append([]Rank{tripRank}, kickers...),
			cards:       sorted,
		}
	}

	var pairs []Rank
	for rank, cnt := range counts {
		if cnt == 2 {
			pairs = append(pairs, rank)
		}
	}
	if len(pairs) == 2 {
		if pairs[1] > pairs[0] {
			pairs[0], pairs[1] = pairs[1], pairs[0]
		}
		kicker := findKickerExclude(sorted, pairs[0], pairs[1])
		return HandResult{
			Rank:        TwoPair,
			comparators: []Rank{pairs[0], pairs[1], kicker},
			cards:       sorted,
		}
	}

	if len(pairs) == 1 {
		kickers := findKickers(sorted, pairs[0], 3)
		return HandResult{
			Rank:        OnePair,
			comparators: append([]Rank{pairs[0]}, kickers...),
			cards:       sorted,
		}
	}

	return HandResult{
		Rank:        HighCard,
		comparators: []Rank{sorted[0].Rank, sorted[1].Rank, sorted[2].Rank, sorted[3].Rank, sorted[4].Rank},
		cards:       sorted,
	}
}

func evaluateHighCard(cards []Card) HandResult {
	sorted := sortedCards(cards)
	cmps := make([]Rank, len(sorted))
	for i, c := range sorted {
		cmps[i] = c.Rank
	}
	return HandResult{Rank: HighCard, comparators: cmps, cards: sorted}
}

func sortedCards(cards []Card) []Card {
	sorted := make([]Card, len(cards))
	copy(sorted, cards)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].Rank > sorted[j].Rank
	})
	return sorted
}

func rankCounts(cards []Card) map[Rank]int {
	counts := make(map[Rank]int, len(cards))
	for _, c := range cards {
		counts[c.Rank]++
	}
	return counts
}

func isFlushHand(cards []Card) bool {
	if len(cards) < 5 {
		return false
	}
	suit := cards[0].Suit
	for _, c := range cards[1:] {
		if c.Suit != suit {
			return false
		}
	}
	return true
}

func isStraightHand(sorted []Card) (bool, Rank) {
	if len(sorted) < 5 {
		return false, -1
	}
	for i := 0; i < 4; i++ {
		if sorted[i].Rank == sorted[i+1].Rank {
			return false, -1
		}
	}
	if sorted[0].Rank-sorted[4].Rank == 4 {
		return true, sorted[0].Rank
	}
	// A-5-4-3-2 wheel
	if sorted[0].Rank == RankAce && sorted[1].Rank == Rank5 &&
		sorted[2].Rank == Rank4 && sorted[3].Rank == Rank3 && sorted[4].Rank == Rank2 {
		return true, Rank5
	}
	return false, -1
}

func findKicker(sorted []Card, exclude Rank) Rank {
	for _, c := range sorted {
		if c.Rank != exclude {
			return c.Rank
		}
	}
	return -1
}

func findKickerExclude(sorted []Card, exclude1, exclude2 Rank) Rank {
	for _, c := range sorted {
		if c.Rank != exclude1 && c.Rank != exclude2 {
			return c.Rank
		}
	}
	return -1
}

func findKickers(sorted []Card, exclude Rank, n int) []Rank {
	kickers := make([]Rank, 0, n)
	for _, c := range sorted {
		if c.Rank != exclude {
			kickers = append(kickers, c.Rank)
			if len(kickers) == n {
				break
			}
		}
	}
	return kickers
}

func subsets5(cards []Card) [][]Card {
	var res [][]Card
	n := len(cards)
	var comb func(start int, cur []Card)
	comb = func(start int, cur []Card) {
		if len(cur) == 5 {
			cp := make([]Card, 5)
			copy(cp, cur)
			res = append(res, cp)
			return
		}
		for i := start; i <= n-(5-len(cur)); i++ {
			comb(i+1, append(cur, cards[i]))
		}
	}
	comb(0, make([]Card, 0, 5))
	return res
}
