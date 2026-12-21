package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strconv"

	"riverglass/internal/artifact"
	"riverglass/poker"
	"riverglass/smallgame"
)

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	if err := run(ctx, os.Args[1:]); err != nil && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, "riverglass:", err)
		os.Exit(1)
	}
}

const usage = "usage: riverglass variants|train|probe-model|arena|equity|replay|solve-small|demo|serve"

func run(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	switch args[0] {
	case "help", "-h", "--help":
		_, err := fmt.Fprintln(os.Stdout, usage)
		return err
	case "variants":
		return printJSON(struct {
			Profiles  []poker.Profile  `json:"profiles"`
			Rotations []poker.Rotation `json:"rotations"`
		}{poker.Profiles(), poker.Rotations()})
	case "train":
		return trainCommand(ctx, args[1:])
	case "probe-model":
		fs := flag.NewFlagSet("probe-model", flag.ContinueOnError)
		modelPath := fs.String("model", "build/model.json", "checkpoint file")
		casesPath := fs.String("in", "examples/policy-probes.json", "frozen probe cases")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		var model poker.Model
		if err := artifact.ReadJSON(*modelPath, &model); err != nil {
			return err
		}
		var cases []poker.ProbeCase
		if err := artifact.ReadJSON(*casesPath, &cases); err != nil {
			return err
		}
		result, err := poker.ProbePolicy(ctx, model, cases)
		if err != nil {
			return err
		}
		return printJSON(result)
	case "arena":
		fs := flag.NewFlagSet("arena", flag.ContinueOnError)
		pairs := fs.Int("pairs", 100, "mirrored pairs per profile")
		seed := fs.Uint64("seed", 9101, "evaluation deal seed")
		model := fs.String("model", "build/model.json", "checkpoint file")
		opponent := fs.String("opponent", string(poker.Standard), "baseline style")
		adapt := fs.Bool("adapt", false, "enable observation-history features")
		after := fs.String("after-opponent", "", "style after the matching-pair switch")
		switchPair := fs.Int("switch-pair", 0, "zero-based matching-pair index for a style switch")
		anchor := fs.Bool("anchor-only", false, "disable learned corrections for the v2 control")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		var m poker.Model
		if err := artifact.ReadJSON(*model, &m); err != nil {
			return err
		}
		enc := json.NewEncoder(os.Stdout)
		plan := poker.ArenaPlan{Pairs: *pairs, Seed: *seed, Opponent: poker.Style(*opponent), AnchorOnly: *anchor, AfterOpponent: poker.Style(*after), SwitchPair: *switchPair}
		return poker.Arena(ctx, m, plan, *adapt, func(row poker.ArenaRow) error { return enc.Encode(row) })
	case "equity":
		fs := flag.NewFlagSet("equity", flag.ContinueOnError)
		input := fs.String("in", "", "scenario JSON")
		samples := fs.Int("samples", 0, "zero enumerates exactly")
		budget := fs.Int("budget", 300000, "attempt cap")
		seed := fs.Uint64("seed", 531, "sampling seed")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if fs.NArg() != 0 {
			return fmt.Errorf("%s: unexpected argument %q", args[0], fs.Arg(0))
		}
		if *input == "" {
			return errors.New("equity requires --in <scenario JSON>")
		}
		var scenario poker.Scenario
		if err := artifact.ReadJSON(*input, &scenario); err != nil {
			return err
		}
		r, err := poker.Equity(ctx, scenario, poker.EquityOptions{Samples: *samples, Budget: *budget, Seed: *seed})
		if err != nil {
			return err
		}
		return printJSON(r)
	case "replay":
		fs := flag.NewFlagSet("replay", flag.ContinueOnError)
		input := fs.String("in", "", "privileged replay JSON")
		prefix := fs.String("prefix", "", "number of decisions, default all")
		viewer := fs.Int("seat", 0, "viewing seat, -1 for spectator")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if fs.NArg() != 0 {
			return fmt.Errorf("%s: unexpected argument %q", args[0], fs.Arg(0))
		}
		if *input == "" {
			return errors.New("replay requires --in <replay JSON>")
		}
		var replay poker.Replay
		if err := artifact.ReadJSON(*input, &replay); err != nil {
			return err
		}
		n := len(replay.Decisions)
		if *prefix != "" {
			parsed, err := strconv.Atoi(*prefix)
			if err != nil {
				return err
			}
			n = parsed
		}
		h, err := poker.Reconstruct(replay, n)
		if err != nil {
			return err
		}
		return printJSON(h.Observe(*viewer))
	case "solve-small":
		fs := flag.NewFlagSet("solve-small", flag.ContinueOnError)
		rounds := fs.Int("iterations", 25000, "regret-matching iterations per game")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		results, err := smallgame.Solve(ctx, *rounds)
		if err != nil {
			return err
		}
		return printJSON(results)
	case "serve":
		return serve(ctx, args[1:])
	case "demo":
		return demo(ctx, args[1:])
	default:
		return fmt.Errorf("unknown command %q", args[0])
	}
}

func printJSON(value any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(value)
}
