package runner

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"

	"github.com/akasha-app/akasha-senses/internal/codec"
	"github.com/akasha-app/akasha-senses/internal/identity"
	"github.com/akasha-app/akasha-senses/internal/model"
	"github.com/akasha-app/akasha-senses/internal/policy"
	"github.com/akasha-app/akasha-senses/internal/storage"
)

type Page struct {
	Kind     string            `json:"kind"`
	Items    []json.RawMessage `json:"items"`
	Next     string            `json:"next"`
	Complete bool              `json:"complete"`
}
type cursor struct {
	Store string `json:"store"`
	Kind  string `json:"kind"`
	After int64  `json:"after"`
	Upper int64  `json:"upper"`
}

func (r *Runtime) ReadPage(kind, token string, limit int) (Page, error) {
	if err := r.refresh(); err != nil {
		return Page{}, err
	}
	if limit < 1 || limit > 1000 || kind != "raw" && kind != "normalized" {
		return Page{}, errors.New("invalid read kind or limit")
	}
	for _, key := range []string{"store_id", "cursor_secret"} {
		if _, err := r.Store.Exec("INSERT OR IGNORE INTO meta VALUES(?,?)", key, identity.New()); err != nil {
			return Page{}, err
		}
	}
	storeRows, err := r.Store.Query("SELECT value FROM meta WHERE key='store_id'")
	if err != nil {
		return Page{}, err
	}
	secretRows, err := r.Store.Query("SELECT value FROM meta WHERE key='cursor_secret'")
	if err != nil {
		return Page{}, err
	}
	secret := []byte(secretRows[0][0])
	value := cursor{Store: storeRows[0][0], Kind: kind}
	mac := func(body []byte) []byte {
		digest := hmac.New(sha256.New, secret)
		digest.Write(body)
		return digest.Sum(nil)
	}
	if token != "" {
		parts := strings.Split(token, ".")
		if len(parts) != 2 || len(token) > 4096 {
			return Page{}, errors.New("invalid cursor")
		}
		body, err := base64.RawURLEncoding.DecodeString(parts[0])
		if err != nil {
			return Page{}, errors.New("invalid cursor")
		}
		signature, err := hex.DecodeString(parts[1])
		if err != nil || !hmac.Equal(mac(body), signature) || codec.Decode(body, &value) != nil || value.Store != storeRows[0][0] || value.Kind != kind || value.After < 0 || value.Upper < 0 || value.Upper != 0 && value.After > value.Upper {
			return Page{}, errors.New("foreign or invalid cursor")
		}
	}
	table := "raw"
	if kind == "normalized" {
		table = "blocks"
	}
	upper, err := r.Store.Query("SELECT COALESCE(MAX(seq),0) FROM " + table)
	if err != nil {
		return Page{}, err
	}
	currentUpper := storage.Number(upper[0][0])
	if value.Upper == 0 {
		value.Upper = currentUpper
	}
	if value.Upper > currentUpper {
		return Page{}, errors.New("cursor refers to unavailable history")
	}
	rows, err := r.Store.Query("SELECT seq,id FROM "+table+" WHERE seq>? AND seq<=? ORDER BY seq LIMIT ?", value.After, value.Upper, min(1000, limit*4))
	if err != nil {
		return Page{}, err
	}
	page := Page{Kind: kind, Items: []json.RawMessage{}}
	totalBytes := 0
	for _, row := range rows {
		var item any
		var body string
		allowed := false
		if kind == "raw" {
			var raw model.Raw
			raw, body, allowed = policy.ReadRawBody(r.Store, r.Config, row[1])
			item = raw
		} else {
			item, allowed = policy.ReadBlock(r.Store, r.Config, row[1])
		}
		if allowed {
			data, _ := json.Marshal(item)
			if len(data) > 4<<20 {
				if kind != "raw" {
					return Page{}, errors.New("item exceeds page budget")
				}
				data, _ = json.Marshal(rawBodyReference(row[1], body))
			}
			if totalBytes+len(data) > 4<<20 {
				break
			}
			totalBytes += len(data)
			page.Items = append(page.Items, data)
		}
		value.After = storage.Number(row[0])
		if len(page.Items) >= limit {
			break
		}
	}
	if len(rows) == 0 {
		value.After = value.Upper
	}
	page.Complete = value.After >= value.Upper
	if page.Complete {
		value.Upper = 0
	}
	body, _ := json.Marshal(value)
	page.Next = base64.RawURLEncoding.EncodeToString(body) + "." + hex.EncodeToString(mac(body))
	return page, nil
}
