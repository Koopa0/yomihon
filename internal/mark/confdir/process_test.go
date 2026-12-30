package confdir

import (
	"os"
	"os/exec"
	"testing"
)

func TestProcessAliveKnowsThisProcessAndOneThatEnded(t *testing.T) {
	t.Parallel()
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^$") // #nosec G204 G702 -- this test binary, run again so that it ends at once
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	// On Windows a process whose handle someone holds keeps its id once it ended.
	held, err := os.FindProcess(cmd.Process.Pid)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Release() //nolint:errcheck // the test is over
	if err = cmd.Wait(); err != nil {
		t.Fatal(err)
	}
	for pid, want := range map[int]bool{os.Getpid(): true, cmd.Process.Pid: false, 0: false, -1: false} {
		if got := ProcessAlive(pid); got != want {
			t.Errorf("ProcessAlive(%d) = %t, want %t", pid, got, want)
		}
	}
}
