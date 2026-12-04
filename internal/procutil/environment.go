package procutil

import (
	"os"
	"runtime"
)

func ProcessEnvironment(extra map[string]string) []string {
	env := []string{}
	keys := []string{"PATH", "HOME", "TMPDIR", "TMP", "TEMP", "LANG", "SYSTEMROOT"}
	if runtime.GOOS == "windows" {
		keys = append(keys, "USERPROFILE", "APPDATA", "LOCALAPPDATA", "HOMEDRIVE", "HOMEPATH", "PATHEXT", "COMSPEC")
	}
	for _, key := range keys {
		if v, ok := os.LookupEnv(key); ok {
			env = append(env, key+"="+v)
		}
	}
	for k, v := range extra {
		env = append(env, k+"="+v)
	}
	return env
}
