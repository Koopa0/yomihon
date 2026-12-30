package vaults

import (
	"errors"
	"os"
	"os/exec"
	"testing"
	"time"
)

func TestAnInstanceIsRunningWhileItsProcessIs(t *testing.T) {
	t.Parallel()
	s := storeIn(t, t.TempDir())
	if _, ok := s.Running(); ok {
		t.Error("an instance was running with no file")
	}
	ended := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^$") // #nosec G204 G702 -- this test binary, run again so that it ends at once
	if err := ended.Run(); err != nil {
		t.Fatal(err)
	}
	if err := s.WriteInstance(Instance{PID: ended.ProcessState.Pid(), Port: 8800, Started: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if in, ok := s.Running(); ok {
		t.Errorf("a crashed process's record reads as running: %+v", in)
	}

	if err := s.WriteInstance(Instance{PID: os.Getpid(), Port: 8801, Started: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if err := s.RemoveInstance(os.Getpid() + 1); err != nil {
		t.Fatal(err)
	}
	if in, ok := s.Running(); !ok || in.PID != os.Getpid() || in.Port != 8801 {
		t.Errorf("Running = %+v, %t; want this process on 8801, whose record another cannot remove", in, ok)
	}
	for range 2 {
		if err := s.RemoveInstance(os.Getpid()); err != nil {
			t.Fatal(err)
		}
		if _, err := s.ReadInstance(); !errors.Is(err, ErrNoInstance) {
			t.Fatalf("after its own record was removed ReadInstance = %v, want ErrNoInstance", err)
		}
	}
}

func TestAnInstanceFileNothingCouldHaveWrittenIsNoInstance(t *testing.T) {
	t.Parallel()
	for _, content := range []string{"yomihon is running", `{"pid":0,"port":8800}`, `{"pid":1,"port":0}`, `{"pid":1,"port":70000}`} {
		s := storeIn(t, t.TempDir())
		writeFile(t, s, instanceFile, content)
		if in, err := s.ReadInstance(); !errors.Is(err, ErrNoInstance) {
			t.Errorf("%s: ReadInstance = %+v, %v; want ErrNoInstance", content, in, err)
		}
	}
}
