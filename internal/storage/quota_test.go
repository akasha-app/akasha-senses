package storage

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestBodyQuotaIncludesDerivedEvidenceAndRollsBack(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "store"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.SetQuota(100); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Exec("INSERT INTO requests VALUES(?,?)", "one", strings.Repeat("a", 60)); err != nil {
		t.Fatal(err)
	}
	err = s.Transaction(func(tx *Tx) error {
		if _, err := tx.Exec("INSERT INTO assessments VALUES(?,?,?)", "assessment", "document", strings.Repeat("b", 30)); err != nil {
			return err
		}
		_, err := tx.Exec("INSERT INTO requests VALUES(?,?)", "two", strings.Repeat("c", 30))
		return err
	})
	if err == nil {
		t.Fatal("derived bodies exceeded quota")
	}
	rows, _ := s.Query("SELECT value FROM meta WHERE key='body_bytes'")
	if rows[0][0] != "60" {
		t.Fatal("rollback lost byte accounting", rows)
	}
	if _, err = s.Exec("INSERT OR REPLACE INTO requests VALUES(?,?)", "one", strings.Repeat("d", 70)); err != nil {
		t.Fatal(err)
	}
	rows, _ = s.Query("SELECT value FROM meta WHERE key='body_bytes'")
	if rows[0][0] != "70" {
		t.Fatal("replacement counted twice", rows)
	}
	if _, err = s.Exec("INSERT INTO publications VALUES(?,?,?,?,?)", "pub", "source", strings.Repeat("p", 10), "exported", 30); err == nil {
		t.Fatal("exported Markdown bytes escaped quota")
	}
}
