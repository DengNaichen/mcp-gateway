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

func (c *Client) ReadReference(ctx context.Context, in apitypes.ReadReferenceRequest, signScope func([]byte) (string, error)) (apitypes.ReadReferenceResult, error) {
	var out apitypes.ReadReferenceResult
	err := c.doJSONWithScope(ctx, http.MethodPost, "/references/read", in, &out, signScope)
	return out, err
}
