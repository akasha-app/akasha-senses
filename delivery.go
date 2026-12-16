package main

import (
	"bytes"
	"encoding/json"
	"errors"
)

func validateDelivery(b []byte, key, connect string) (json.RawMessage, json.RawMessage, error) {
	lines := bytes.Split(bytes.TrimSpace(b), []byte{'\n'})
	expected := 1
	if connect != "" {
		expected = 2
	}
	if len(lines) != expected {
		return nil, nil, errors.New("unexpected delivery output")
	}
	receipt, err := validateReceipt(lines[0], key)
	if err != nil {
		return nil, nil, err
	}
	if connect == "" {
		return receipt, nil, nil
	}
	var report struct {
		Method    string  `json:"method"`
		Version   *uint64 `json:"version"`
		Created   *uint64 `json:"created"`
		Pending   *uint64 `json:"pending"`
		Processed *uint64 `json:"processed,omitempty"`
	}
	if err = strictJSON(lines[1], &report); err != nil {
		return nil, nil, err
	}
	if report.Method != connect || report.Version == nil || report.Created == nil || report.Pending == nil {
		return nil, nil, errors.New("invalid association report")
	}
	var r struct {
		Version uint64 `json:"version"`
	}
	json.Unmarshal(receipt, &r)
	if *report.Version < r.Version {
		return nil, nil, errors.New("association version precedes receipt")
	}
	return receipt, json.RawMessage(lines[1]), nil
}
