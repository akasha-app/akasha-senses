package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	if err := cli(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func cli(args []string) error {
	if len(args) == 0 {
		return errors.New("usage: akasha-senses <collect|screen|deliver|run|read|inbox|status> --config FILE [--source REFERENCE]")
	}
	command := args[0]
	var configPath, source string
	for i := 1; i < len(args); i += 2 {
		if i+1 >= len(args) || !strings.HasPrefix(args[i], "--") {
			return errors.New("expected --option value")
		}
		switch args[i] {
		case "--config":
			configPath = args[i+1]
		case "--source":
			source = args[i+1]
		default:
			return errors.New("unknown option")
		}
	}
	if configPath == "" {
		return errors.New("--config is required")
	}
	b, err := os.ReadFile(configPath)
	if err != nil {
		return errors.New("cannot read configuration")
	}
	var c Config
	if err = strictJSON(b, &c); err != nil {
		return errors.New("invalid configuration")
	}
	root, ok := os.LookupEnv("AKASHA_DATA")
	if !ok {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		root = filepath.Join(home, ".local", "share", "akasha")
	}
	oldMask := syscallUmask()
	defer restoreUmask(oldMask)
	a, err := Open(root, c)
	if err != nil {
		return err
	}
	defer a.Close()
	a.ConfigPath = configPath
	emit := func(v any) error { return json.NewEncoder(os.Stdout).Encode(v) }
	switch command {
	case "collect":
		return a.Collect()
	case "screen":
		return a.Screen()
	case "deliver":
		return a.Deliver()
	case "run":
		var failures []error
		if err = a.Collect(); err != nil {
			failures = append(failures, err)
		}
		if err = a.Screen(); err != nil {
			failures = append(failures, err)
		}
		if err = a.Deliver(); err != nil {
			failures = append(failures, err)
		}
		return errors.Join(failures...)
	case "read":
		return emit(a.Read(source))
	case "inbox":
		var items []Selection
		for _, s := range a.State.Selections {
			if s.Receipt == nil && len(a.Read("senses:"+s.ID)) > 0 {
				items = append(items, s)
			}
		}
		return emit(items)
	case "status":
		pending, delivered, held := 0, 0, 0
		for _, s := range a.State.Selections {
			if s.Receipt != nil {
				delivered++
			} else if len(a.Read("senses:"+s.ID)) == 0 {
				held++
			} else {
				pending++
			}
		}
		return emit(map[string]any{"observations": len(a.State.Observations), "assessed": len(a.State.Assessments), "pending": pending, "delivered": delivered, "held": held, "gaps": a.State.Gaps})
	default:
		return errors.New("unknown command")
	}
}
