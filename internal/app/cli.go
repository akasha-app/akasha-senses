package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"

	"github.com/akasha-app/akasha-senses/internal/config"
	"github.com/akasha-app/akasha-senses/internal/feed"
	"github.com/akasha-app/akasha-senses/internal/storage"
	"github.com/akasha-app/akasha-senses/skills"
)

var Version = "0.0.0-dev"

// Errors are reported as codes so that a failure never echoes source content.
var (
	ErrUsage            = errors.New("usage")
	ErrInvalidDataRoot  = errors.New("invalid_data_root")
	ErrMissingConfig    = errors.New("missing_config")
	ErrInvalidConfig    = errors.New("invalid_config")
	ErrStoreUnavailable = errors.New("store_unavailable")
	ErrSkillConflict    = errors.New("skill_conflict")
)

func Run(args []string, stdout io.Writer) error {
	if len(args) == 1 && args[0] == "--version" {
		_, err := io.WriteString(stdout, "akasha-senses "+Version+"\n")
		return err
	}
	if len(args) == 0 {
		return ErrUsage
	}
	switch args[0] {
	case "changes":
		return changes(args[1:], stdout)
	case "ack":
		return ack(args[1:], stdout)
	case "sync":
		return withEngine(args[1:], nil, none, func(e *feed.Engine, _ []string) (any, error) {
			results, err := e.Sync()
			return map[string]any{"sources": results}, err
		}, stdout)
	case "status":
		return withEngine(args[1:], nil, none, func(e *feed.Engine, _ []string) (any, error) {
			return e.Status()
		}, stdout)
	case "install":
		return install(args[1:], stdout)
	}
	return ErrUsage
}

func changes(args []string, stdout io.Writer) error {
	var consumer string
	var limit int
	var noSync bool
	define := func(flags *flag.FlagSet) {
		flags.StringVar(&consumer, "consumer", "default", "")
		flags.IntVar(&limit, "limit", 100, "")
		flags.BoolVar(&noSync, "no-sync", false, "")
	}
	return withEngine(args, define, func(rest []string) bool { return len(rest) == 0 && limit >= 1 }, func(e *feed.Engine, rest []string) (any, error) {
		var results []feed.SourceResult
		if !noSync {
			var err error
			if results, err = e.Sync(); err != nil {
				return nil, err
			}
		}
		page, err := e.Changes(consumer, limit)
		if err != nil {
			return nil, err
		}
		for _, r := range results {
			if r.Error != "" {
				page.Errors = append(page.Errors, feed.SourceError{Source: r.Source, Error: r.Error})
			}
		}
		return page, nil
	}, stdout)
}

func ack(args []string, stdout io.Writer) error {
	var consumer string
	define := func(flags *flag.FlagSet) { flags.StringVar(&consumer, "consumer", "default", "") }
	return withEngine(args, define, func(rest []string) bool {
		if len(rest) != 1 {
			return false
		}
		_, err := strconv.ParseInt(rest[0], 10, 64)
		return err == nil
	}, func(e *feed.Engine, rest []string) (any, error) {
		seq, _ := strconv.ParseInt(rest[0], 10, 64)
		acked, err := e.Ack(consumer, seq)
		if err != nil {
			return nil, err
		}
		return map[string]any{"consumer": consumer, "acked": acked}, nil
	}, stdout)
}

func withEngine(args []string, define func(*flag.FlagSet), valid func([]string) bool, run func(*feed.Engine, []string) (any, error), stdout io.Writer) error {
	flags := flag.NewFlagSet("akasha-senses", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	configPath := flags.String("config", "", "")
	if define != nil {
		define(flags)
	}
	if err := flags.Parse(args); err != nil || !valid(flags.Args()) {
		return ErrUsage
	}
	root, err := dataRoot()
	if err != nil {
		return err
	}
	if *configPath == "" {
		*configPath = filepath.Join(root, "senses", "sources.json")
	}
	data, err := os.ReadFile(*configPath)
	if errors.Is(err, fs.ErrNotExist) {
		return ErrMissingConfig
	} else if err != nil {
		return ErrInvalidConfig
	}
	c, err := config.Parse(data)
	if err != nil {
		return ErrInvalidConfig
	}
	store, err := storage.Open(root)
	if err != nil {
		return ErrStoreUnavailable
	}
	defer store.Close()
	result, err := run(&feed.Engine{Store: store, Config: c}, flags.Args())
	if err != nil {
		return err
	}
	return writeJSON(stdout, result)
}

func dataRoot() (string, error) {
	root, set := os.LookupEnv("AKASHA_DATA")
	if !set {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", ErrInvalidDataRoot
		}
		return filepath.Join(home, ".local", "share", "akasha"), nil
	}
	if !filepath.IsAbs(root) {
		return "", ErrInvalidDataRoot
	}
	return root, nil
}

func install(args []string, stdout io.Writer) error {
	if len(args) != 2 || args[0] != "skills" {
		return ErrUsage
	}
	var installed []string
	err := fs.WalkDir(skills.Files, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := skills.Files.ReadFile(path)
		if err != nil {
			return err
		}
		target := filepath.Join(args[1], filepath.FromSlash(path))
		existing, err := os.ReadFile(target)
		if err == nil {
			if !bytes.Equal(existing, data) {
				return ErrSkillConflict
			}
			return nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return ErrSkillConflict
		}
		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			return err
		}
		if err := os.WriteFile(target, data, 0644); err != nil {
			return err
		}
		installed = append(installed, target)
		return nil
	})
	if err != nil {
		return err
	}
	if installed == nil {
		installed = []string{}
	}
	return writeJSON(stdout, map[string]any{"installed": installed})
}

func writeJSON(w io.Writer, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = w.Write(append(data, '\n'))
	return err
}

// Code names a failure for stderr. Unexpected failures are not described,
// because their messages could carry paths or content.
func Code(err error) string {
	for _, known := range []error{ErrUsage, ErrInvalidDataRoot, ErrMissingConfig, ErrInvalidConfig, ErrStoreUnavailable, ErrSkillConflict, feed.ErrInvalidConsumer, feed.ErrUnknownSequence} {
		if errors.Is(err, known) {
			return known.Error()
		}
	}
	return "failed"
}

func none(rest []string) bool { return len(rest) == 0 }
