package store

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"strings"
	"time"
)

// ActivityRow is the persisted representation; recording and retention policy
// belong to the activity domain.
type ActivityRow struct {
	ID         string          `json:"id"`
	Time       time.Time       `json:"time"`
	Kind       string          `json:"kind"`
	Status     string          `json:"status"`
	Title      string          `json:"title"`
	DurationMS int64           `json:"duration_ms"`
	Detail     json.RawMessage `json:"detail,omitempty"`
	RepoID     string          `json:"repo_id,omitempty"`
	ServiceID  string          `json:"service_id,omitempty"`
	Protocol   string          `json:"protocol,omitempty"`
	Action     string          `json:"action,omitempty"`
	Decision   string          `json:"decision,omitempty"`
	RuleID     string          `json:"rule_id,omitempty"`
	ApprovalID string          `json:"approval_id,omitempty"`
	SkillID    string          `json:"skill_id,omitempty"`
}

// ActivityFilter selects rows for Find and Follow. Before and After are
// exclusive (time, id) cursors; an empty BeforeID or AfterID compares the time
// alone.
type ActivityFilter struct {
	RepoID, ServiceID, Protocol, Decision, Status, Query, Action, SkillID string
	RequestHost                                                           string
	Since, Until                                                          *time.Time
	Kind, RuleID, ApprovalID                                              string
	HasTrace                                                              bool
	Before                                                                *time.Time
	BeforeID                                                              string
	// After and AfterSeq are where Follow starts; Find ignores them.
	After    *time.Time
	AfterID  string
	AfterSeq int64
	Limit    int
}

// ActivityTail is one page of Follow.
type ActivityTail struct {
	Rows []ActivityRow
	// More reports matching rows beyond the page.
	More bool
	// Next is the commit position to follow from after this page.
	Next int64
}

type ActivityRepository struct{ read, write DBTX }

func Activity(db DBTX) ActivityRepository {
	if s, ok := db.(*Store); ok {
		return ActivityRepository{read: s.reader, write: s.DB}
	}
	return ActivityRepository{read: db, write: db}
}

const activityColumns = "id,time,kind,status,title,duration_ms,detail,repo_id,service_id,protocol,action,decision,rule_id,approval_id,skill_id"

// Retain the legacy HasTrace predicate for both existing and newly inserted events.
const activityHasTrace = `kind IN ('discover','schema','invoke') AND instr(detail, '"trace"') > 0`

const activityRequestHost = `CASE WHEN kind IN ('discover','invoke','agent_tool','agent','schema') THEN coalesce(
	'agent:' || nullif(trim(json_extract(detail,'$.scope.agent')),''),
	CASE WHEN kind='agent' THEN 'agent:' || nullif(trim(json_extract(detail,'$.agent')),'') END,
	CASE WHEN kind='agent' THEN 'client:' || nullif(trim(json_extract(detail,'$.client')),'') END,
	'unknown') END`

