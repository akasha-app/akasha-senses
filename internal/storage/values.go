package storage

import (
	"encoding/json"
	"strconv"
)

func JSON(value any) string {
	data, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return string(data)
}
func Number(text string) int64 { value, _ := strconv.ParseInt(text, 10, 64); return value }
