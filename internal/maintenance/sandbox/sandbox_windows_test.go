package sandbox

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestWindowsDockerUsesLinuxContainerUser(t *testing.T) {
	p := Policy{Mode: "docker", Image: DefaultImage}
	path := filepath.Join(t.TempDir(), "工具 directory")
	args, err := p.dockerArgs(dockerRunOptions{Name: "test", Dir: path})
	if err != nil {
		t.Fatal(err)
	}
	if i := slices.Index(args, "--user"); i < 0 || args[i+1] != "1000:1000" {
		t.Fatalf("unexpected container account: %v", args)
	}
	if i := slices.Index(args, "--mount"); i < 0 || args[i+1] != "type=bind,src="+path+",dst=/job,readonly" {
		t.Fatalf("unexpected mount: %v", args)
	}
}