func activityTimestamp(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000000000Z") }

func (r ActivityRepository) Insert(e ActivityRow) error {
	hasTrace := (e.Kind == "discover" || e.Kind == "schema" || e.Kind == "invoke") && bytes.Contains(e.Detail, []byte(`"trace"`))
	_, err := r.write.Exec("INSERT INTO activity("+activityColumns+",has_trace) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)",
		e.ID, activityTimestamp(e.Time), e.Kind, e.Status, e.Title, e.DurationMS, string(e.Detail),
		e.RepoID, e.ServiceID, e.Protocol, e.Action, e.Decision, e.RuleID, e.ApprovalID, e.SkillID, hasTrace)
	return err
}

func (r ActivityRepository) Recent(limit int) ([]ActivityRow, error) {
	return r.Find(ActivityFilter{Limit: limit})
}

const latestAgentActivity = "SELECT " + activityColumns + " FROM activity WHERE kind='agent' ORDER BY time DESC,id DESC LIMIT 1"

func (r ActivityRepository) LatestAgent() (*ActivityRow, error) {
	events, err := r.query(latestAgentActivity, nil)
	if err != nil || len(events) == 0 {
		return nil, err
	}
	return &events[0], nil
}

// ByID returns one row, or ErrNotFound.
func (r ActivityRepository) ByID(id string) (ActivityRow, error) {
	events, err := r.query("SELECT "+activityColumns+" FROM activity WHERE id=?", nil, id)
	if err != nil {
		return ActivityRow{}, err
	}
	if len(events) == 0 {
		return ActivityRow{}, ErrNotFound
	}
	return events[0], nil
}

// Find returns the newest matching rows first, optionally older than Before.
func (r ActivityRepository) Find(f ActivityFilter) ([]ActivityRow, error) {
	query, args := f.findQuery()
	return r.query(query, nil, args...)
}

func (f ActivityFilter) findQuery() (string, []any) {
	where, args := f.where()
	return "SELECT " + activityColumns + " FROM activity" + where + " ORDER BY time DESC,id DESC LIMIT ?", append(args, f.Limit)
}

// Follow returns up to Limit matching rows committed after a position, in
// commit order, and the position to continue from.
//
// The position is the rowid. A recorded time cannot serve: it is taken before
// the insert, so a row can commit after a row with a later time, and a reader
// that had already passed that time would never see it. The rowid is assigned
// by the insert itself, through the single connection every writer shares, so
// a row committed later always has a greater one. That relies on activity
// being append-only: deleting the newest row would let its rowid be reused,
// and a VACUUM after any delete may renumber the rest. Retention that needs
// either must first give the table an AUTOINCREMENT key.
//
// The page starts after AfterSeq. When After is set it starts instead just
// before the first-committed row that is newer than that (time, id) cursor, or
// at the newest row when there is none.
func (r ActivityRepository) Follow(f ActivityFilter) (ActivityTail, error) {
	// Read before the page: a row committed in between is then either in the
	// page or past head, so advancing an exhausted page to head skips nothing.
	var head int64
	if err := r.read.QueryRow("SELECT COALESCE(MAX(rowid),0) FROM activity").Scan(&head); err != nil {
		return ActivityTail{}, labelError("load activity position", err)
	}
	start := f.AfterSeq
	if f.After != nil {
		clause, args := activityBound(">", *f.After, f.AfterID)
		// Ranged over the time index. Left to itself SQLite walks the table in
		// rowid order to the first match: all of it when nothing is newer,
		// which is the usual case for a follower starting from now.
		var first sql.NullInt64
		if err := r.read.QueryRow("SELECT MIN(rowid) FROM activity INDEXED BY activity_by_time_id WHERE "+clause, args...).Scan(&first); err != nil {
			return ActivityTail{}, labelError("load activity position", err)
		}
		start = head
		if first.Valid {
			start = first.Int64 - 1
		}
	}
	where, args := f.where("rowid > ?")
	var seqs []int64
	// Walk the rowid range in commit order so filters cannot introduce a sort.
	rows, err := r.query("SELECT rowid,"+activityColumns+" FROM activity NOT INDEXED"+where+" ORDER BY rowid ASC LIMIT ?", &seqs, append(args, start, f.Limit+1)...)
	if err != nil {
		return ActivityTail{}, err
	}
	tail := ActivityTail{Rows: rows[:min(len(rows), f.Limit)], More: len(rows) > f.Limit, Next: start}
	if len(tail.Rows) > 0 {
		tail.Next = seqs[len(tail.Rows)-1]
	}
	if !tail.More {
		// Nothing up to head is left to return, so the next page need not
		// rescan rows the filter rejected.
		tail.Next = max(tail.Next, head)
	}
	return tail, nil
}

func activityBound(operator string, at time.Time, id string) (string, []any) {
	if id != "" {
		return "(time,id) " + operator + " (?,?)", []any{activityTimestamp(at), id}
	}
	return "time " + operator + " ?", []any{activityTimestamp(at)}
}

// where builds the WHERE clause of the field filters and Before, followed by
// extra clauses whose arguments the caller appends.
func (f ActivityFilter) where(extra ...string) (string, []any) {
	var clauses []string
	var args []any
	for _, field := range []struct{ column, value string }{
		{"repo_id", f.RepoID}, {"service_id", f.ServiceID},
		{"protocol", f.Protocol}, {"decision", f.Decision}, {"status", f.Status},
		{"action", f.Action}, {"skill_id", f.SkillID},
		{"kind", f.Kind}, {"rule_id", f.RuleID}, {"approval_id", f.ApprovalID},
	} {
		if field.value != "" {
			clauses = append(clauses, field.column+" = ?")
			args = append(args, field.value)
		}
	}
	if f.RequestHost != "" {
		clauses = append(clauses, activityRequestHost+" = ?")
		args = append(args, f.RequestHost)
	}
	if f.Since != nil {
		clauses = append(clauses, "time >= ?")
		args = append(args, activityTimestamp(*f.Since))
	}
	if f.Until != nil {
		clauses = append(clauses, "time < ?")
		args = append(args, activityTimestamp(*f.Until))
	}
	if f.HasTrace {
		clauses = append(clauses, "has_trace = 1")
	}
	if f.Query != "" {
		clauses = append(clauses, "(instr(lower(title),lower(?)) > 0 OR instr(lower(action),lower(?)) > 0 OR instr(lower(service_id),lower(?)) > 0)")
		args = append(args, f.Query, f.Query, f.Query)
	}
	if f.Before != nil {
		clause, bound := activityBound("<", *f.Before, f.BeforeID)
		clauses = append(clauses, clause)
		args = append(args, bound...)
	}
	clauses = append(clauses, extra...)
	if len(clauses) == 0 {
		return "", args
	}
	return " WHERE " + strings.Join(clauses, " AND "), args
}

// query scans activity rows. With seqs, the first selected column is the
// rowid of each row.
func (r ActivityRepository) query(query string, seqs *[]int64, args ...any) ([]ActivityRow, error) {
	rows, err := r.read.Query(query, args...)
	if err != nil {
		return nil, labelError("load activity", err)
	}
	defer func() { _ = rows.Close() }()
	out := []ActivityRow{}
	for rows.Next() {
		var e ActivityRow
		var seq int64
		var stamp, detail string
		dest := []any{&e.ID, &stamp, &e.Kind, &e.Status, &e.Title, &e.DurationMS, &detail,
			&e.RepoID, &e.ServiceID, &e.Protocol, &e.Action, &e.Decision, &e.RuleID, &e.ApprovalID, &e.SkillID}
		if seqs != nil {
			dest = append([]any{&seq}, dest...)
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, labelError("read activity", err)
		}
		e.Time, err = time.Parse(time.RFC3339Nano, stamp)
		if err != nil {
			return nil, labelError("parse activity time", err)
		}
		e.Detail = json.RawMessage(detail)
		out = append(out, e)
		if seqs != nil {
			*seqs = append(*seqs, seq)
		}
	}
	return out, labelError("iterate activity", rows.Err())
}
