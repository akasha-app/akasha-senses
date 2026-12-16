package storage

import (
	"encoding/json"
	"strconv"
	"strings"
)

func JSON(value any) string {
	data, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return string(data)
}
func Number(text string) int64 { value, _ := strconv.ParseInt(text, 10, 64); return value }

func List(values []string) (string, []any) {
	if len(values) == 0 {
		return "(NULL)", nil
	}
	args := make([]any, len(values))
	for i, value := range values {
		args[i] = value
	}
	return "(" + strings.TrimSuffix(strings.Repeat("?,", len(values)), ",") + ")", args
}
