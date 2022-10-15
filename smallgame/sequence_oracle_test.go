package smallgame

import (
	"math"
	"testing"
)

// Each terminal utility is a coefficient of the responding player's sequence
// of choices. The trie collects it after applying only opponent and chance
// reach. Independent information sets at a common sequence can each be
// optimized independently under perfect recall.
type sequenceValue struct {
	constant float64
	next     map[string][]*sequenceValue
}

func (s *sequenceValue) branch(info string, action, width int) *sequenceValue {
	if s.next == nil {
		s.next = make(map[string][]*sequenceValue)
	}
	children := s.next[info]
	if children == nil {
		children = make([]*sequenceValue, width)
		s.next[info] = children
	}
	if children[action] == nil {
		children[action] = &sequenceValue{}
	}
	return children[action]
}

func (s *sequenceValue) maximum() float64 {
	sum := s.constant
	for _, choices := range s.next {
		best := math.Inf(-1)
		for _, choice := range choices {
			best = max(best, choice.maximum())
		}
		sum += best
	}
	return sum
}

func buildSequenceReference(root *node, sets map[string]*infoset, respondent int) *sequenceValue {
	result := &sequenceValue{}
	direction := float64(1 - 2*respondent)
	var expand func(*node, *sequenceValue, float64)
	expand = func(state *node, sequence *sequenceValue, coefficient float64) {
		if state.player == -2 {
			sequence.constant += coefficient * state.utility * direction
			return
		}
		for a, next := range state.children {
			switch state.player {
			case -1:
				expand(next, sequence, coefficient/float64(len(state.children)))
			case respondent:
				expand(next, sequence.branch(state.info, a, len(state.children)), coefficient)
			default:
				expand(next, sequence, coefficient*sets[state.info].strategy[a])
			}
		}
	}
	expand(root, result, 1)
	return result
}

func TestBestResponseAgainstTerminalSequenceOracle(t *testing.T) {
	for _, game := range []kind{kuhn, community, stud, draw} {
		root, err := build(game)
		if err != nil {
			t.Fatal(err)
		}
		sets, err := inspect(root)
		if err != nil {
			t.Fatal(err)
		}
		for trial := range 12 {
			for key, set := range sets {
				salt := uint(7 + trial)
				for _, symbol := range key {
					salt = salt*33 + uint(symbol)
				}
				var sum float64
				for i := range set.strategy {
					set.strategy[i] = float64(1 + (salt>>(i*5))%31)
					sum += set.strategy[i]
				}
				for i := range set.strategy {
					set.strategy[i] /= sum
				}
			}
			for player := range 2 {
				got := bestRespond(root, sets, player)
				want := buildSequenceReference(root, sets, player).maximum()
				if math.Abs(got-want) > 1e-12 {
					t.Fatalf("%s seat %d trial %d best response %g differs from %g", game, player, trial, got, want)
				}
			}
		}
	}
}
