package delivery

import (
	"encoding/json"
	"errors"
	"github.com/akasha-app/akasha-senses/internal/config"
	"github.com/akasha-app/akasha-senses/internal/model"
	"github.com/akasha-app/akasha-senses/internal/storage"
)

// Retry grants another bounded attempt window without changing the operation.
func Retry(s *storage.Store, c config.Config, id string) error {
	rows, err := s.Query("SELECT body FROM publications WHERE id=?", id)
	if err != nil {
		return err
	}
	if len(rows) != 1 {
		return errors.New("unknown publication")
	}
	var p model.Publication
	if json.Unmarshal([]byte(rows[0][0]), &p) != nil {
		return errors.New("corrupt publication")
	}
	if p.State == "held" || p.State == "delivered" || p.Destination != Destination(s, c) || !eligible(s, c, p) {
		return errors.New("publication cannot be retried")
	}
	p.Attempts = 0
	p.Failure = ""
	return save(s, p)
}
