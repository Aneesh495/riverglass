package smallgame

import (
	"fmt"
	"strconv"
	"strings"
)

type kind string

const (
	kuhn      kind = "kuhn"
	community kind = "community-split"
	stud      kind = "exposed-stud"
	draw      kind = "private-draw"
)

type node struct {
	player   int
	info     string
	actions  []string
	children []*node
	utility  float64
}

func leaf(v float64) *node { return &node{player: -2, utility: v} }

func chance(children []*node) *node { return &node{player: -1, children: children} }

func decision(i int, k string, actions []string, children ...*node) *node {
	return &node{player: i, info: fmt.Sprintf("%d:%s", i, k), actions: actions, children: children}
}

type slice struct {
	a, b, board, show int
	drew              bool
	original          int
	format            kind
}

func sign(x int) float64 {
	if x < 0 {
		return -1
	}
	if x > 0 {
		return 1
	}
	return 0
}

func (s slice) outcome() float64 {
	hi := sign(s.a - s.b)
	switch s.format {
	case community:
		low := sign((s.b+s.board)%5 - (s.a+s.board)%5)
		hi = sign((s.a*2+s.board)%5 - (s.b*2+s.board)%5)
		return (hi + low) / 2
	case stud:
		return sign(s.a*2 - s.b - s.show)
	default:
		return hi
	}
}

func (s slice) information(player int, path string) string {
	private := s.a
	if player == 1 {
		private = s.b
	}
	key := strconv.Itoa(private) + "/" + path
	switch s.format {
	case community:
		key += fmt.Sprintf("/board=%d", s.board)
	case stud:
		key += fmt.Sprintf("/up=%d", s.show)
	case draw:
		key += fmt.Sprintf("/draw=%t", s.drew)
		if player == 0 {
			key += fmt.Sprintf("/old=%d", s.original)
		}
	}
	return key
}

func (s slice) bets() *node {
	utility := s.outcome()
	response := func(player int, history string) *node {
		fold := float64(1 - 2*(1-player))
		return decision(player, s.information(player, history), []string{"fold", "call"}, leaf(fold), leaf(utility*2))
	}
	afterCheck := decision(1, s.information(1, "x"), []string{"check", "bet"}, leaf(utility), response(0, "xb"))
	return decision(0, s.information(0, ""), []string{"check", "bet"}, afterCheck, response(1, "b"))
}

func build(format kind) (*node, error) {
	if format != kuhn && format != community && format != stud && format != draw {
		return nil, fmt.Errorf("unknown small game %q", format)
	}
	size := 3
	if format != kuhn {
		size = 5
	}
	var deals []*node
	for a := range size {
		for b := range size {
			if a == b {
				continue
			}
			s := slice{a: a, b: b, original: a, format: format}
			switch format {
			case kuhn:
				deals = append(deals, s.bets())
			case community, stud:
				for c := range size {
					if c == a || c == b {
						continue
					}
					s.board, s.show = c, c
					deals = append(deals, s.bets())
				}
			case draw:
				var replacement []*node
				for c := range size {
					if c == a || c == b {
						continue
					}
					next := s
					next.a, next.drew = c, true
					replacement = append(replacement, next.bets())
				}
				deals = append(deals, decision(0, fmt.Sprintf("%d/initial-draw", a),
					[]string{"stand", "draw"}, s.bets(), chance(replacement)))
			}
		}
	}
	return chance(deals), nil
}

type site struct {
	n     *node
	depth int
	reach float64
}

type infoset struct {
	player                       int
	actions, recall              []string
	visits                       []site
	height                       int
	regret, cumulative, strategy []float64
}

func inspect(root *node) (map[string]*infoset, error) {
	sets := map[string]*infoset{}
	var walk func(*node, [2][]string, int) error
	walk = func(n *node, history [2][]string, depth int) error {
		if n.player >= 0 {
			set := sets[n.info]
			own := history[n.player]
			if set == nil {
				set = &infoset{player: n.player, actions: n.actions, recall: append([]string{}, own...), height: len(own),
					regret: make([]float64, len(n.actions)), cumulative: make([]float64, len(n.actions)),
					strategy: make([]float64, len(n.actions))}
				sets[n.info] = set
			} else if strings.Join(set.recall, "|") != strings.Join(own, "|") ||
				strings.Join(set.actions, "|") != strings.Join(n.actions, "|") || set.player != n.player {
				return fmt.Errorf("perfect recall or action identity violation at %s", n.info)
			}
		}
		for i, child := range n.children {
			next := history
			if n.player >= 0 {
				next[n.player] = append(append([]string{}, history[n.player]...), n.info+"="+n.actions[i])
			}
			if err := walk(child, next, depth+1); err != nil {
				return err
			}
		}
		return nil
	}
	return sets, walk(root, [2][]string{}, 0)
}
