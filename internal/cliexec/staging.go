package cliexec

import (
	"path/filepath"

	"github.com/DengNaichen/mcp-gateway/core/fault"
)

func makeRunDir(dataDir string) (string, error) {
	path, err := filepath.Abs(dataDir)
	if err == nil {
		path, err = filepath.EvalSymlinks(path)
	}
	if err != nil || dataDir == "" {
		return "", fault.New(fault.Internal, "Could not resolve the gateway data directory", nil)
	}
	file, err := openNoFollow(path)
	if err != nil {
		return "", fault.New(fault.Internal, "Could not open the gateway data directory", nil)
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil || !info.IsDir() || !isPrivateDataDir(file, info) {
		return "", fault.New(fault.Internal, privateDataDirError, nil)
	}

	runDir, err := createRunDir(path)
	if err != nil {
		return "", fault.New(fault.Internal, "Could not create the GitHub CLI working directory", nil)
	}
	return runDir, nil
}
