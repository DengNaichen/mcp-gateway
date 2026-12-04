package procutil

import "os/exec"

// Run starts a configured command with platform process-tree cleanup.
func Run(cmd *exec.Cmd) error {
	stop, err := Start(cmd)
	if err != nil {
		return err
	}
	defer stop()
	return cmd.Wait()
}
