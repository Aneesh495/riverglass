package workbench

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"riverglass/poker"
)

func exchange(t *testing.T, h http.Handler, method, path, token string, body any, status int, result any) {
	t.Helper()
	var raw []byte
	if body != nil {
		raw, _ = json.Marshal(body)
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != status {
		t.Fatalf("%s %s returned %d want %d: %s", method, path, rec.Code, status, rec.Body.String())
	}
	if result != nil {
		if err := json.Unmarshal(rec.Body.Bytes(), result); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRoomRecoveryPrivacyAndConcurrentVersion(t *testing.T) {
	dir := t.TempDir()
	store, err := NewTableStore(nil, dir)
	if err != nil {
		t.Fatal(err)
	}
	site := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("site")) })
	handler := Handler(store, site)
	var created RoomState
	exchange(t, handler, "POST", "/api/rooms", "", Create{Game: "holdem-nl", Seats: 2, Humans: 2, Stack: 60, Mode: "play"}, 200, &created)
	if len(created.Invites) != 2 || created.Editor != nil || len(created.View.Seats[1].Hole) != 0 {
		t.Fatal("invalid room credentials or hidden projection")
	}
	host, guest := created.Invites[0].Token, created.Invites[1].Token
	url := "/api/rooms/" + created.ID
	exchange(t, handler, "GET", url, "", nil, 404, nil)
	exchange(t, handler, "GET", url, strings.Repeat("a", 48), nil, 404, nil)
	var joined RoomState
	exchange(t, handler, "GET", url, guest, nil, 200, &joined)
	if joined.View.Viewer != 1 || len(joined.View.Seats[0].Hole) > 0 || len(joined.Invites) > 0 {
		t.Fatal("join did not isolate guest credential")
	}
	exchange(t, handler, "POST", url, guest, Mutation{joined.Version, "act", poker.Action{Move: poker.Call}}, 422, nil)
	var current RoomState
	exchange(t, handler, "POST", url, host, Mutation{created.Version, "pause", poker.Action{}}, 200, &current)
	exchange(t, handler, "POST", url, host, Mutation{created.Version, "resume", poker.Action{}}, 422, nil)
	restarted, err := NewTableStore(nil, dir)
	if err != nil {
		t.Fatal(err)
	}
	handler = Handler(restarted, site)
	var resumed RoomState
	exchange(t, handler, "GET", url, host, nil, 200, &resumed)
	if resumed.Version != current.Version || !resumed.Paused {
		t.Fatal("on-disk state did not survive restart")
	}
	exchange(t, handler, "POST", url, host, Mutation{resumed.Version, "resume", poker.Action{}}, 200, &current)
	exchange(t, handler, "POST", url, host, Mutation{current.Version, "act", poker.Action{Move: poker.Fold}}, 200, &current)
	exchange(t, handler, "GET", url+"/history/0?prefix=0", guest, nil, 200, nil)
	if current.View.Phase != poker.Complete || current.Editor != nil {
		t.Fatal("completed room leaked a reconstruction record")
	}
	exchange(t, handler, "POST", url, host, Mutation{current.Version, "next", poker.Action{}}, 200, &current)
	if current.HandNumber != 1 || current.View.Button != 1 || len(current.History) != 1 {
		t.Fatal("table lifecycle did not advance")
	}
}

func TestEditorAndAnalysisRequests(t *testing.T) {
	store, err := NewTableStore(nil, "")
	if err != nil {
		t.Fatal(err)
	}
	handler := Handler(store, http.NotFoundHandler())
	var created RoomState
	exchange(t, handler, "POST", "/api/rooms", "", Create{Game: "courchevel-hilo-pl", Seats: 3, Humans: 1, Stack: 60, Mode: "editor", Seed: 11}, 200, &created)
	if created.Editor == nil || len(created.View.Board) != 1 {
		t.Fatal("editor missing replay or Courchevel card")
	}
	url := "/api/rooms/" + created.ID
	var ev poker.EVResult
	exchange(t, handler, "POST", url+"/ev", created.Invites[0].Token,
		poker.EVOptions{Samples: 32, Seed: 54, Style: poker.ForcedRunout}, 200, &ev)
	if len(ev.Actions) < 2 {
		t.Fatal("expected paired legal action returns")
	}
	exchange(t, handler, "POST", "/api/replay", "", map[string]any{"replay": created.Editor, "prefix": 500}, 422, nil)
	exchange(t, handler, "POST", "/api/replay", "", map[string]any{"replay": created.Editor, "prefix": 0, "branch": poker.Action{Move: poker.Call}}, 200, nil)
	exchange(t, handler, "POST", "/api/equity", "", map[string]any{"typo": 1}, 400, nil)
}

