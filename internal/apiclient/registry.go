package apiclient

import (
	"context"
	"net/http"
	"net/url"
	"strconv"

	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
)

// ListServers calls GET /api/servers: every registered source.
func (c *Client) ListServers(ctx context.Context) ([]apitypes.Server, error) {
	var out apitypes.ServerList
	err := c.doJSON(ctx, http.MethodGet, "/servers", nil, &out)
	return out.Items, err
}

// GetServer calls GET /api/servers/{id}.
func (c *Client) GetServer(ctx context.Context, id string) (apitypes.Server, error) {
	var out apitypes.Server
	err := c.doJSON(ctx, http.MethodGet, "/servers/"+pathSegment(id), nil, &out)
	return out, err
}

// DeleteServer calls DELETE /api/servers/{id}: the source, its tools and its
// saved credentials. An unknown ID is a 404 APIError.
func (c *Client) DeleteServer(ctx context.Context, id string) error {
	return c.doJSON(ctx, http.MethodDelete, "/servers/"+pathSegment(id), nil, nil)
}

// ListServerTools calls GET /api/servers/{id}/tools: the management view of
// one source's tools, including disabled ones.
func (c *Client) ListServerTools(ctx context.Context, serverID string) ([]apitypes.Tool, error) {
	var out apitypes.ToolList
	err := c.doJSON(ctx, http.MethodGet, "/servers/"+pathSegment(serverID)+"/tools", nil, &out)
	return out.Items, err
}

// ListTools calls GET /api/tools: the management view of every tool matching
// filter, including disabled ones.
func (c *Client) ListTools(ctx context.Context, filter apitypes.ToolFilter) ([]apitypes.Tool, error) {
	q := url.Values{}
	if filter.ServerID != "" {
		q.Set("server_id", filter.ServerID)
	}
	if filter.Enabled != nil {
		q.Set("enabled", strconv.FormatBool(*filter.Enabled))
	}
	path := "/tools"
	if len(q) > 0 {
		path += "?" + q.Encode()
	}
	var out apitypes.ToolList
	err := c.doJSON(ctx, http.MethodGet, path, nil, &out)
	return out.Items, err
}

// GetSettings calls GET /api/settings: the active model settings and key state.
func (c *Client) GetSettings(ctx context.Context) (apitypes.SettingsStatus, error) {
	var out apitypes.SettingsStatus
	err := c.doJSON(ctx, http.MethodGet, "/settings", nil, &out)
	return out, err
}

// ListModelProfiles calls GET /api/model-profiles.
func (c *Client) ListModelProfiles(ctx context.Context) (apitypes.ModelProfileList, error) {
	var out apitypes.ModelProfileList
	err := c.doJSON(ctx, http.MethodGet, "/model-profiles", nil, &out)
	return out, err
}

// PatchServer calls PATCH /api/servers/{id}: only the fields set in patch
// change. A patch that changes the upstream target clears the saved
// credentials it does not supply in patch.Credentials; the result names them.
func (c *Client) PatchServer(ctx context.Context, id string, patch apitypes.PatchServerRequest) (apitypes.SavedServer, error) {
	var out apitypes.SavedServer
	err := c.doJSON(ctx, http.MethodPatch, "/servers/"+pathSegment(id), patch, &out)
	return out, err
}

// PatchTool calls PATCH /api/tools/{id}: only the fields set in patch change,
// and no other tool of the source is touched.
func (c *Client) PatchTool(ctx context.Context, id string, patch apitypes.PatchToolRequest) (apitypes.Tool, error) {
	var out apitypes.Tool
	err := c.doJSON(ctx, http.MethodPatch, "/tools/"+pathSegment(id), patch, &out)
	return out, err
}

// DeleteTool calls DELETE /api/tools/{id}.
func (c *Client) DeleteTool(ctx context.Context, id string) error {
	return c.doJSON(ctx, http.MethodDelete, "/tools/"+pathSegment(id), nil, nil)
}
