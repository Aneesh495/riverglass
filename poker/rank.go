package poker

import "math/bits"

type Ranker string

const (
	High      Ranker = "high"
	ShortHigh Ranker = "short-high"
	Low27     Ranker = "deuce-seven"
	LowA5     Ranker = "ace-five"
	Low8      Ranker = "eight-or-better"
	Badugi    Ranker = "badugi-ace-low"
	Badugi27  Ranker = "badugi-ace-high"
)

// Score is ordered within a ranker. Zero means no qualifying or constructible hand.
type Score uint32

const invertBase Score = 0xffffff

func pack(category int, key []int) Score {
	score := Score(category)
	for i := range 5 {
		score <<= 4
		if i < len(key) {
			score |= Score(key[i])
		}
	}
	return score
}

func (s Score) Category() int { return int(s >> 20) }

func five(cards Cards, ranker Ranker) Score {
	var counts [15]int
	var mask uint16
	flush := true
	for _, c := range cards {
		rank := c.Rank()
		if (ranker == Low8 || ranker == LowA5) && rank == 14 {
			rank = 1
		}
		counts[rank]++
		mask |= 1 << rank
		flush = flush && c.Suit() == cards[0].Suit()
	}
	if ranker == Low8 && (bits.OnesCount16(mask) != 5 || mask&^0x1fe != 0) {
		return 0
	}
	var key [5]int
	var n int
	var groups [5]int
	for size := 4; size >= 1; size-- {
		for r := 14; r >= 1; r-- {
			if counts[r] == size {
				key[n] = r
				n++
				groups[size]++
			}
		}
	}
	if ranker == LowA5 || ranker == Low8 {
		return invertBase - pack(groupCategory(groups), key[:n])
	}
	straight := 0
	if n == 5 {
		top := bits.Len16(mask) - 1
		if mask == 31<<(top-4) {
			straight = top
		}
		if ranker == High && mask == 0x403c {
			straight = 5
		}
		if ranker == ShortHigh && mask == 0x43c0 {
			straight = 9
		}
	}
	category := groupCategory(groups)
	if ranker == ShortHigh && category == 6 {
		category = 5
	}
	switch {
	case straight > 0 && flush:
		category = 8
		key[0], n = straight, 1
	case flush:
		category = 5
		if ranker == ShortHigh {
			category = 6
		}
	case straight > 0:
		category = 4
		key[0], n = straight, 1
	}
	result := pack(category, key[:n])
	if ranker == Low27 {
		return invertBase - result
	}
	return result
}

func groupCategory(groups [5]int) int {
	switch {
	case groups[4] > 0:
		return 7
	case groups[3] > 0 && groups[2] > 0:
		return 6
	case groups[3] > 0:
		return 3
	case groups[2] == 2:
		return 2
	case groups[2] == 1:
		return 1
	default:
		return 0
	}
}

func badugi(cards Cards, aceLow bool) Score {
	var best Score
	for size := min(4, len(cards)); size > 0; size-- {
		choose(cards, size, func(group Cards) {
			var suitMask, rankMask uint16
			for _, c := range group {
				rank := c.Rank()
				if aceLow && rank == 14 {
					rank = 1
				}
				suitMask |= 1 << c.Suit()
				rankMask |= 1 << rank
			}
			if bits.OnesCount16(suitMask) != size || bits.OnesCount16(rankMask) != size {
				return
			}
			var key [4]int
			for i := range size {
				r := bits.Len16(rankMask) - 1
				key[i] = r
				rankMask &^= 1 << r
			}
			best = max(best, pack(size, nil)+0xfffff-pack(0, key[:size]))
		})
		if best != 0 {
			break
		}
	}
	return best
}

type Construction string

const (
	AnyFive  Construction = "any-five"
	TwoThree Construction = "two-from-hand-three-from-board"
)

type HandValue struct {
	Primary   Score `json:"primary"`
	Secondary Score `json:"secondary"`
}

func evaluate(hole, board Cards, shape Construction, ranker Ranker) Score {
	if ranker == Badugi || ranker == Badugi27 {
		return badugi(hole, ranker == Badugi)
	}
	var best Score
	if shape == TwoThree {
		choose(hole, 2, func(left Cards) {
			choose(board, 3, func(right Cards) {
				fiveCards := [5]Card{left[0], left[1], right[0], right[1], right[2]}
				best = max(best, five(fiveCards[:], ranker))
			})
		})
	} else {
		var pool [10]Card
		n := copy(pool[:], hole)
		n += copy(pool[n:], board)
		choose(pool[:n], 5, func(cards Cards) {
			best = max(best, five(cards, ranker))
		})
	}
	return best
}

func (p Profile) Value(hole, board Cards) HandValue {
	value := HandValue{Primary: evaluate(hole, board, p.Construction, p.Primary)}
	if p.Secondary != "" {
		value.Secondary = evaluate(hole, board, p.Construction, p.Secondary)
	}
	return value
}
