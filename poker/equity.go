package poker

import (
	"context"
	"errors"
	"fmt"
	"math"
)

type WeightedHand struct {
	Cards  Cards   `json:"cards"`
	Weight float64 `json:"weight"`
}

type RangeSeat struct {
	Range   []WeightedHand `json:"range"`
	Exposed Cards          `json:"exposed"`
}

type Scenario struct {
	Profile        string      `json:"profile"`
	Board          Cards       `json:"board"`
	Dead           Cards       `json:"dead"`
	Seats          []RangeSeat `json:"seats"`
	DrawsRemaining int         `json:"drawsRemaining"`
	SharedRiver    bool        `json:"sharedRiver"`
}

type EquityOptions struct {
	Samples int    `json:"samples"`
	Budget  int    `json:"budget"`
	Seed    uint64 `json:"seed,string"`
}

type Interval struct {
	Mean float64 `json:"mean"`
	Low  float64 `json:"low"`
	High float64 `json:"high"`
}

type EquitySeat struct {
	Share     Interval `json:"share"`
	Primary   float64  `json:"primaryShare"`
	Secondary float64  `json:"secondaryShare"`
	Scoop     float64  `json:"scoop"`
	Quarter   float64  `json:"quarter"`
	Tie       float64  `json:"tie"`
}

type EquityResult struct {
	Exact     bool         `json:"exact"`
	Deals     int          `json:"deals"`
	Attempts  int          `json:"attempts"`
	Policy    string       `json:"policy"`
	Effective float64      `json:"effectiveSampleSize"`
	Seats     []EquitySeat `json:"seats"`
}

type equityCase struct {
	scenario    Scenario
	profile     Profile
	known       cardMask
	ranges      [][]weightedChoice
	boardFuture int
	seatFuture  []int
	handSize    int
	policy      string
}

type weightedChoice struct {
	cards Cards
	mask  cardMask
	p     float64
}

type equityAccum struct {
	mass, squares float64
	outcomes      []equityMoments
	deals         int
}

type equityMoments struct {
	share, second, primary, secondary, scoop, quarter, tie float64
}

var ErrEquityBudget = errors.New("equity work budget exhausted")

