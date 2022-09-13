package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"riverglass/internal/artifact"
	"riverglass/poker"
)

type trainingCheckpoint struct {
	Schema string      `json:"schema"`
	Engine string      `json:"engineSha256"`
	Model  poker.Model `json:"model"`
}

func trainCommand(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("train", flag.ContinueOnError)
	hands := fs.Int("hands", 800, "training hands per profile")
	seed := fs.Uint64("seed", 1301, "training seed")
	revision := fs.String("policy", poker.PolicyV1, "learning revision")
	out := fs.String("out", "build/model.json", "completed model file")
	progress := fs.String("progress", "", "atomic model progress file")
	resume := fs.Bool("resume", false, "resume an existing progress file")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *resume && *progress == "" {
		return fmt.Errorf("resume requires a progress file")
	}
	conf := poker.TrainConfig{Seed: *seed, Hands: *hands, Revision: *revision}
	if *progress != "" {
		resultPath, err := filepath.Abs(*out)
		if err != nil {
			return err
		}
		progressPath, err := filepath.Abs(*progress)
		if err != nil {
			return err
		}
		if resultPath == progressPath {
			return fmt.Errorf("model and progress must use different paths")
		}
		engine, err := engineDigest()
		if err != nil {
			return err
		}
		checkpoint := trainingCheckpoint{Schema: "riverglass-training-v1", Engine: engine}
		if *resume {
			if err := artifact.ReadJSON(*progress, &checkpoint); err != nil {
				return err
			}
			if checkpoint.Schema != "riverglass-training-v1" || checkpoint.Engine != engine {
				return fmt.Errorf("training progress belongs to a different engine")
			}
			conf.Resume = &checkpoint.Model
		} else if _, err := os.Lstat(*progress); err == nil {
			return fmt.Errorf("progress file exists; use --resume or a different path")
		} else if !os.IsNotExist(err) {
			return err
		}
		conf.Progress = func(model poker.Model) error {
			checkpoint.Model = model
			return artifact.WriteJSON(*progress, checkpoint)
		}
	}
	m, err := poker.Train(ctx, conf)
	if err != nil {
		return err
	}
	return artifact.WriteJSON(*out, m)
}

func engineDigest() (string, error) {
	path, err := os.Executable()
	if err != nil {
		return "", err
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
