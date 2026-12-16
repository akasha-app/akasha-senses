package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/akasha-app/akasha-senses/internal/config"
	"github.com/akasha-app/akasha-senses/internal/runner"
)

var Version = "0.0.0-dev"

func Run(args []string) error {
	if len(args) == 1 && (args[0] == "version" || args[0] == "--version") {
		_, err := fmt.Fprintln(os.Stdout, "akasha-senses "+Version)
		return err
	}
	if len(args) == 0 {
		return errors.New("usage: akasha-senses <collect|normalize|screen|rescreen|export|ingest|run|plan|status|read> --config FILE")
	}
	command := args[0]
	allowed := map[string]bool{"retry": true, "collect": true, "normalize": true, "screen": true, "rescreen": true, "export": true, "ingest": true, "run": true, "plan": true, "status": true, "read": true}
	if !allowed[command] {
		return errors.New("unknown command")
	}
	options := map[string]string{}
	for i := 1; i < len(args); i += 2 {
		if i+1 >= len(args) || !strings.HasPrefix(args[i], "--") {
			return errors.New("expected --option value")
		}
		if _, ok := options[args[i]]; ok {
			return errors.New("duplicate option")
		}
		if args[i] != "--publication" && args[i] != "--config" && args[i] != "--source" && args[i] != "--limit" && args[i] != "--cursor" && args[i] != "--kind" {
			return errors.New("unknown option")
		}
		options[args[i]] = args[i+1]
	}
	if options["--config"] == "" {
		return errors.New("--config is required")
	}
	if command == "retry" && options["--publication"] == "" || command != "retry" && options["--publication"] != "" {
		return errors.New("--publication is required only for retry")
	}
	if command != "read" && (options["--source"] != "" || options["--limit"] != "" || options["--cursor"] != "" || options["--kind"] != "") {
		return errors.New("read option on another command")
	}
	c, err := config.Load(options["--config"])
	if err != nil {
		return err
	}
	root, ok := os.LookupEnv("AKASHA_DATA")
	if !ok {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		root = filepath.Join(home, ".local", "share", "akasha")
	}
	r, err := runner.Open(root, c, nil)
	if err != nil {
		return err
	}
	defer r.Close()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	emit := func(value any) error { return json.NewEncoder(os.Stdout).Encode(value) }
	switch command {
	case "retry":
		err = r.Retry(options["--publication"])
	case "status":
		value, err := r.Status()
		if err != nil {
			return err
		}
		return emit(value)
	case "plan":
		value, err := r.Plan()
		if err != nil {
			return err
		}
		return emit(value)
	case "read":
		if options["--source"] != "" {
			if options["--limit"] != "" || options["--cursor"] != "" || options["--kind"] != "" {
				return errors.New("source lookup cannot page")
			}
			value, err := r.Resolve(options["--source"])
			if err != nil {
				return err
			}
			return emit(value)
		}
		limit := 100
		if options["--limit"] != "" {
			limit, err = strconv.Atoi(options["--limit"])
			if err != nil {
				return errors.New("invalid limit")
			}
		}
		kind := options["--kind"]
		if kind == "" {
			kind = "normalized"
		}
		value, err := r.ReadPage(kind, options["--cursor"], limit)
		if err != nil {
			return err
		}
		return emit(value)
	case "collect":
		err = r.Collect(ctx)
	case "normalize":
		err = r.Normalize(ctx)
	case "screen":
		err = r.Screen(ctx, false)
	case "rescreen":
		err = r.Screen(ctx, true)
	case "export":
		err = r.Export(ctx)
	case "ingest":
		err = r.Ingest(ctx)
	case "run":
		err = r.Run(ctx)
	}
	if err != nil {
		return err
	}
	value, statusErr := r.Status()
	if statusErr != nil {
		return statusErr
	}
	return emit(value)
}