func prepareEquity(s Scenario) (equityCase, error) {
	p, err := FindProfile(s.Profile)
	if err != nil {
		return equityCase{}, err
	}
	if len(s.Seats) < 2 || len(s.Seats) > p.MaxSeats ||
		s.DrawsRemaining < 0 || s.DrawsRemaining > p.LastStreet {
		return equityCase{}, fmt.Errorf("invalid equity seat count or draw stage")
	}
	e := equityCase{scenario: s, profile: p, handSize: p.InitialCards, policy: "forced showdown with no betting",
		seatFuture: make([]int, len(s.Seats)), ranges: make([][]weightedChoice, len(s.Seats))}
	groups := []Cards{s.Board, s.Dead}
	for _, seat := range s.Seats {
		groups = append(groups, seat.Exposed)
		if p.Family != Stud && len(seat.Exposed) != 0 {
			return equityCase{}, fmt.Errorf("only stud profiles have exposed seat cards")
		}
	}
	e.known, err = maskOf(p.MinRank, groups...)
	if err != nil {
		return equityCase{}, err
	}
	if p.Family != Draw && s.DrawsRemaining != 0 || p.Family != Stud && s.SharedRiver {
		return equityCase{}, fmt.Errorf("draw or shared-river setting incompatible with profile")
	}
	switch p.Family {
	case Community:
		b := len(s.Board)
		if b > 5 || b == 2 || b == 1 && p.PreflopBoard != 1 || b == 0 && p.PreflopBoard == 1 {
			return equityCase{}, fmt.Errorf("board size %d is unavailable in %s", b, p.Name)
		}
		e.boardFuture = 5 - b
		if p.Discard != "" {
			e.handSize = 2
			if b <= 3 && len(s.Seats[0].Range) > 0 && len(s.Seats[0].Range[0].Cards) == 3 {
				if p.Discard == BeforePreflop && b > 0 {
					return equityCase{}, fmt.Errorf("Pineapple discards before preflop")
				}
				e.handSize = 3
				e.policy += " with tuned single-card discard"
			}
		}
	case Draw:
		if len(s.Board) != 0 {
			return equityCase{}, fmt.Errorf("draw profiles have no board")
		}
		if s.DrawsRemaining > 0 {
			e.policy += " with tuned replacement choices and no pre-scenario discards"
		}
	case Stud:
		if len(s.Board) > 1 || len(s.Board) > 0 && !s.SharedRiver || s.SharedRiver && p.InitialCards != 3 {
			return equityCase{}, fmt.Errorf("board only available as a seven-card stud shared river")
		}
		if s.SharedRiver {
			e.boardFuture = 1 - len(s.Board)
		}
	}
	baseExposed := len(s.Seats[0].Exposed)
	baseConcealed := 0
	if len(s.Seats[0].Range) > 0 {
		baseConcealed = len(s.Seats[0].Range[0].Cards)
	}
	for i, seat := range s.Seats {
		if len(seat.Range) == 0 || len(seat.Range) > 4096 {
			return equityCase{}, fmt.Errorf("seat %d requires 1–4096 range entries", i)
		}
		size := e.handSize
		if p.Family == Stud {
			size = len(seat.Range[0].Cards)
			exposed := len(seat.Exposed)
			minConcealed := p.InitialCards - 1
			maxExposed := 1 + p.StudUpThrough
			sealed := p.LastStreet > p.StudUpThrough && !s.SharedRiver && exposed == maxExposed
			if size != baseConcealed || exposed != baseExposed || exposed < 1 || exposed > maxExposed ||
				size != minConcealed && (!sealed || size != minConcealed+1) ||
				len(s.Board) == 1 && exposed != maxExposed {
				return equityCase{}, fmt.Errorf("seat %d concealed or exposed count cannot represent the shared stud street", i)
			}
			e.seatFuture[i] = p.InitialCards + p.LastStreet - size - exposed
			if s.SharedRiver {
				e.seatFuture[i]--
			}
		}
		var largest, mass float64
		for _, hand := range seat.Range {
			if !(hand.Weight > 0) || !finite(hand.Weight) {
				return equityCase{}, fmt.Errorf("seat %d range weights must be positive and finite", i)
			}
			if len(hand.Cards) != size {
				return equityCase{}, fmt.Errorf("seat %d requires %d private cards", i, size)
			}
			mask, err := maskOf(p.MinRank, hand.Cards)
			if err != nil {
				return equityCase{}, err
			}
			if mask&e.known != 0 {
				continue
			}
			largest = max(largest, hand.Weight)
			e.ranges[i] = append(e.ranges[i], weightedChoice{hand.Cards, mask, hand.Weight})
		}
		if len(e.ranges[i]) == 0 {
			return equityCase{}, fmt.Errorf("all range entries for seat %d are blocked", i)
		}
		for j, choice := range e.ranges[i] {
			weight := choice.p / largest
			if weight < 1e-12 {
				return equityCase{}, fmt.Errorf("seat %d weight ratio exceeds supported precision", i)
			}
			e.ranges[i][j].p = weight
			mass += weight
		}
		for j := range e.ranges[i] {
			e.ranges[i][j].p /= mass
		}
	}
	return e, nil
}

func finite(x float64) bool { return !math.IsNaN(x) && !math.IsInf(x, 0) }