func TestEditorUsesPinnedDealOnlyWhenAuthorized(t *testing.T) {
	store, err := NewTableStore(nil, "")
	if err != nil {
		t.Fatal(err)
	}
	handler := Handler(store, http.NotFoundHandler())
	input := Create{Game: "holdem-nl", Seats: 2, Humans: 1, Stack: 60, Mode: "play"}
	for _, text := range []string{"As", "Ks", "Ad", "Kd"} {
		card, err := poker.ParseCard(text)
		if err != nil {
			t.Fatal(err)
		}
		input.DeckPrefix = append(input.DeckPrefix, card)
	}
	exchange(t, handler, "POST", "/api/rooms", "", input, 422, nil)
	input.Mode = "editor"
	var room RoomState
	exchange(t, handler, "POST", "/api/rooms", "", input, 200, &room)
	if room.Editor == nil || room.View.Actor != 0 ||
		room.View.Seats[0].Hole[0].String() != "Ks" || room.View.Seats[0].Hole[1].String() != "Kd" {
		t.Fatal("editor did not preserve the specified deal")
	}
	input.DeckPrefix[2] = input.DeckPrefix[0]
	exchange(t, handler, "POST", "/api/rooms", "", input, 422, nil)
}

func TestReplayActionEVAndPayoutUsesTheSelectedPrefix(t *testing.T) {
	store, err := NewTableStore(nil, "")
	if err != nil {
		t.Fatal(err)
	}
	handler := Handler(store, http.NotFoundHandler())
	rec := poker.Replay{
		Revision:  "riverglass-replay-v1",
		Setup:     poker.Setup{Profile: "holdem-nl", Stacks: []poker.Chips{30, 30}, Stakes: poker.StandardStakes},
		Seed:      37,
		Decisions: []poker.Decision{{Seat: 0, Action: poker.Action{Move: poker.Fold}}},
	}
	rec.Setup.Stakes.Ante = 0
	request := map[string]any{
		"replay": rec, "prefix": 0,
		"options": poker.EVOptions{Samples: 32, Seed: 42, Style: poker.ForcedRunout, Prizes: []float64{100, 50}},
	}
	var result poker.EVResult
	exchange(t, handler, "POST", "/api/replay/ev", "", request, 200, &result)
	if result.PayoutRule == "" || len(result.Actions) < 2 || result.Actions[0].Payout == nil {
		t.Fatalf("missing action or payout returned from the selected prefix: %+v", result)
	}
	request["prefix"] = 1
	exchange(t, handler, "POST", "/api/replay/ev", "", request, 422, nil)
}

func TestAnalysisDeadlineAndRetry(t *testing.T) {
	store, err := NewTableStore(nil, "")
	if err != nil {
		t.Fatal(err)
	}
	handler := Handler(store, http.NotFoundHandler())
	raw := []byte(`{"scenario":{"profile":"holdem-nl","board":["2c","4h","6s","8c","Td"],"seats":[{"range":[{"cards":["As","Ah"],"weight":1}]},{"range":[{"cards":["Ks","Kh"],"weight":1}]}]},"options":{"budget":100,"seed":"3"}}`)
	expired, cancel := context.WithDeadline(context.Background(), time.Unix(1, 0))
	defer cancel()
	req := httptest.NewRequestWithContext(expired, "POST", "/api/equity", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusGatewayTimeout || !strings.Contains(res.Body.String(), "deadline exceeded") {
		t.Fatalf("deadline returned %d: %s", res.Code, res.Body.String())
	}
	retry := httptest.NewRequest("POST", "/api/equity", bytes.NewReader(raw))
	retry.Header.Set("Content-Type", "application/json")
	res = httptest.NewRecorder()
	handler.ServeHTTP(res, retry)
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"deals":1`) {
		t.Fatalf("retry returned %d: %s", res.Code, res.Body.String())
	}
}
