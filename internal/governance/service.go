// Package governance owns policy rules, Skill admission, and execution approvals.
package governance

import (
	"encoding/json"
	"sync"
	"time"

	"github.com/DengNaichen/mcp-gateway/core/fault"
	"github.com/DengNaichen/mcp-gateway/core/policy"
	"github.com/DengNaichen/mcp-gateway/core/registry"
	"github.com/DengNaichen/mcp-gateway/core/request"
	"github.com/DengNaichen/mcp-gateway/internal/store"
)

type Options struct {
	Storage           *store.Store
	ConfigAudit       store.ConfigAudit
	HasRepository     func(string) bool
	Snapshot          func() registry.Registry
	RedactAuditDetail func(json.RawMessage) (json.RawMessage, error)
	RecordAudit       func(kind, status, title string, started time.Time, meta request.AuditMeta, detail any)
}

type Service struct {
	opts      Options
	mu        sync.RWMutex
	rules     []policy.Rule
	skills    []registry.Skill
	skillByID map[string]registry.Skill
}

func New(opts Options) (*Service, error) {
	rules, err := store.PolicyRules[policy.Rule](opts.Storage.DB).List()
	if err != nil {
		return nil, err
	}
	skills, err := store.Skills[registry.Skill](opts.Storage.DB).List()
	if err != nil {
		return nil, err
	}
	byID := make(map[string]registry.Skill, len(skills))
	for _, skill := range skills {
		byID[skill.ID] = skill
	}
	return &Service{opts: opts, rules: rules, skills: skills, skillByID: byID}, nil
}

func invalid(message string) error { return fault.New(fault.Invalid, message, nil) }
