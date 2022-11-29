package poker

import (
	"encoding/binary"
	"fmt"
	"math/rand/v2"
)

type Phase string
type Move string

const (
	Betting  Phase = "betting"
	Drawing  Phase = "drawing"
	Complete Phase = "complete"

	Fold    Move = "fold"
	Check   Move = "check"
	Call    Move = "call"
	Raise   Move = "raise"
	Discard Move = "discard"
)

type Action struct {
	Move    Move  `json:"move"`
	To      Chips `json:"to,omitempty"`
	Indices []int `json:"indices,omitempty"`
}

type Legal struct {
	Moves      []Move `json:"moves"`
	Call       Chips  `json:"call"`
	MinTo      Chips  `json:"minTo"`
	MaxTo      Chips  `json:"maxTo"`
	AltTo      Chips  `json:"altTo,omitempty"`
	MinDiscard int    `json:"minDiscard,omitempty"`
	MaxDiscard int    `json:"maxDiscard,omitempty"`
}

type Stakes struct {
	Small Chips `json:"small"`
	Big   Chips `json:"big"`
	Ante  Chips `json:"ante"`
	Bring Chips `json:"bring"`
}

var StandardStakes = Stakes{Small: 1, Big: 2, Ante: 1, Bring: 1}

type Setup struct {
	Profile       string  `json:"profile"`
	Stacks        []Chips `json:"stacks"`
	Button        int     `json:"button"`
	Stakes        Stakes  `json:"stakes"`
	DeckPrefix    Cards   `json:"deckPrefix,omitempty"`
	RulesRevision string  `json:"rulesRevision,omitempty"`
}

type seat struct {
	stack     Chips
	committed Chips
	round     Chips
	actedAt   Chips
	folded    bool
	hole      Cards
	exposed   Cards
	dropped   cardMask
	drawCount []int
}

type Event struct {
	Kind   string `json:"kind"`
	Seat   int    `json:"seat"`
	Street int    `json:"street"`
	Move   Move   `json:"move,omitempty"`
	Amount Chips  `json:"amount,omitempty"`
	Count  int    `json:"count,omitempty"`
	Cards  Cards  `json:"cards,omitempty"`
}

type Decision struct {
	Seat   int    `json:"seat"`
	Action Action `json:"action"`
}

type Hand struct {
	setup              Setup
	profile            Profile
	rng                *rand.Rand
	source             *rand.PCG
	seed               uint64
	seats              []seat
	board, deck, burns Cards
	muck               Cards
	street             int
	phase              Phase
	actor              int
	bet, lastRaise     Chips
	lastLimitWager     Chips
	raises             int
	incompleteBring    bool
	cycleStart         int
	drawRequests       [][]int
	discardNext        int
	events             []Event
	decisions          []Decision
	settlement         *Settlement
}

