package poker

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"strings"
)

// Card is a compact rank-major index in the standard 52-card deck.
type Card uint8

const ranks = "23456789TJQKA"
const suits = "cdhs"

func (c Card) Rank() int { return int(c)/4 + 2 }
func (c Card) Suit() int { return int(c) % 4 }

func (c Card) String() string {
	if c >= 52 {
		return "?"
	}
	return string([]byte{ranks[c/4], suits[c%4]})
}

func ParseCard(s string) (Card, error) {
	if len(s) == 3 && s[:2] == "10" {
		s = "T" + s[2:]
	}
	if len(s) == 2 {
		r := strings.IndexByte(ranks, strings.ToUpper(s[:1])[0])
		t := strings.IndexByte(suits, strings.ToLower(s[1:])[0])
		if r >= 0 && t >= 0 {
			return Card(r*4 + t), nil
		}
	}
	return 0, fmt.Errorf("invalid card %q", s)
}

func (c Card) MarshalJSON() ([]byte, error) { return json.Marshal(c.String()) }
func (c *Card) UnmarshalJSON(data []byte) error {
	var raw string
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	parsed, err := ParseCard(raw)
	if err == nil {
		*c = parsed
	}
	return err
}

type Cards []Card

func (cs Cards) MarshalJSON() ([]byte, error) {
	if cs == nil {
		return []byte("[]"), nil
	}
	return json.Marshal([]Card(cs))
}

func (cs *Cards) UnmarshalJSON(data []byte) error {
	var raw []Card
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	*cs = raw
	return nil
}

func (cs Cards) Clone() Cards { return append(Cards{}, cs...) }

func Deck(minRank int) Cards {
	deck := make(Cards, 0, (15-minRank)*4)
	for r := minRank; r <= 14; r++ {
		for s := range 4 {
			deck = append(deck, Card((r-2)*4+s))
		}
	}
	return deck
}

func newRNG(seed uint64) *rand.Rand {
	return rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))
}

func shuffle(r *rand.Rand, cards Cards) {
	for i := len(cards) - 1; i > 0; i-- {
		j := r.IntN(i + 1)
		cards[i], cards[j] = cards[j], cards[i]
	}
}

type cardMask uint64

func maskOf(minRank int, groups ...Cards) (cardMask, error) {
	var mask cardMask
	for _, cards := range groups {
		for _, c := range cards {
			if c >= 52 || c.Rank() < minRank {
				return 0, fmt.Errorf("card %s is outside this deck", c)
			}
			bit := cardMask(1) << c
			if mask&bit != 0 {
				return 0, fmt.Errorf("duplicate card %s", c)
			}
			mask |= bit
		}
	}
	return mask, nil
}

func (m cardMask) contains(c Card) bool { return m&(1<<c) != 0 }

func choose(input Cards, count int, visit func(Cards)) {
	chooseUntilError(input, count, func(cards Cards) error {
		visit(cards)
		return nil
	})
}

// chooseUntilError stops walking the tree as soon as a visitor fails.
func chooseUntilError(input Cards, count int, visit func(Cards) error) error {
	var buf [7]Card
	var walk func(int, int) error
	walk = func(depth, offset int) error {
		if depth == count {
			return visit(buf[:count])
		}
		for i := offset; i <= len(input)-(count-depth); i++ {
			buf[depth] = input[i]
			if err := walk(depth+1, i+1); err != nil {
				return err
			}
		}
		return nil
	}
	return walk(0, 0)
}
