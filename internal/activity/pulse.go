package activity

import (
	"encoding/json"
	"maps"
	"strings"
	"time"
)

// PulseBucket covers [Start,End). Empty service keys group requests without a recorded service.
type PulseBucket struct {
	Start        time.Time           `json:"start"`
	End          time.Time           `json:"end"`
	Total        int                 `json:"total"`
	Error        int                 `json:"error"`
	Success      int                 `json:"success"`
	Pending      int                 `json:"pending"`
	NoMatch      int                 `json:"no_match"`
	NeedsContext int                 `json:"needs_context"`
	Kinds        map[string]int      `json:"kinds,omitempty"`
	Hosts        map[string]Traffic  `json:"hosts,omitempty"`
	Services     map[string]Traffic  `json:"services,omitempty"`
	Eligible     int                 `json:"eligible"`
	Returned     int                 `json:"returned"`
	Paired       int                 `json:"paired"`
	Tools        map[string]ToolHits `json:"tools,omitempty"`
}

type Traffic struct {
	Calls         int `json:"calls"`
	Errors        int `json:"errors"`
	UnknownAccess int `json:"unknown_access,omitempty"`
	Writes        int `json:"writes"`
}

type ToolHits struct {
	Hits     int       `json:"hits"`
	Name     string    `json:"name,omitempty"`
	ServerID string    `json:"server_id,omitempty"`
	Access   string    `json:"access,omitempty"`
	EventID  string    `json:"event_id"`
	Time     time.Time `json:"time"`
}

func (b PulseBucket) clone() PulseBucket {
	b.Kinds = maps.Clone(b.Kinds)
	b.Hosts = maps.Clone(b.Hosts)
	b.Services = maps.Clone(b.Services)
	b.Tools = maps.Clone(b.Tools)
	return b
}

type requestDetail struct {
	ServiceID  string                 `json:"service_id"`
	ServerID   string                 `json:"server_id"`
	Dispatched bool                   `json:"dispatched"`
	Scope      struct{ Agent string } `json:"scope"`
	Agent      string                 `json:"agent"`
	Client     string                 `json:"client"`
	ReadOnly   *bool                  `json:"read_only"`
	Eligible   int                    `json:"eligible"`
	Tools      []json.RawMessage      `json:"tools"`
}

func (d requestDetail) host(kind string) string {
	if id := strings.Trim(d.Scope.Agent, " "); id != "" {
		return "agent:" + id
	}
	if kind == "agent" {
		if id := strings.Trim(d.Agent, " "); id != "" {
			return "agent:" + id
		}
		if name := strings.Trim(d.Client, " "); name != "" {
			return "client:" + name
		}
	}
	return "unknown"
}

func addTraffic(counts map[string]Traffic, key string, failed, write, unknown bool) {
	row := counts[key]
	row.Calls++
	if failed {
		row.Errors++
	}
	if write {
		row.Writes++
	}
	if unknown {
		row.UnknownAccess++
	}
	counts[key] = row
}

func (s *Service) count(e Event) {
	switch e.Kind {
	case "discover", "invoke", "agent_tool", "agent", "schema":
	default:
		return
	}
	slot := PulseSlot(e.Time).Unix()
	b := s.slots[slot]
	if b == nil {
		b = &PulseBucket{Hosts: map[string]Traffic{}, Services: map[string]Traffic{}, Kinds: map[string]int{}}
		s.slots[slot] = b
	}
	b.Total++
	b.Kinds[e.Kind]++
	failed := false
	switch e.Status {
	case "error", "failed":
		b.Error++
		failed = true
	case "success", "selected", "observed", "ok":
		b.Success++
	case "no_match":
		b.NoMatch++
	case "needs_context":
		b.NeedsContext++
	case "pending":
		b.Pending++
	}
	var d requestDetail
	_ = json.Unmarshal(e.Detail, &d)
	invoke := e.Kind == "invoke" || e.Kind == "agent_tool"
	write := invoke && d.Dispatched && d.ReadOnly != nil && !*d.ReadOnly
	unknown := invoke && d.ReadOnly == nil
	addTraffic(b.Hosts, d.host(e.Kind), failed, write, unknown)
	service := e.ServiceID
	if service == "" && invoke {
		switch {
		case d.ServiceID == "":
			service = d.ServerID
		case d.ServerID == "" || d.ServiceID == d.ServerID:
			service = d.ServiceID
		}
	}
	addTraffic(b.Services, service, failed, write, unknown)
	if e.Kind != "discover" || e.Status != "selected" {
		return
	}
	if d.Eligible > 0 && d.Tools != nil {
		b.Eligible += d.Eligible
		b.Returned += len(d.Tools)
		b.Paired++
	}
	for _, raw := range d.Tools {
		b.addTool(e, raw)
	}
}

func (b *PulseBucket) addTool(e Event, raw json.RawMessage) {
	var tool struct {
		ID       string `json:"id"`
		ToolID   string `json:"tool_id"`
		Name     string `json:"name"`
		ServerID string `json:"server_id"`
		ReadOnly *bool  `json:"read_only"`
	}
	if err := json.Unmarshal(raw, &tool); err != nil {
		if json.Unmarshal(raw, &tool.ID) != nil {
			return
		}
	}
	if tool.ID == "" {
		tool.ID = tool.ToolID
	}
	if tool.ID == "" {
		return
	}
	if b.Tools == nil {
		b.Tools = map[string]ToolHits{}
	}
	hit := b.Tools[tool.ID]
	hit.Hits++
	if e.Time.After(hit.Time) || e.Time.Equal(hit.Time) && e.ID > hit.EventID {
		hit.Name, hit.ServerID, hit.EventID, hit.Time = tool.Name, tool.ServerID, e.ID, e.Time.UTC()
		hit.Access = ""
		if tool.ReadOnly != nil {
			hit.Access = "read"
			if !*tool.ReadOnly {
				hit.Access = "write"
			}
		}
	}
	b.Tools[tool.ID] = hit
}