func NewHand(setup Setup, seed uint64) (*Hand, error) {
	p, err := FindProfile(setup.Profile)
	if err != nil {
		return nil, err
	}
	switch setup.RulesRevision {
	case "", p.Revision:
	case LegacyRules, LimitRulesV2:
		if setup.RulesRevision == LimitRulesV2 && p.Limit != FixedLimit {
			return nil, fmt.Errorf("unsupported rules revision %q for %s", setup.RulesRevision, p.ID)
		}
		p.Revision = setup.RulesRevision
	default:
		return nil, fmt.Errorf("unsupported rules revision %q for %s", setup.RulesRevision, p.ID)
	}
	setup.RulesRevision = p.Revision
	n := len(setup.Stacks)
	if n < 2 || n > p.MaxSeats || setup.Button < 0 || setup.Button >= n {
		return nil, fmt.Errorf("%s supports 2–%d seats and requires a valid button", p.Name, p.MaxSeats)
	}
	b := setup.Stakes
	if b.Small < 1 || b.Small > MaxStack/200 || b.Big < 2*b.Small || b.Big > MaxStack/100 || b.Ante < 0 ||
		b.Ante > b.Big || b.Bring < 1 || b.Bring >= b.Big ||
		(p.Forced != Blinds && b.Ante == 0) {
		return nil, fmt.Errorf("invalid stakes")
	}
	source := rand.NewPCG(seed, seed^0x9e3779b97f4a7c15)
	h := &Hand{setup: setup, profile: p, seed: seed, rng: rand.New(source), source: source, seats: make([]seat, n), actor: -1}
	h.setup.Stacks = append([]Chips{}, setup.Stacks...)
	for i, stack := range setup.Stacks {
		if stack < 1 || stack > MaxStack {
			return nil, fmt.Errorf("seat %d stack outside bounds", i)
		}
		h.seats[i].stack = stack
	}
	h.deck = Deck(p.MinRank)
	shuffle(h.rng, h.deck)
	if len(setup.DeckPrefix) > 0 {
		known, err := maskOf(p.MinRank, setup.DeckPrefix)
		if err != nil {
			return nil, fmt.Errorf("invalid editor deck: %w", err)
		}
		h.setup.DeckPrefix = setup.DeckPrefix.Clone()
		order := make(Cards, 0, len(h.deck))
		order = append(order, setup.DeckPrefix...)
		for _, card := range h.deck {
			if !known.contains(card) {
				order = append(order, card)
			}
		}
		h.deck = order
	}
	for i := range h.seats {
		h.pay(i, b.Ante, false, "ante")
	}
	for c := range p.InitialCards {
		for offset := 1; offset <= n; offset++ {
			i := h.wrap(setup.Button + offset)
			card := h.take()
			if p.Family == Stud && c == p.InitialCards-1 {
				h.seats[i].exposed = append(h.seats[i].exposed, card)
				h.record(Event{Kind: "exposed", Seat: i, Cards: Cards{card}})
			} else {
				h.seats[i].hole = append(h.seats[i].hole, card)
			}
		}
	}
	if p.PreflopBoard > 0 {
		h.burn()
		h.reveal(p.PreflopBoard)
	}
	h.lastRaise = b.Big
	h.resetActed()
	switch p.Forced {
	case Blinds:
		small := h.wrap(setup.Button + 1)
		if n == 2 {
			small = setup.Button
		}
		big := h.wrap(small + 1)
		h.pay(small, b.Small, true, "small-blind")
		h.pay(big, b.Big, true, "big-blind")
		h.bet = b.Big
		if p.Revision != LegacyRules && p.Limit == FixedLimit {
			h.raises = 1
			h.lastLimitWager = h.bet
		}
		h.cycleStart = h.wrap(big + 1)
	case ButtonBlind:
		h.pay(setup.Button, b.Big, true, "button-blind")
		h.bet = b.Big
		h.cycleStart = h.wrap(setup.Button + 1)
	case BringIn:
		bring := h.studOpener(true)
		if p.Revision != LegacyRules {
			for off := 0; off < n && h.seats[bring].stack == 0; off++ {
				bring = h.wrap(bring + 1)
			}
			h.bet = h.pay(bring, b.Bring, true, "bring-in")
		} else {
			h.pay(bring, b.Bring, true, "bring-in")
			h.bet = b.Bring
		}
		h.incompleteBring = h.bet > 0
		h.cycleStart = h.wrap(bring + 1)
	}
	if p.Discard == BeforePreflop {
		h.beginDiscard(0)
		return h, nil
	}
	h.phase = Betting
	return h, h.seekBet(h.cycleStart)
}

func (h *Hand) wrap(i int) int { return i % len(h.seats) }

func (h *Hand) record(event Event) {
	event.Street = h.street
	h.events = append(h.events, event)
}

func (h *Hand) take() Card {
	c := h.deck[0]
	h.deck = h.deck[1:]
	return c
}

func (h *Hand) burn() { h.burns = append(h.burns, h.take()) }

func (h *Hand) reveal(count int) {
	cards := make(Cards, count)
	for i := range cards {
		cards[i] = h.take()
	}
	h.board = append(h.board, cards...)
	h.record(Event{Kind: "board", Seat: -1, Cards: cards})
}

func (h *Hand) pay(i int, requested Chips, round bool, kind string) Chips {
	s := &h.seats[i]
	amount := min(requested, s.stack)
	s.stack -= amount
	s.committed += amount
	if round {
		s.round += amount
	}
	if amount > 0 && kind != "" {
		h.record(Event{Kind: kind, Seat: i, Amount: amount})
	}
	return amount
}

func (h *Hand) pot() Chips {
	var pot Chips
	for _, s := range h.seats {
		pot += s.committed
	}
	return pot
}

func (h *Hand) resetActed() {
	for i := range h.seats {
		h.seats[i].actedAt = -1
	}
}

func (h *Hand) active() int {
	n := 0
	for _, s := range h.seats {
		if !s.folded {
			n++
		}
	}
	return n
}

func (h *Hand) opponentsWithChips(seat int) int {
	n := 0
	for i, s := range h.seats {
		if i != seat && !s.folded && s.stack > 0 {
			n++
		}
	}
	return n
}

func (h *Hand) seekBet(start int) error {
	if h.active() == 1 {
		return h.finish()
	}
	for x := range len(h.seats) {
		i := h.wrap(start + x)
		s := h.seats[i]
		if s.folded || s.stack == 0 {
			continue
		}
		owed := h.owed(i)
		if owed > 0 || s.actedAt < 0 && h.opponentsWithChips(i) > 0 {
			h.actor = i
			return nil
		}
	}
	return h.advance()
}

