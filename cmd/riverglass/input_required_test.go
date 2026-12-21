package main

import (
	"context"
	"strings"
	"testing"
)

func TestEquityAndReplayRequireInputFile(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"equity"}, "equity requires --in"},
		{[]string{"replay"}, "replay requires --in"},
	} {
		err := run(context.Background(), tc.args)
		if err == nil {
			t.Fatalf("%v: expected an error", tc.args)
		}
		if !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%v: got %q, want it to mention %q", tc.args, err, tc.want)
		}
	}
}

func TestFileCommandsRejectIgnoredArguments(t *testing.T) {
	for _, tc := range []struct {
		command string
		path    string
	}{
		{"equity", "../../examples/weighted-holdem.json"},
		{"replay", "not-read.json"},
	} {
		err := run(context.Background(), []string{tc.command, "--in", tc.path, "stray"})
		if err == nil || !strings.Contains(err.Error(), "unexpected argument") {
			t.Fatalf("%s ignored a stray argument or attempted file I/O: %v", tc.command, err)
		}
	}
}

func TestEquityStillReadsScenarioFile(t *testing.T) {
	if err := run(context.Background(), []string{"equity", "--in", "../../examples/weighted-holdem.json"}); err != nil {
		t.Fatalf("equity with a valid scenario failed: %v", err)
	}
}