func Equity(ctx context.Context, scenario Scenario, options EquityOptions) (EquityResult, error) {
	if err := ctx.Err(); err != nil {
		return EquityResult{}, err
	}
	e, err := prepareEquity(scenario)
	if err != nil {
		return EquityResult{}, err
	}
	if options.Budget < 1 || options.Budget > 5_000_000 || options.Samples < 0 || options.Samples > options.Budget {
		return EquityResult{}, fmt.Errorf("invalid equity budget or sample count")
	}
	exact := options.Samples == 0
	if exact && scenario.DrawsRemaining > 1 {
		return EquityResult{}, fmt.Errorf("select sampled equity for multiple remaining draws")
	}
	acc := equityAccum{outcomes: make([]equityMoments, len(e.ranges))}
	attempts := 0
	consume := func() error {
		attempts++
		if attempts > options.Budget {
			return ErrEquityBudget
		}
		if attempts%128 == 1 {
			return ctx.Err()
		}
		return nil
	}
	optionsHands := make([]Cards, len(e.ranges))
	if exact {
		err = e.exact(optionsHands, e.known, 0, 1, consume, &acc)
	} else {
		err = e.sample(optionsHands, options, consume, &acc)
	}
	if err != nil {
		return EquityResult{}, err
	}
	if acc.deals == 0 {
		return EquityResult{}, fmt.Errorf("no feasible joint assignment and runout")
	}
	return acc.result(exact, attempts, e.policy), nil
}

func (e equityCase) exact(hands []Cards, used cardMask, seat int, weight float64, consume func() error, acc *equityAccum) error {
	if seat < len(hands) {
		for _, choice := range e.ranges[seat] {
			if err := consume(); err != nil {
				return err
			}
			if used&choice.mask != 0 {
				continue
			}
			hands[seat] = choice.cards
			if err := e.exact(hands, used|choice.mask, seat+1, weight*choice.p, consume, acc); err != nil {
				return err
			}
		}
		return nil
	}
	pool := unmasked(e.profile.MinRank, used)
	if e.scenario.DrawsRemaining == 1 {
		return e.exactFinalDraw(hands, pool, weight, consume, acc)
	}
	boardWidths := []int{e.boardFuture}
	if e.handSize == 3 && e.profile.Discard == AfterFlop && len(e.scenario.Board) == 0 {
		// A Crazy Pineapple discard reacts to the flop only.
		boardWidths = []int{3, 2}
	}
	widths := append(boardWidths, e.seatFuture...)
	var run func(int, cardMask) error
	board := e.scenario.Board.Clone()
	current := make([]Cards, len(hands))
	for i := range hands {
		current[i] = append(hands[i].Clone(), e.scenario.Seats[i].Exposed...)
	}
	run = func(group int, unavailable cardMask) error {
		if group == len(widths) {
			if err := consume(); err != nil {
				return err
			}
			outcome := current
			if e.handSize == 3 && e.profile.Discard != "" {
				outcome = e.communityDiscards(current, board)
			}
			acc.add(e.profile, outcome, board, weight)
			return nil
		}
		n := widths[group]
		if n == 0 {
			return run(group+1, unavailable)
		}
		available := make(Cards, 0, len(pool))
		for _, c := range pool {
			if !unavailable.contains(c) {
				available = append(available, c)
			}
		}
		return chooseUntilError(available, n, func(cards Cards) error {
			subset, _ := maskOf(e.profile.MinRank, cards)
			if group < len(boardWidths) {
				size := len(board)
				board = append(board, cards...)
				err := run(group+1, unavailable|subset)
				board = board[:size]
				return err
			}
			i := group - len(boardWidths)
			size := len(current[i])
			current[i] = append(current[i], cards...)
			err := run(group+1, unavailable|subset)
			current[i] = current[i][:size]
			return err
		})
	}
	return run(0, 0)
}

func unmasked(minRank int, used cardMask) Cards {
	result := Deck(minRank)
	filtered := result[:0]
	for _, c := range result {
		if !used.contains(c) {
			filtered = append(filtered, c)
		}
	}
	return filtered
}

func takeChoice(r []weightedChoice, coin float64) weightedChoice {
	for _, row := range r {
		coin -= row.p
		if coin < 0 {
			return row
		}
	}
	return r[len(r)-1]
}