func (h *Hand) owed(i int) Chips {
	target := h.bet
	if h.opponentsWithChips(i) == 0 {
		target = 0
		for j, s := range h.seats {
			if j != i && !s.folded {
				target = max(target, s.round)
			}
		}
	}
	return max(0, target-h.seats[i].round)
}

func (h *Hand) streetBet() Chips {
	if h.street >= 2 {
		return h.setup.Stakes.Big * 2
	}
	return h.setup.Stakes.Big
}

func (h *Hand) fourthPairOption() bool {
	if h.profile.ID != "stud7-fl" || h.street != 1 || h.lastRaise > h.streetBet() ||
		h.profile.Revision == LegacyRules && h.bet != 0 {
		return false
	}
	for _, s := range h.seats {
		if !s.folded && len(s.exposed) == 2 && s.exposed[0].Rank() == s.exposed[1].Rank() {
			return true
		}
	}
	return false
}

// A short fixed-limit all-in below half a wager leaves a completion
// target measured from the last full wager on the street.
func (h *Hand) limitRaiseBase(unit Chips) Chips {
	if h.profile.Revision == CurrentRules && h.bet-h.lastLimitWager < (unit+1)/2 {
		return h.lastLimitWager
	}
	return h.bet
}

func (h *Hand) legal() Legal {
	if h.actor < 0 || h.phase == Complete {
		return Legal{Moves: []Move{}}
	}
	if h.phase == Drawing {
		l := Legal{Moves: []Move{Discard}, MaxDiscard: h.profile.MaxDiscard}
		if h.profile.Family == Community {
			l.MinDiscard = 1
		}
		return l
	}
	i := h.actor
	s := h.seats[i]
	owed := h.owed(i)
	l := Legal{Moves: []Move{Check}}
	if owed > 0 {
		l.Moves = []Move{Fold, Call}
		l.Call = min(owed, s.stack)
	}
	if h.opponentsWithChips(i) == 0 || s.stack <= owed {
		return l
	}
	fixed := h.profile.Limit == FixedLimit
	reopen := h.lastRaise
	if fixed {
		reopen = (reopen + 1) / 2
	}
	if (s.actedAt >= 0 && h.bet-s.actedAt < reopen) || (fixed && h.raises >= 4 && h.active() > 2) {
		return l
	}
	ceiling := s.round + s.stack
	goal := h.bet + h.lastRaise
	if fixed {
		unit := max(h.streetBet(), h.lastRaise)
		base := h.limitRaiseBase(unit)
		goal = base + unit
		if h.incompleteBring {
			goal = h.streetBet()
		}
		l.MinTo = min(ceiling, goal)
		l.MaxTo = l.MinTo
		if h.fourthPairOption() && ceiling > l.MinTo {
			l.AltTo = min(ceiling, base+2*h.streetBet())
			l.MaxTo = l.AltTo
		}
	} else {
		l.MaxTo = ceiling
		if h.profile.Limit == PotLimit {
			l.MaxTo = min(l.MaxTo, h.bet+h.pot()+owed)
		}
		if l.MaxTo <= h.bet || l.MaxTo < goal && l.MaxTo != ceiling {
			l.MinTo, l.MaxTo = 0, 0
			return l
		}
		l.MinTo = min(goal, l.MaxTo)
	}
	if l.MinTo > h.bet {
		l.Moves = append(l.Moves, Raise)
	}
	return l
}

func (h *Hand) beginDiscard(next int) {
	h.phase, h.discardNext = Drawing, next
	h.drawRequests = make([][]int, len(h.seats))
	h.actor = h.wrap(h.setup.Button + 1)
	for h.seats[h.actor].folded {
		h.actor = h.wrap(h.actor + 1)
	}
}

func (h *Hand) nextBet(street, first int) error {
	h.phase, h.street, h.actor = Betting, street, first
	h.bet, h.lastLimitWager, h.raises, h.incompleteBring = 0, 0, 0, false
	h.lastRaise = h.setup.Stakes.Big
	if h.profile.Limit == FixedLimit {
		h.lastRaise = h.streetBet()
	}
	for i := range h.seats {
		h.seats[i].round = 0
	}
	h.resetActed()
	return h.seekBet(first)
}

