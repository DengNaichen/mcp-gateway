package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"unsafe"

	"github.com/DengNaichen/mcp-gateway/internal/buildinfo"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func runInstallerCommand(args []string) (bool, error) {
	if len(args) != 1 || (args[0] != "__installer-add-path" && args[0] != "__installer-remove-path") {
		return false, nil
	}
	exe, err := os.Executable()
	if err != nil {
		return true, err
	}
	dir := filepath.Dir(exe)
	if strings.ContainsRune(dir, ';') {
		return true, errors.New("cannot insert an installation directory containing a semicolon into PATH")
	}
	return true, updateUserPath(dir, args[0] == "__installer-add-path")
}

func updateUserPath(dir string, install bool) error {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return err
	}
	name, err := windows.UTF16PtrFromString("Global\\MCPGateway.UserPath." + user.User.Sid.String())
	if err != nil {
		return err
	}
	mutex, err := windows.CreateMutex(nil, false, name)
	if err != nil && !errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		return err
	}
	defer func() { _ = windows.CloseHandle(mutex) }()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	result, err := windows.WaitForSingleObject(mutex, 10000)
	if err != nil {
		return err
	}
	if result != windows.WAIT_OBJECT_0 && result != windows.WAIT_ABANDONED {
		return fmt.Errorf("could not lock the Windows user PATH: wait status %d", result)
	}
	defer func() { _ = windows.ReleaseMutex(mutex) }()

	env, _, err := registry.CreateKey(registry.CURRENT_USER, "Environment", registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer func() { _ = env.Close() }()
	receipt, _, err := registry.CreateKey(registry.CURRENT_USER, "Software\\"+buildinfo.Current().Identifier, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer func() { _ = receipt.Close() }()

	raw, kind, err := env.GetStringValue("Path")
	if err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	previous, _, err := receipt.GetStringValue("ManagedCLIPath")
	if err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	writePath := func(value string) error {
		if value == raw {
			return nil
		}
		var err error
		if kind == registry.SZ {
			err = env.SetStringValue("Path", value)
		} else {
			err = env.SetExpandStringValue("Path", value)
		}
		if err == nil {
			raw = value
			broadcastEnvironmentChange()
		}
		return err
	}
	if install && previous != "" && !samePathEntry(previous, dir) {
		// Remove the old entry before transferring ownership. A retry still
		// knows which entry to remove if the installer stops during the move.
		next, _ := reconcileUserPath(raw, previous, previous, false)
		if err := writePath(next); err != nil {
			return err
		}
	}
	next, owned := reconcileUserPath(raw, previous, dir, install)
	// Record an add before writing PATH so an interrupted install can retry
	// or clean up a value it already appended.
	if owned != "" && owned != previous {
		if err := receipt.SetStringValue("ManagedCLIPath", owned); err != nil {
			return err
		}
	}
	if err := writePath(next); err != nil {
		return err
	}
	if owned == "" && previous != "" {
		return receipt.DeleteValue("ManagedCLIPath")
	}
	return nil
}

func reconcileUserPath(raw, previous, dir string, install bool) (value, owned string) {
	if !install && (previous == "" || !samePathEntry(previous, dir)) {
		return raw, previous
	}
	entries := splitUserPath(raw)
	if previous != "" && (!install || !samePathEntry(previous, dir)) {
		entries = slices.DeleteFunc(entries, func(entry string) bool { return samePathEntry(entry, previous) })
		previous = ""
	}
	if install && !slices.ContainsFunc(entries, func(entry string) bool {
		expanded, err := registry.ExpandString(entry)
		return samePathEntry(entry, dir) || (err == nil && samePathEntry(expanded, dir))
	}) {
		entries = append(entries, dir)
		previous = dir
	}
	return strings.Join(entries, ";"), previous
}

func samePathEntry(entry, dir string) bool {
	return strings.EqualFold(filepath.Clean(strings.Trim(strings.TrimSpace(entry), "\"")), filepath.Clean(dir))
}

// Preserve untouched entries, including registry substitutions and quoted semicolons.
func splitUserPath(raw string) []string {
	if raw == "" {
		return nil
	}
	var entries []string
	quoted, start := false, 0
	for i, ch := range raw {
		switch ch {
		case '"':
			quoted = !quoted
		case ';':
			if !quoted {
				entries = append(entries, raw[start:i])
				start = i + 1
			}
		}
	}
	return append(entries, raw[start:])
}

func broadcastEnvironmentChange() {
	const broadcast = 0xffff
	const settingChange = 0x001a
	const abortIfHung = 0x0002
	send := windows.NewLazySystemDLL("user32.dll").NewProc("SendMessageTimeoutW")
	environment, _ := windows.UTF16PtrFromString("Environment")
	_, _, _ = send.Call(broadcast, settingChange, 0, uintptr(unsafe.Pointer(environment)), abortIfHung, 1000, 0) //nolint:gosec // Win32 API takes the address of the UTF-16 setting name
}
