package desktop

import (
	"context"

	"github.com/egoist/mygo"

	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
	"github.com/DengNaichen/mcp-gateway/internal/i18n"
)

func (s *desktopService) SetScopeMode(ctx context.Context, enforce bool) error {
	c, err := s.client()
	if err != nil {
		return err
	}
	return c.SetScopeMode(ctx, enforce)
}

func (s *desktopService) SaveRepository(ctx context.Context, req apitypes.SaveRepositoryRequest) (apitypes.Repository, error) {
	c, err := s.client()
	if err != nil {
		return apitypes.Repository{}, err
	}
	return c.SaveRepository(ctx, req)
}

func (s *desktopService) RemoveRepository(ctx context.Context, id string) error {
	c, err := s.client()
	if err != nil {
		return err
	}
	return c.DeleteRepository(ctx, id)
}

func (s *desktopService) SaveLayout(ctx context.Context, req apitypes.ScopeMatrixLayout) (apitypes.ScopeMatrixLayout, error) {
	c, err := s.client()
	if err != nil {
		return apitypes.ScopeMatrixLayout{}, err
	}
	return c.SetScopeMatrixLayout(ctx, req)
}

func (s *desktopService) SaveGrant(ctx context.Context, rule apitypes.ScopeRule) (apitypes.ScopeRule, error) {
	c, err := s.client()
	if err != nil {
		return apitypes.ScopeRule{}, err
	}
	return c.SaveScopeRule(ctx, rule)
}

func (s *desktopService) RemoveGrant(ctx context.Context, key string) error {
	c, err := s.client()
	if err != nil {
		return err
	}
	return c.DeleteScopeRule(ctx, key)
}

func (s *desktopService) SavePolicy(ctx context.Context, rule apitypes.PolicyRule) (apitypes.PolicyRule, error) {
	c, err := s.client()
	if err != nil {
		return apitypes.PolicyRule{}, err
	}
	return c.SavePolicyRule(ctx, rule)
}

func (s *desktopService) RemovePolicy(ctx context.Context, id string) error {
	c, err := s.client()
	if err != nil {
		return err
	}
	return c.DeletePolicyRule(ctx, id)
}

func (s *desktopService) PickRepository(ctx context.Context) (string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: mygo.CallerWindow(ctx), Title: i18n.T("ops.pick-local-repo"), Directory: true})
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return paths[0], nil
}