func (h *Hand) advance() error {
	if h.street == h.profile.LastStreet {
		return h.finish()
	}
	next := h.street + 1
	first := h.wrap(h.setup.Button + 1)
	switch h.profile.Family {
	case Community:
		if next == 2 && h.profile.Discard == AfterFlop {
			h.beginDiscard(next)
			return nil
		}
		h.dealBoard(next)
	case Stud:
		if err := h.dealStud(next); err != nil {
			return err
		}
		first = h.studOpener(false)
	case Draw:
		h.beginDiscard(next)
		return nil
	}
	return h.nextBet(next, first)
}

func (h *Hand) dealBoard(street int) {
	h.street = street
	if street == 1 {
		if h.profile.PreflopBoard == 0 {
			h.burn()
		}
		h.reveal(3 - h.profile.PreflopBoard)
		return
	}
	h.burn()
	h.reveal(1)
}

func (h *Hand) dealStud(street int) error {
	h.street = street
	if len(h.deck) <= h.active() {
		if h.profile.InitialCards == 3 && street == h.profile.LastStreet && len(h.deck) > 0 {
			h.reveal(1)
			return nil
		}
		return fmt.Errorf("stub cannot cover stud street %d", street)
	}
	h.burn()
	for off := 1; off <= len(h.seats); off++ {
		i := h.wrap(h.setup.Button + off)
		s := &h.seats[i]
		if s.folded {
			continue
		}
		card := h.take()
		if street <= h.profile.StudUpThrough {
			s.exposed = append(s.exposed, card)
			h.record(Event{Kind: "exposed", Seat: i, Cards: Cards{card}})
		} else {
			s.hole = append(s.hole, card)
		}
	}
	return nil
}

func (h *Hand) studOpener(bring bool) int {
	selected := -1
	var best Score
	var highSuit int
	razz := h.profile.Primary == LowA5
	for off := 1; off <= len(h.seats); off++ {
		i := h.wrap(h.setup.Button + off)
		s := h.seats[i]
		if s.folded {
			continue
		}
		var rank Score
		var tiebreak int
		if bring {
			c := s.exposed[0]
			r := c.Rank()
			if razz && r == 14 {
				r = 1
			}
			ordinal := Score(r*4 + c.Suit())
			rank = ordinal
			if !razz {
				rank = 100 - ordinal
			}
		} else {
			rank, tiebreak = shownValue(s.exposed, razz)
		}
		if selected < 0 || rank > best || rank == best && tiebreak > highSuit {
			selected, best, highSuit = i, rank, tiebreak
		}
	}
	return selected
}

func shownValue(cards Cards, low bool) (Score, int) {
	var counts [15]int
	suitAtTop := 0
	for _, c := range cards {
		rank := c.Rank()
		suitAtTop = max(suitAtTop, int(c))
		if low && rank == 14 {
			rank = 1
		}
		counts[rank]++
	}
	var key [5]int
	var groups [5]int
	n := 0
	for copies := 4; copies >= 1; copies-- {
		for rank := 14; rank > 0; rank-- {
			if counts[rank] == copies {
				key[n], n = rank, n+1
				groups[copies]++
			}
		}
	}
	score := pack(groupCategory(groups), key[:n])
	if low {
		score = invertBase - score
	}
	return score, suitAtTop
}

func (h *Hand) finish() error {
	n := len(h.seats)
	contrib := make([]Chips, n)
	folded := make([]bool, n)
	values := make([]HandValue, n)
	showdown := h.active() > 1
	for i, s := range h.seats {
		contrib[i], folded[i] = s.committed, s.folded
		if showdown && !s.folded {
			hole := append(s.hole.Clone(), s.exposed...)
			values[i] = h.profile.Value(hole, h.board)
		}
	}
	result, err := Settle(contrib, folded, values, h.setup.Button)
	if err != nil {
		return err
	}
	for i := range h.seats {
		h.seats[i].stack += result.Paid[i] + result.Refund[i]
	}
	h.phase, h.actor, h.settlement = Complete, -1, &result
	return nil
}

func (h *Hand) fork() *Hand {
	clone := *h
	source := *h.source
	clone.source = &source
	clone.rng = rand.New(&source)
	clone.board, clone.deck, clone.burns, clone.muck = h.board.Clone(), h.deck.Clone(), h.burns.Clone(), h.muck.Clone()
	clone.seats = append([]seat{}, h.seats...)
	for i := range clone.seats {
		s := &clone.seats[i]
		s.hole, s.exposed = s.hole.Clone(), s.exposed.Clone()
		s.drawCount = append([]int{}, s.drawCount...)
	}
	clone.events = append([]Event{}, h.events...)
	clone.decisions = append([]Decision{}, h.decisions...)
	if h.drawRequests != nil {
		clone.drawRequests = append([][]int{}, h.drawRequests...)
	}
	return &clone
}

func SeedFromBytes(data [8]byte) uint64 { return binary.LittleEndian.Uint64(data[:]) }
