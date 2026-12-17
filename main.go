package main

import (
	"encoding/json"
	"os"

	"github.com/akasha-app/akasha-senses/internal/app"
)

func main() {
	if err := app.Run(os.Args[1:], os.Stdout); err != nil {
		json.NewEncoder(os.Stderr).Encode(map[string]string{"error": app.Code(err)})
		os.Exit(1)
	}
}
