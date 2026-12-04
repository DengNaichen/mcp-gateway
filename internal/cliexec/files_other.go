//go:build !unix && !windows

package cliexec

import (
	"errors"
	"os"
)

const privateDataDirError = "GitHub CLI requires a private gateway-owned data directory"

func openNoFollow(string) (*os.File, error) { return nil, errors.ErrUnsupported }

func isPrivateDataDir(*os.File, os.FileInfo) bool { return false }

func createRunDir(string) (string, error) { return "", errors.ErrUnsupported }

func executableName(name string) string { return name }

func isExecutable(string, os.FileInfo) bool { return false }

func isSealedExecutable(os.FileInfo) bool { return false }

func platformEnvironment(_, _, _ string) []string { return nil }

func sealDirectory(string) (func(), error) { return nil, errors.ErrUnsupported }
