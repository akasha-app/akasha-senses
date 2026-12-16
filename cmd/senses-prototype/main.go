package main

import (
	"encoding/json"
	"os"

	"github.com/akasha-app/akasha-senses/internal/legacy/app"
)

func main() {
	if err := app.Run(os.Args[1:]); err != nil {
		json.NewEncoder(os.Stderr).Encode(map[string]string{"error": err.Error()})
		os.Exit(1)
	}
}
