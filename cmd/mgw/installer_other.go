//go:build !windows

package main

func runInstallerCommand(_ []string) (bool, error) { return false, nil }
