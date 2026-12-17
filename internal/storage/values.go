package storage

import "strconv"

func Number(text string) int64 { value, _ := strconv.ParseInt(text, 10, 64); return value }
