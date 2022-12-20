package workbench

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"riverglass/internal/artifact"
	"riverglass/poker"
)

func Handler(store *TableStore, site http.Handler) http.Handler {
	mux := http.NewServeMux()
	slots := make(chan struct{}, 4)
	mux.HandleFunc("GET /api/registry", func(w http.ResponseWriter, r *http.Request) {
		reply(w, 200, map[string]any{"profiles": poker.Profiles(), "rotations": poker.Rotations()})
	})
	mux.HandleFunc("POST /api/rooms", func(w http.ResponseWriter, r *http.Request) {
		var input Create
		if !body(w, r, &input) {
			return
		}
		state, err := store.create(input)
		answer(w, state, err)
	})
	mux.HandleFunc("GET /api/rooms/{id}", func(w http.ResponseWriter, r *http.Request) {
		store.mu.Lock()
		defer store.mu.Unlock()
		room, seat, err := store.authorized(r.PathValue("id"), authorization(r))
		if err != nil {
			reply(w, 404, map[string]string{"error": err.Error()})
			return
		}
		reply(w, 200, store.state(room, seat))
	})
	mux.HandleFunc("POST /api/rooms/{id}", func(w http.ResponseWriter, r *http.Request) {
		var input Mutation
		if !body(w, r, &input) {
			return
		}
		store.mu.Lock()
		defer store.mu.Unlock()
		room, seat, err := store.authorized(r.PathValue("id"), authorization(r))
		if err != nil {
			reply(w, 404, map[string]string{"error": err.Error()})
			return
		}
		state, err := store.mutate(room, seat, input)
		answer(w, state, err)
	})
	mux.HandleFunc("GET /api/rooms/{id}/history/{hand}", func(w http.ResponseWriter, r *http.Request) {
		store.mu.Lock()
		defer store.mu.Unlock()
		room, seat, err := store.authorized(r.PathValue("id"), authorization(r))
		if err != nil {
			reply(w, 404, map[string]string{"error": err.Error()})
			return
		}
		index, err := strconv.Atoi(r.PathValue("hand"))
		if err != nil || index < 0 || index > room.Number {
			answer(w, nil, fmt.Errorf("history hand is unavailable"))
			return
		}
		var record poker.Replay
		if index == room.Number {
			var complete bool
			record, complete = room.hand.Replay()
			if !complete {
				answer(w, nil, fmt.Errorf("live hand has no completed export"))
				return
			}
		} else {
			record = room.History[index]
		}
		prefix := len(record.Decisions)
		if param := r.URL.Query().Get("prefix"); param != "" {
			prefix, err = strconv.Atoi(param)
			if err != nil {
				answer(w, nil, fmt.Errorf("invalid history prefix"))
				return
			}
		}
		h, err := poker.Reconstruct(record, prefix)
		if err != nil {
			answer(w, nil, err)
			return
		}
		reply(w, 200, map[string]any{"view": h.Observe(seat), "steps": len(record.Decisions), "prefix": prefix})
	})
	mux.HandleFunc("POST /api/rooms/{id}/ev", func(w http.ResponseWriter, r *http.Request) {
		var input poker.EVOptions
		if !body(w, r, &input) {
			return
		}
		hand, viewer, err := func() (*poker.Hand, int, error) {
			store.mu.Lock()
			defer store.mu.Unlock()
			room, seat, err := store.authorized(r.PathValue("id"), authorization(r))
			if err != nil {
				return nil, -1, err
			}
			if room.Conf.Mode == "editor" {
				seat = room.hand.Observe(-1).Actor
			}
			return room.hand.SnapshotAnalysis(), seat, nil
		}()
		if err != nil {
			answer(w, nil, err)
			return
		}
		if !reserve(w, slots) {
			return
		}
		defer func() { <-slots }()
		ctx, cancel := context.WithTimeout(r.Context(), 7*time.Second)
		defer cancel()
		result, err := hand.ActionEV(ctx, viewer, input)
		answer(w, result, err)
	})
	mux.HandleFunc("POST /api/replay/ev", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Replay  poker.Replay    `json:"replay"`
			Prefix  int             `json:"prefix"`
			Options poker.EVOptions `json:"options"`
		}
		if !body(w, r, &input) || !reserve(w, slots) {
			return
		}
		defer func() { <-slots }()
		ctx, cancel := context.WithTimeout(r.Context(), 7*time.Second)
		defer cancel()
		hand, err := poker.Reconstruct(input.Replay, input.Prefix)
		if err != nil {
			answer(w, nil, err)
			return
		}
		result, err := hand.ActionEV(ctx, hand.Observe(-1).Actor, input.Options)
		answer(w, result, err)
	})
	mux.HandleFunc("POST /api/equity", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Scenario poker.Scenario      `json:"scenario"`
			Options  poker.EquityOptions `json:"options"`
		}
		if !body(w, r, &input) || !reserve(w, slots) {
			return
		}
		defer func() { <-slots }()
		ctx, cancel := context.WithTimeout(r.Context(), 7*time.Second)
		defer cancel()
		result, err := poker.Equity(ctx, input.Scenario, input.Options)
		answer(w, result, err)
	})
	mux.HandleFunc("POST /api/replay", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Replay poker.Replay  `json:"replay"`
			Prefix int           `json:"prefix"`
			Branch *poker.Action `json:"branch,omitempty"`
		}
		if !body(w, r, &input) {
			return
		}
		h, err := poker.Reconstruct(input.Replay, input.Prefix)
		if err != nil {
			answer(w, nil, err)
			return
		}
		v := h.Observe(-1)
		if input.Branch != nil {
			if err := h.Apply(v.Actor, *input.Branch); err != nil {
				answer(w, nil, err)
				return
			}
		}
		reply(w, 200, map[string]any{"view": h.Observe(h.Observe(-1).Actor), "replay": h.EditRecord()})
	})
	mux.Handle("GET /", site)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self'; script-src 'self'; base-uri 'none'; frame-ancestors 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Cache-Control", "no-store")
		}
		mux.ServeHTTP(w, r)
	})
}

func authorization(r *http.Request) string {
	return strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
}

func body(w http.ResponseWriter, r *http.Request, target any) bool {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		reply(w, http.StatusUnsupportedMediaType, map[string]string{"error": "expected an application/json request"})
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := artifact.Decode(r.Body, target); err != nil {
		reply(w, 400, map[string]string{"error": "invalid JSON or input limit"})
		return false
	}
	return true
}

func reserve(w http.ResponseWriter, slots chan struct{}) bool {
	select {
	case slots <- struct{}{}:
		return true
	default:
		reply(w, 429, map[string]string{"error": "analysis capacity reached; retry shortly"})
		return false
	}
}

func answer(w http.ResponseWriter, value any, err error) {
	if err != nil {
		status := http.StatusUnprocessableEntity
		switch {
		case errors.Is(err, context.DeadlineExceeded):
			status = http.StatusGatewayTimeout
		case errors.Is(err, context.Canceled):
			status = http.StatusRequestTimeout
		}
		reply(w, status, map[string]string{"error": err.Error()})
		return
	}
	reply(w, 200, value)
}

func reply(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
