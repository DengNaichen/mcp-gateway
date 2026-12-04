package store

import (
	"os"
	"time"
)

const antigravityTraceMigration = "antigravity_trace_groups_v1"

const ungroupedAntigravityTraces = `
kind IN ('discover', 'schema', 'invoke')
AND json_extract(detail, '$.scope.agent') = 'antigravity'
AND json_type(detail, '$.trace.root') = 'object'
AND coalesce(json_extract(detail, '$.trace.group'), '') = ''
`

type UngroupedTrace struct {
	ID, Kind, Target string
	Start            time.Time
}

// AntigravityTraceBackfill loads candidates before the recent-event cache is built.
func (s *Store) AntigravityTraceBackfill() ([]UngroupedTrace, bool, error) {
	var done bool
	err := s.QueryRow("SELECT EXISTS(SELECT 1 FROM data_migrations WHERE name=?)", antigravityTraceMigration).Scan(&done)
	if err != nil || done {
		return nil, done, err
	}
	rows, err := s.Query(`
SELECT id, kind, CASE kind WHEN 'discover' THEN title ELSE json_extract(detail, '$.tool_id') END,
       json_extract(detail, '$.trace.root.start')
FROM activity WHERE ` + ungroupedAntigravityTraces)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = rows.Close() }()
	var calls []UngroupedTrace
	for rows.Next() {
		var call UngroupedTrace
		var target, start *string
		if err := rows.Scan(&call.ID, &call.Kind, &target, &start); err != nil {
			return nil, false, err
		}
		if target == nil || start == nil {
			continue
		}
		call.Start, err = time.Parse(time.RFC3339Nano, *start)
		if err == nil {
			call.Target = *target
			calls = append(calls, call)
		}
	}
	return calls, false, rows.Err()
}

// FinishAntigravityTraceBackfill backs up the database, applies group keys and
// records completion in the same transaction as the updates. The Store holds
// the data-directory lock throughout startup.
func (s *Store) FinishAntigravityTraceBackfill(groups map[string]string) (string, error) {
	var backup string
	if len(groups) > 0 {
		file, err := os.CreateTemp(s.dir, "gateway-before-agy-backfill-*.db")
		if err != nil {
			return "", err
		}
		backup = file.Name()
		if err := file.Close(); err != nil {
			_ = os.Remove(backup)
			return "", err
		}
		if _, err := s.Exec("VACUUM INTO ?", backup); err != nil {
			_ = os.Remove(backup)
			return "", err
		}
	}
	err := s.Tx(func(tx DBTX) error {
		for id, group := range groups {
			if _, err := tx.Exec("UPDATE activity SET detail=json_set(detail, '$.trace.group', ?) WHERE id=? AND "+
				ungroupedAntigravityTraces, group, id); err != nil {
				return err
			}
		}
		_, err := tx.Exec("INSERT INTO data_migrations(name) VALUES (?)", antigravityTraceMigration)
		return err
	})
	return backup, err
}
