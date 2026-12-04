//go:build !windows

package secrets

import "errors"

func DPAPI(_, _ string) (Backend, error) {
	return nil, errors.New("DPAPI 凭据存储仅支持 Windows")
}
