package apiclient

import (
	"context"
	"net/http"
	"net/url"

	"gatewaylab/internal/apitypes"
)

func (c *Client) ReferencePacks(ctx context.Context) ([]apitypes.ReferencePack, error) {
	var out []apitypes.ReferencePack
	err := c.doJSON(ctx, http.MethodGet, "/references", nil, &out)
	return out, err
}

func (c *Client) SaveReferencePack(ctx context.Context, pack apitypes.SaveReferencePackRequest) (apitypes.ReferencePack, error) {
	var out apitypes.ReferencePack
	err := c.doJSON(ctx, http.MethodPut, "/references", pack, &out)
	return out, err
}

func (c *Client) DeleteReferencePack(ctx context.Context, id string) error {
	return c.doJSON(ctx, http.MethodDelete, "/references/"+url.PathEscape(id), nil, nil)
}

func (c *Client) ImportReferencePack(ctx context.Context, id string, in apitypes.ImportReferenceRequest) (apitypes.ImportReferenceResult, error) {
	var out apitypes.ImportReferenceResult
	err := c.doJSON(ctx, http.MethodPost, "/references/"+url.PathEscape(id)+"/import", in, &out)
	return out, err
}
