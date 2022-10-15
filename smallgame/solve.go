package smallgame

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"
)

type Result struct {
	Game            string                   `json:"game"`
	Iterations      int                      `json:"iterations"`
	InformationSets int                      `json:"informationSets"`
	AverageValue    float64                  `json:"averageValueToSeatOne"`
	BestResponse    [2]float64               `json:"bestResponseValues"`
	NashConv        float64                  `json:"nashConv"`
	Strategy        []InformationSetStrategy `json:"strategy"`
}

type InformationSetStrategy struct {
	Key           string    `json:"key"`
	Player        int       `json:"player"`
	Actions       []string  `json:"actions"`
	Probabilities []float64 `json:"probabilities"`
}

func exportStrategy(sets map[string]*infoset) []InformationSetStrategy {
	out := make([]InformationSetStrategy, 0, len(sets))
	for key, info := range sets {
		out = append(out, InformationSetStrategy{key, info.player, slices.Clone(info.actions), slices.Clone(info.strategy)})
	}
	slices.SortFunc(out, func(a, b InformationSetStrategy) int { return strings.Compare(a.Key, b.Key) })
	return out
}

func traverse(n *node, sets map[string]*infoset, reach [2]float64, chance float64) float64 {
	if n.player == -2 {
		return n.utility
	}
	if n.player == -1 {
		value := 0.0
		p := 1 / float64(len(n.children))
		for _, c := range n.children {
			value += p * traverse(c, sets, reach, chance*p)
		}
		return value
	}
	set := sets[n.info]
	var values [4]float64
	var total float64
	for i, c := range n.children {
		next := reach
		next[n.player] *= set.strategy[i]
		values[i] = traverse(c, sets, next, chance)
		total += set.strategy[i] * values[i]
	}
	sign := float64(1 - 2*n.player)
	for i := range n.children {
		set.regret[i] += sign * chance * reach[1-n.player] * (values[i] - total)
		set.cumulative[i] += chance * reach[n.player] * set.strategy[i]
	}
	return total
}

func normalize(dst, src []float64) {
	mass := 0.0
	for i, v := range src {
		dst[i] = max(0, v)
		mass += dst[i]
	}
	for i := range dst {
		if mass > 0 {
			dst[i] /= mass
		} else {
			dst[i] = 1 / float64(len(dst))
		}
	}
}

func Solve(ctx context.Context, iterations int) ([]Result, error) {
	if iterations < 1 || iterations > 200000 {
		return nil, fmt.Errorf("iterations must be 1–200000")
	}
	var result []Result
	for _, g := range []kind{kuhn, community, stud, draw} {
		root, err := build(g)
		if err != nil {
			return nil, err
		}
		sets, err := inspect(root)
		if err != nil {
			return nil, err
		}
		for i := range iterations {
			if i%100 == 0 {
				if err := ctx.Err(); err != nil {
					return nil, err
				}
			}
			for _, set := range sets {
				normalize(set.strategy, set.regret)
			}
			traverse(root, sets, [2]float64{1, 1}, 1)
		}
		for _, set := range sets {
			normalize(set.strategy, set.cumulative)
		}
		res := Result{Game: string(g), Iterations: iterations, InformationSets: len(sets),
			AverageValue: expected(root, sets, -1, nil), Strategy: exportStrategy(sets)}
		for i := range 2 {
			res.BestResponse[i] = bestRespond(root, sets, i)
		}
		res.NashConv = res.BestResponse[0] + res.BestResponse[1]
		if math.IsNaN(res.NashConv) || res.NashConv < -1e-9 {
			return nil, fmt.Errorf("invalid best response for %s", g)
		}
		result = append(result, res)
	}
	return result, nil
}

func expected(n *node, sets map[string]*infoset, player int, response map[string]int) float64 {
	if n.player == -2 {
		return n.utility
	}
	if n.player == player && player >= 0 {
		return expected(n.children[response[n.info]], sets, player, response)
	}
	value := 0.0
	for i, c := range n.children {
		probability := 1 / float64(len(n.children))
		if n.player >= 0 {
			probability = sets[n.info].strategy[i]
		}
		value += probability * expected(c, sets, player, response)
	}
	return value
}

func bestRespond(root *node, sets map[string]*infoset, player int) float64 {
	sites := make(map[string][]site)
	var gather func(*node, float64)
	gather = func(n *node, prior float64) {
		if n.player == -2 {
			return
		}
		if n.player == player {
			sites[n.info] = append(sites[n.info], site{n, sets[n.info].height, prior})
		}
		for i, c := range n.children {
			probability := prior
			if n.player == -1 {
				probability /= float64(len(n.children))
			} else if n.player != player {
				probability *= sets[n.info].strategy[i]
			}
			gather(c, probability)
		}
	}
	gather(root, 1)
	var order []string
	for key := range sites {
		order = append(order, key)
	}
	slices.SortFunc(order, func(a, b string) int {
		return sites[b][0].depth - sites[a][0].depth
	})
	actions := map[string]int{}
	sign := float64(1 - 2*player)
	for _, key := range order {
		high := math.Inf(-1)
		for i := range sets[key].actions {
			score := 0.0
			for _, s := range sites[key] {
				score += sign * s.reach * expected(s.n.children[i], sets, player, actions)
			}
			if score > high {
				high, actions[key] = score, i
			}
		}
	}
	return sign * expected(root, sets, player, actions)
}
