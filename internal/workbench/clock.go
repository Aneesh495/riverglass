package workbench

import (
	"context"
	"fmt"
	"slices"
	"time"

	"riverglass/poker"
)

type TurnClock struct {
	Seconds         int   `json:"seconds"`
	RemainingMillis int64 `json:"remainingMillis"`
}

type TurnTimeout struct {
	Seat   int        `json:"seat"`
	Action poker.Move `json:"action"`
}

func validTurnClock(c Create) bool {
	return c.TurnSeconds == 0 || c.Mode == "play" && c.TurnSeconds >= 5 && c.TurnSeconds <= 600
}

func (r *room) refreshClock(now int64) {
	r.DeadlineMillis, r.PausedMillis = 0, 0
	if r.Conf.TurnSeconds > 0 && !r.Paused && r.hand.Observe(-1).Actor >= 0 {
		r.DeadlineMillis = now + int64(r.Conf.TurnSeconds)*1000
	}
}

func (r *room) clock(now int64) *TurnClock {
	if r.DeadlineMillis == 0 && r.PausedMillis == 0 {
		return nil
	}
	remaining := r.PausedMillis
	if !r.Paused {
		remaining = max(0, r.DeadlineMillis-now)
	}
	return &TurnClock{r.Conf.TurnSeconds, remaining}
}

func (r *room) togglePause(now int64) {
	r.Paused = !r.Paused
	if r.Paused && r.DeadlineMillis != 0 {
		r.PausedMillis = max(1, r.DeadlineMillis-now)
		r.DeadlineMillis = 0
	} else if !r.Paused && r.PausedMillis > 0 {
		r.DeadlineMillis = now + r.PausedMillis
		r.PausedMillis = 0
	}
}

func (s *TableStore) commit(current, next *room) error {
	next.Version++
	if err := s.save(next); err != nil {
		return err
	}
	*current = *next
	return nil
}

// expire runs under the store lock, so exactly one timeout or player move can
// advance a decision. The timeout action uses legal moves and never picks a
// wager or discard using private card strength.
func (s *TableStore) expire(r *room, now int64) error {
	if r.DeadlineMillis == 0 || now < r.DeadlineMillis || r.Paused {
		return nil
	}
	actor := r.hand.Observe(-1).Actor
	if actor < 0 {
		return fmt.Errorf("completed table has an active decision clock")
	}
	v := r.hand.Observe(actor)
	var action poker.Action
	switch {
	case slices.Contains(v.Legal.Moves, poker.Check):
		action.Move = poker.Check
	case slices.Contains(v.Legal.Moves, poker.Fold):
		action.Move = poker.Fold
	case slices.Contains(v.Legal.Moves, poker.Discard):
		action.Move = poker.Discard
		for i := range v.Legal.MinDiscard {
			action.Indices = append(action.Indices, i)
		}
	default:
		return fmt.Errorf("no timeout action for seat %d", actor+1)
	}
	fork := *r
	fork.hand = r.hand.SnapshotAnalysis()
	if err := fork.hand.Apply(actor, action); err != nil {
		return err
	}
	if err := s.pump(&fork); err != nil {
		return err
	}
	fork.LastTimeout = &TurnTimeout{actor, action.Move}
	fork.refreshClock(s.now().UnixMilli())
	return s.commit(r, &fork)
}

func (s *TableStore) RunTurnClocks(ctx context.Context, onError func(error)) {
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.mu.Lock()
			now := s.now().UnixMilli()
			var failures []error
			for _, r := range s.rooms {
				if err := s.expire(r, now); err != nil {
					failures = append(failures, fmt.Errorf("turn clock for %s: %w", r.ID, err))
				}
			}
			s.mu.Unlock()
			for _, err := range failures {
				onError(err)
			}
		}
	}
}
