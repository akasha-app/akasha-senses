package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func main() {
	if err := cli(os.Args[1:]); err != nil {
		json.NewEncoder(os.Stderr).Encode(map[string]string{"error": err.Error()})
		os.Exit(1)
	}
}
func cli(args []string) error {
	if len(args) == 0 {
		return errors.New("usage: akasha-senses <collect|screen|rescreen|deliver|retry|run|read|inbox|status> --config FILE")
	}
	command := args[0]
	if !map[string]bool{"collect": true, "screen": true, "rescreen": true, "deliver": true, "retry": true, "run": true, "read": true, "inbox": true, "status": true}[command] {
		return errors.New("unknown command")
	}
	var configPath, source, cursor, selection string
	limit := 100
	seen := map[string]bool{}
	for i := 1; i < len(args); i += 2 {
		if i+1 >= len(args) || !strings.HasPrefix(args[i], "--") {
			return errors.New("expected --option value")
		}
		switch args[i] {
		case "--config":
			configPath = args[i+1]
		case "--source":
			source = args[i+1]
		case "--cursor":
			cursor = args[i+1]
		case "--selection":
			selection = args[i+1]
		case "--limit":
			var err error
			limit, err = strconv.Atoi(args[i+1])
			if err != nil {
				return errors.New("invalid limit")
			}
		default:
			return errors.New("unknown option")
		}
		if seen[args[i]] {
			return errors.New("duplicate option")
		}
		seen[args[i]] = true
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
	if source != "" && (cursor != "" || seen["--limit"]) {
		return errors.New("source lookup cannot page")
	}
	if command != "read" && (seen["--cursor"] || seen["--limit"] || seen["--source"]) {
		return errors.New("read option used on another command")
	}
	if (command == "retry") != (selection != "") {
		return errors.New("retry requires --selection; other commands reject it")
	}
	var a *App
	if command == "read" || command == "status" || command == "inbox" {
		a, err = OpenReader(root, c)
	} else {
		a, err = Open(root, c)
	}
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
	case "rescreen":
		return a.Rescreen()
	case "retry":
		return a.RetrySelection(selection)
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
		if source != "" {
			evidence, err := a.Resolve(source)
			if err != nil {
				return err
			}
			return emit(evidence)
		}
		page, err := a.ReadPage(cursor, limit)
		if err != nil {
			return err
		}
		return emit(page)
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
			} else if s.Held != "" || len(a.Read("senses:"+s.ID)) == 0 {
				held++
			} else {
				pending++
			}
		}
		return emit(a.status(pending, delivered, held))
	default:
		return errors.New("unknown command")
	}
}
