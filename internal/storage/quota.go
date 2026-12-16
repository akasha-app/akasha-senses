package storage

import "fmt"

// Body accounting includes persisted JSON and exported Markdown. SQLite pages,
// indexes, journals and filesystem allocation need separate disk headroom.
func (s *Store) initializeBodyAccounting() error {
	return s.Transaction(func(tx *Tx) error {
		rows, err := tx.Query("SELECT value FROM meta WHERE key='body_bytes'")
		if err != nil {
			return err
		}
		tables := []string{"raw", "blocks", "documents", "assessments", "requests", "cache", "publications"}
		var total int64
		if len(rows) == 0 {
			for _, table := range tables {
				cost := "length(CAST(body AS BLOB))"
				if table == "publications" {
					cost += "+bytes"
				}
				rows, err := tx.Query("SELECT COALESCE(SUM(" + cost + "),0) FROM " + table)
				if err != nil {
					return err
				}
				total += Number(rows[0][0])
			}
			if _, err = tx.Exec("INSERT INTO meta VALUES('body_bytes',?)", total); err != nil {
				return err
			}
		}
		if _, err = tx.Exec("INSERT OR IGNORE INTO meta VALUES('body_quota','9223372036854775807')"); err != nil {
			return err
		}
		for _, table := range tables {
			key := "id"
			if table == "cache" {
				key = "key"
			}
			cost := func(prefix string) string {
				value := "length(CAST(" + prefix + "body AS BLOB))"
				if table == "publications" {
					value += "+" + prefix + "bytes"
				}
				return "(" + value + ")"
			}
			used := "CAST((SELECT value FROM meta WHERE key='body_bytes') AS INTEGER)"
			quota := "CAST((SELECT value FROM meta WHERE key='body_quota') AS INTEGER)"
			prior := "COALESCE((SELECT " + cost("") + " FROM " + table + " WHERE " + key + "=NEW." + key + "),0)"
			statements := []string{
				fmt.Sprintf("CREATE TRIGGER IF NOT EXISTS %s_quota_insert BEFORE INSERT ON %s BEGIN SELECT CASE WHEN %s-%s+%s>%s THEN RAISE(ABORT,'body quota exceeded') END; END", table, table, used, prior, cost("NEW."), quota),
				fmt.Sprintf("CREATE TRIGGER IF NOT EXISTS %s_quota_update BEFORE UPDATE OF body ON %s BEGIN SELECT CASE WHEN %s-%s+%s>%s THEN RAISE(ABORT,'body quota exceeded') END; END", table, table, used, cost("OLD."), cost("NEW."), quota),
				fmt.Sprintf("CREATE TRIGGER IF NOT EXISTS %s_body_insert AFTER INSERT ON %s BEGIN UPDATE meta SET value=CAST(value AS INTEGER)+%s WHERE key='body_bytes'; END", table, table, cost("NEW.")),
				fmt.Sprintf("CREATE TRIGGER IF NOT EXISTS %s_body_delete AFTER DELETE ON %s BEGIN UPDATE meta SET value=CAST(value AS INTEGER)-%s WHERE key='body_bytes'; END", table, table, cost("OLD.")),
				fmt.Sprintf("CREATE TRIGGER IF NOT EXISTS %s_body_update AFTER UPDATE OF body ON %s BEGIN UPDATE meta SET value=CAST(value AS INTEGER)-%s+%s WHERE key='body_bytes'; END", table, table, cost("OLD."), cost("NEW.")),
			}
			for _, statement := range statements {
				if _, err = tx.Exec(statement); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

func (s *Store) SetQuota(bytes int64) error {
	_, err := s.Exec("UPDATE meta SET value=? WHERE key='body_quota'", bytes)
	return err
}