func (e equityCase) sample(hands []Cards, o EquityOptions, consume func() error, acc *equityAccum) error {
	rng := newRNG(o.Seed)
	for acc.deals < o.Samples {
		if err := consume(); err != nil {
			return err
		}
		used, collide := e.known, false
		for i := range hands {
			choice := takeChoice(e.ranges[i], rng.Float64())
			if used&choice.mask != 0 {
				collide = true
				break
			}
			used |= choice.mask
			hands[i] = append(choice.cards.Clone(), e.scenario.Seats[i].Exposed...)
		}
		if collide {
			continue
		}
		stub := unmasked(e.profile.MinRank, used)
		shuffle(rng, stub)
		count := e.boardFuture
		for _, n := range e.seatFuture {
			count += n
		}
		if count > len(stub) {
			return fmt.Errorf("known and latent cards leave insufficient runout")
		}
		board := append(e.scenario.Board.Clone(), stub[:e.boardFuture]...)
		stub = stub[e.boardFuture:]
		for i, n := range e.seatFuture {
			hands[i] = append(hands[i], stub[:n]...)
			stub = stub[n:]
		}
		if e.profile.Discard != "" && e.handSize == 3 {
			hands = e.communityDiscards(hands, board)
		}
		if e.scenario.DrawsRemaining > 0 {
			h := Hand{profile: e.profile, rng: rng, deck: stub, phase: Drawing, seats: make([]seat, len(hands))}
			for i, hand := range hands {
				h.seats[i].hole = hand
			}
			for range e.scenario.DrawsRemaining {
				var slots []int
				for i, s := range h.seats {
					view := View{Profile: e.profile, Viewer: 0, Seats: []SeatView{{Hole: s.hole}}}
					indices := discardPlan(view)
					for j := len(indices) - 1; j >= 0; j-- {
						idx := indices[j]
						c := h.seats[i].hole[idx]
						h.muck = append(h.muck, c)
						h.seats[i].dropped |= 1 << c
						h.seats[i].hole = append(h.seats[i].hole[:idx], h.seats[i].hole[idx+1:]...)
						slots = append(slots, i)
					}
				}
				if err := h.replacements(slots); err != nil {
					return err
				}
			}
			for i := range hands {
				hands[i] = h.seats[i].hole
			}
		}
		acc.add(e.profile, hands, board, 1)
	}
	return nil
}

func (a *equityAccum) add(p Profile, hands []Cards, board Cards, weight float64) {
	var values [10]HandValue
	var top, low Score
	for i, hole := range hands {
		values[i] = p.Value(hole, board)
		top, low = max(top, values[i].Primary), max(low, values[i].Secondary)
	}
	nTop, nLow := 0, 0
	for _, v := range values[:len(hands)] {
		if v.Primary == top {
			nTop++
		}
		if low > 0 && v.Secondary == low {
			nLow++
		}
	}
	a.mass += weight
	a.squares += weight * weight
	a.deals++
	for i, v := range values[:len(hands)] {
		var primary, secondary float64
		if v.Primary == top {
			primary = 1 / float64(nTop)
			if nLow > 0 {
				primary /= 2
			}
		}
		if nLow > 0 && v.Secondary == low {
			secondary = .5 / float64(nLow)
		}
		total := primary + secondary
		o := &a.outcomes[i]
		o.share += total * weight
		o.second += total * total * weight
		o.primary += primary * weight
		o.secondary += secondary * weight
		if total == 1 {
			o.scoop += weight
		}
		if total == .25 {
			o.quarter += weight
		}
		if primary > 0 && nTop > 1 || secondary > 0 && nLow > 1 {
			o.tie += weight
		}
	}
}

func (a equityAccum) result(exact bool, attempts int, policy string) EquityResult {
	r := EquityResult{Exact: exact, Deals: a.deals, Attempts: attempts, Policy: policy,
		Effective: a.mass * a.mass / a.squares, Seats: make([]EquitySeat, len(a.outcomes))}
	for i, o := range a.outcomes {
		m := o.share / a.mass
		delta := 0.0
		if !exact {
			// Use a finite-sample Hoeffding bound for a share in [0,1].
			delta = math.Sqrt(math.Log(40) / (2 * r.Effective))
		}
		r.Seats[i] = EquitySeat{Interval{m, max(0, m-delta), min(1, m+delta)}, o.primary / a.mass,
			o.secondary / a.mass, o.scoop / a.mass, o.quarter / a.mass, o.tie / a.mass}
	}
	return r
}
