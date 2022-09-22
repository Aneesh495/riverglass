package poker

import "slices"

const (
	CallHeavy Style = "call-heavy"
	Polarized Style = "polarized"
)

func validOpponent(s Style) bool {
	switch s {
	case Standard, Pressure, Conservative, CallHeavy, Polarized:
		return true
	}
	return false
}

func heldOutAction(v View, style Style, coin float64) Action {
	if v.Phase == Drawing {
		indices := discardPlan(v)
		if style == CallHeavy && len(indices) > v.Legal.MinDiscard {
			indices = indices[:len(indices)-1]
		}
		return Action{Move: Discard, Indices: indices}
	}
	strength := viewStrength(v)
	legal := v.Legal
	price := float64(legal.Call) / float64(max(1, v.Pot+legal.Call))
	if style == CallHeavy {
		if slices.Contains(legal.Moves, Raise) && strength > .90 && coin < .18 {
			return Action{Move: Raise, To: legal.MinTo}
		}
		if slices.Contains(legal.Moves, Fold) && price > .32 && strength < .09 {
			return Action{Move: Fold}
		}
		return DefaultAction(v)
	}
	if slices.Contains(legal.Moves, Raise) && (strength > .77 || strength < .43 && price < .27 && coin < .24) {
		to := legal.MaxTo
		if v.Profile.Limit == NoLimit {
			to = max(legal.MinTo, min(legal.MaxTo, v.Seats[v.Viewer].Round+legal.Call+v.Pot))
		}
		return Action{Move: Raise, To: to}
	}
	if slices.Contains(legal.Moves, Fold) && strength < .16+.52*price {
		return Action{Move: Fold}
	}
	return DefaultAction(v)
}
