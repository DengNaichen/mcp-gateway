package store

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
)

// ConfigTable identifies a collection of JSON definitions affected by a write.
// Bulk imports, cascades, and ordered profile replacements are compared by ID.
type ConfigTable string

const (
	ServersTable      ConfigTable = "servers"
	ToolsTable        ConfigTable = "tools"
	SettingsTable     ConfigTable = "settings"
	ProfilesTable     ConfigTable = "model_profiles"
	PoliciesTable     ConfigTable = "policy_rules"
	SkillsTable       ConfigTable = "skills"
	RepositoriesTable ConfigTable = "repositories"
	ScopeRulesTable   ConfigTable = "scope_rules"
	ScopeStateTable   ConfigTable = "scope_state"
	SourcesTable      ConfigTable = "maintenance_sources"
	AcceptanceTable   ConfigTable = "maintenance_acceptance"
)

var configObjects = map[ConfigTable]string{
	ServersTable:      "server",
	ToolsTable:        "tool",
	SettingsTable:     "settings",
	ProfilesTable:     "model_profile",
	PoliciesTable:     "policy_rule",
	SkillsTable:       "skill",
	RepositoriesTable: "repository",
	ScopeRulesTable:   "scope_rule",
	ScopeStateTable:   "scope_state",
	SourcesTable:      "maintenance_source",
	AcceptanceTable:   "maintenance_acceptance",
}

type ConfigChange struct {
	Object    string   `json:"object_type"`
	ID        string   `json:"object_id"`
	Operation string   `json:"operation"`
	Fields    []string `json:"changed_fields"`
}

// ConfigAudit prepares a redacted row and publishes it to the activity cache
// after commit. Domain-only services can run without an activity ledger.
type ConfigAudit struct {
	Prepare func() func(ConfigChange) (ActivityRow, error)
	Publish func(ActivityRow)
}

// Capture only rows touched by this transaction. Profile persistence may delete
// and reinsert the same ID, so retain the first old and the last new definition.
// These temporary tables and triggers disappear on both commit and rollback.
func trackConfig(tx DBTX, tables []ConfigTable) error {
	if _, err := tx.Exec("CREATE TEMP TABLE config_diff(object TEXT,id TEXT,old TEXT,new TEXT,PRIMARY KEY(object,id))"); err != nil {
		return err
	}
	for _, table := range tables {
		object, ok := configObjects[table]
		if !ok {
			return fmt.Errorf("unknown config table %q", table)
		}
		key := "id"
		if table == ScopeRulesTable {
			key = "repo_key"
		}
		for _, op := range []struct{ verb, id, old, next string }{
			{"INSERT", "NEW." + key, "NULL", "NEW.definition"},
			{"UPDATE", "NEW." + key, "OLD.definition", "NEW.definition"},
			{"DELETE", "OLD." + key, "OLD.definition", "NULL"},
		} {
			// All identifiers and trigger fragments come from the closed lists above.
			query := fmt.Sprintf(`CREATE TEMP TRIGGER audit_%[1]s_%[2]s AFTER %[2]s ON main.%[1]s
BEGIN
 INSERT INTO config_diff VALUES('%[3]s',%[4]s,%[5]s,%[6]s)
 ON CONFLICT(object,id) DO UPDATE SET new=excluded.new;
END`, table, op.verb, object, op.id, op.old, op.next)
			if _, err := tx.Exec(query); err != nil {
				return err
			}
		}
	}
	return nil
}

func collectedChanges(tx DBTX, tables []ConfigTable) ([]ConfigChange, error) {
	rows, err := tx.Query("SELECT object,id,coalesce(old,''),coalesce(new,'') FROM config_diff WHERE old IS NOT new ORDER BY object,id")
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var changes []ConfigChange
	for rows.Next() {
		var c ConfigChange
		var old, next string
		if err := rows.Scan(&c.Object, &c.ID, &old, &next); err != nil {
			return nil, err
		}
		c.Fields, err = configFields(old, next)
		if err != nil {
			return nil, err
		}
		switch {
		case old == "":
			c.Operation = "create"
		case next == "":
			c.Operation = "delete"
		case len(c.Fields) > 0:
			c.Operation = "update"
		default:
			continue
		}
		changes = append(changes, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, t := range tables {
		for _, op := range []string{"INSERT", "UPDATE", "DELETE"} {
			if _, err := tx.Exec("DROP TRIGGER temp.audit_" + string(t) + "_" + op); err != nil {
				return nil, err
			}
		}
	}
	_, err = tx.Exec("DROP TABLE temp.config_diff")
	return changes, err
}
func configFields(old, next string) ([]string, error) {
	var a, b map[string]json.RawMessage
	for _, v := range []struct {
		raw  string
		dest *map[string]json.RawMessage
	}{{old, &a}, {next, &b}} {
		if v.raw != "" {
			if err := json.Unmarshal([]byte(v.raw), v.dest); err != nil {
				return nil, err
			}
		}
	}
	fields := []string{}
	for k := range a {
		if _, ok := b[k]; !ok {
			fields = append(fields, k)
		}
	}
	for k, v := range b {
		if !bytes.Equal(v, a[k]) {
			fields = append(fields, k)
		}
	}
	fields = slices.DeleteFunc(fields, func(s string) bool { return s == "id" || s == "updated_at" || s == "created_at" || s == "next_run_at" })
	slices.Sort(fields)
	return fields, nil
}

// Mutation also records successful idempotent requests with an empty field list.
func (a ConfigAudit) Mutation(db *sql.DB, table ConfigTable, id, op string, write func(DBTX) error) error {
	return a.Run(db, []ConfigTable{table}, []ConfigChange{{Object: configObjects[table], ID: id, Operation: op}}, write)
}

func (a ConfigAudit) Run(db *sql.DB, tables []ConfigTable, extra []ConfigChange, write func(DBTX) error) error {
	if a.Prepare == nil {
		if write == nil {
			return nil
		}
		return RunTx(db, write)
	}
	rowFor := a.Prepare()
	var rows []ActivityRow
	err := RunTx(db, func(tx DBTX) error {
		var changes []ConfigChange
		if len(tables) > 0 {
			if err := trackConfig(tx, tables); err != nil {
				return err
			}
		}
		if write != nil {
			if err := write(tx); err != nil {
				return err
			}
		}
		if len(tables) > 0 {
			var err error
			changes, err = collectedChanges(tx, tables)
			if err != nil {
				return err
			}
		}
		derived := changes
		for _, c := range extra {
			i := slices.IndexFunc(derived, func(v ConfigChange) bool { return v.ID == c.ID && v.Object == c.Object })
			if i < 0 {
				changes = append(changes, c)
			} else {
				fields := append(changes[i].Fields, c.Fields...)
				slices.Sort(fields)
				changes[i].Fields = slices.Compact(fields)
			}
		}
		for _, change := range changes {
			if change.Fields == nil {
				change.Fields = []string{}
			}
			row, err := rowFor(change)
			if err != nil {
				return err
			}
			if err := Activity(tx).Insert(row); err != nil {
				return fmt.Errorf("write config audit: %w", err)
			}
			rows = append(rows, row)
		}
		return nil
	})
	if err == nil {
		for _, row := range rows {
			a.Publish(row)
		}
	}
	return err
}
