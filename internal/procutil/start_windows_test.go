package procutil

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func TestWindowsProcessJob(t *testing.T) {
	if mode := os.Getenv("MCP_GATEWAY_JOB_TEST"); mode != "" {
		if mode == "parent" {
			child := exec.Command(os.Args[0], "-test.run=^TestWindowsProcessJob$")
			child.Env = append(os.Environ(), "MCP_GATEWAY_JOB_TEST=child")
			child.Stdout = os.Stdout
			if err := child.Start(); err != nil {
				t.Fatal(err)
			}
			fmt.Println(child.Process.Pid)
			_ = child.Wait()
		} else {
			time.Sleep(time.Minute)
		}
		return
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestWindowsProcessJob$")
	cmd.Env = append(os.Environ(), "MCP_GATEWAY_JOB_TEST=parent")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	stop, err := Start(cmd)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	line, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	childPID, err := strconv.ParseUint(strings.TrimSpace(line), 10, 32)
	if err != nil {
		t.Fatal(err)
	}
	process, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(childPID))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = windows.CloseHandle(process) }()
	cancel()
	if err := cmd.Wait(); err == nil {
		t.Fatal("cancelled process succeeded")
	}
	if status, err := windows.WaitForSingleObject(process, 2000); err != nil || status != windows.WAIT_OBJECT_0 {
		t.Fatalf("descendant survived cancellation: status %d, %v", status, err)
	}
}
