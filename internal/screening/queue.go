package screening

import (
	"fmt"
	"github.com/akasha-app/akasha-senses/internal/config"
	"github.com/akasha-app/akasha-senses/internal/storage"
	"strings"
	"time"
)

func (e *Engine) pendingRows(c config.Config) ([]storage.Row, error) {
	var slots, sources []string
	args := []any{time.Now().Unix(), c.Screening.Attempts}
	for _, source := range c.Sources {
		if source.Screen {
			slots = append(slots, "?")
			sources = append(sources, source.ID)
			args = append(args, source.ID)
		}
	}
	if len(slots) == 0 {
		return nil, nil
	}
	position, err := e.Store.Query("SELECT value FROM meta WHERE key='screen_source_offset'")
	if err != nil {
		return nil, err
	}
	offset := 0
	if len(position) > 0 {
		offset = int(storage.Number(position[0][0])) % len(sources)
	}
	if _, err := e.Store.Exec("INSERT INTO meta VALUES('screen_source_offset',?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", (offset+1)%len(sources)); err != nil {
		return nil, err
	}
	priority := "CASE source"
	for i := range sources {
		priority += " WHEN ? THEN " + fmt.Sprint(i)
		args = append(args, sources[(i+offset)%len(sources)])
	}
	priority += " END"
	lane, err := e.Store.Query("SELECT value FROM meta WHERE key='screen_fresh'")
	if err != nil {
		return nil, err
	}
	ordering := "oldest ASC"
	next := 1
	if len(lane) > 0 && lane[0][0] == "1" {
		ordering = "newest DESC"
		next = 0
	}
	if _, err = e.Store.Exec("INSERT INTO meta VALUES('screen_fresh',?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", next); err != nil {
		return nil, err
	}
	query := `WITH eligible AS (
 SELECT seq,id,source,object,attempts FROM documents WHERE (state='pending' OR (state='failed' AND retry_at<=? AND attempts<?)) AND source IN (` + strings.Join(slots, ",") + `)
 ), objects AS (SELECT source,object,MIN(seq) oldest,MAX(seq) newest FROM eligible GROUP BY source,object),
 ranked AS (SELECT source,object,ROW_NUMBER() OVER(PARTITION BY source ORDER BY ` + ordering + `,object) object_rank FROM objects),
 documents_ranked AS (SELECT e.*,r.object_rank,ROW_NUMBER() OVER(PARTITION BY e.source,e.object ORDER BY e.seq) document_rank FROM eligible e JOIN ranked r ON r.source=e.source AND r.object=e.object),
 fair AS (SELECT *,ROW_NUMBER() OVER(PARTITION BY source ORDER BY document_rank,object_rank,seq) source_rank FROM documents_ranked)
	 SELECT d.body,fair.attempts FROM fair JOIN documents d ON d.id=fair.id ORDER BY source_rank,` + strings.ReplaceAll(priority, "CASE source", "CASE fair.source") + `,fair.seq LIMIT ?`
	args = append(args, c.Screening.MaxCalls*c.Screening.Documents*2)
	return e.Store.Query(query, args...)
}
