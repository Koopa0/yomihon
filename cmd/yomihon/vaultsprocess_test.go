package main_test

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

func TestASecondYomihonHandsItsFolderToTheRunningOneAndVaultsListsBoth(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("a process on Windows cannot be sent an interrupt")
	}
	binary := buildYomihonBinary(t)
	home := t.TempDir()
	env := append(isolatedUserEnv(home), "PATH="+os.Getenv("PATH"))

	first, second := t.TempDir(), t.TempDir()
	for _, dir := range []string{first, second} {
		if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("# A vault\n\nHello.\n"), 0o600); err != nil { // #nosec G703 -- a file under t.TempDir
			t.Fatal(err)
		}
	}
	start := freeLoopbackPort(t)
	serving := slices.Concat(env, []string{"YOMIHON_PORT=" + strconv.Itoa(start)})

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	server := exec.CommandContext(ctx, binary, first) // #nosec G204 -- the binary this test built and a folder it made
	server.Env = serving
	stdout, err := server.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = server.Start(); err != nil {
		t.Fatal(err)
	}
	exited := make(chan struct{})
	var waited error
	go func() {
		waited = server.Wait()
		close(exited)
	}()
	t.Cleanup(func() {
		cancel()
		<-exited
	})

	line, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil {
		t.Fatalf("read the address: %v", err)
	}
	firstAddress := strings.TrimSpace(line)
	if want := "http://127.0.0.1:" + strconv.Itoa(start) + "/"; firstAddress != want {
		t.Fatalf("the first folder is at %s, want the starting port, %s", firstAddress, want)
	}
	go func() { _, _ = io.Copy(io.Discard, stdout) }() //nolint:errcheck // the process is stopped by the test

	// A second yomihon, asked for another folder while the first is running,
	// gives the folder to it and ends.
	exit, out, errOut := runYomihonBinary(t, binary, []string{second}, serving)
	secondAddress := strings.TrimSpace(out)
	if exit != 0 || !regexp.MustCompile(`^http://127\.0\.0\.1:\d+/$`).MatchString(secondAddress) || secondAddress == firstAddress {
		t.Fatalf("the second yomihon = exit %d, stdout %q, stderr %q; want 0 and an address of its own", exit, out, errOut)
	}

	exit, out, errOut = runYomihonBinary(t, binary, []string{"vaults", "--format", "json"}, env)
	var listed []struct{ Name, Path, Address string }
	if exit != 0 || json.Unmarshal([]byte(out), &listed) != nil || len(listed) != 2 {
		t.Fatalf("yomihon vaults = exit %d, stdout %q, stderr %q; want both vaults", exit, out, errOut)
	}
	addresses := map[string]bool{}
	for _, l := range listed {
		addresses[l.Address] = true
	}
	if !addresses[firstAddress] || !addresses[secondAddress] {
		t.Errorf("yomihon vaults lists %v, want %s and %s", addresses, firstAddress, secondAddress)
	}
	for _, address := range []string{firstAddress, secondAddress} {
		waitForPage(t, address)
	}

	// Removing a vault takes it out of the list at once and leaves the process
	// serving it until the process ends.
	if exit, _, errOut = runYomihonBinary(t, binary, []string{"vaults", "remove", second}, env); exit != 0 {
		t.Fatalf("yomihon vaults remove = exit %d, stderr %q", exit, errOut)
	}
	_, out, _ = runYomihonBinary(t, binary, []string{"vaults", "--format", "json"}, env)
	if err = json.Unmarshal([]byte(out), &listed); err != nil || len(listed) != 1 {
		t.Errorf("after the removal yomihon vaults lists %q, want one vault", out)
	}
	waitForPage(t, secondAddress)

	// An interrupt ends the process cleanly and frees every port it held.
	if err = server.Process.Signal(syscall.SIGINT); err != nil {
		t.Fatal(err)
	}
	select {
	case <-exited:
		if waited != nil {
			t.Errorf("an interrupted yomihon ended with %v, want a clean exit", waited)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("yomihon did not stop on an interrupt")
	}
	for _, address := range []string{firstAddress, secondAddress} {
		if _, err = (&net.Dialer{Timeout: time.Second}).DialContext(t.Context(), "tcp", strings.TrimSuffix(strings.TrimPrefix(address, "http://"), "/")); err == nil {
			t.Errorf("%s still answers after yomihon stopped", address)
		}
	}
	// A yomihon that is no longer running leaves the list for the next one.
	_, out, _ = runYomihonBinary(t, binary, []string{"vaults", "--format", "json"}, env)
	if err = json.Unmarshal([]byte(out), &listed); err != nil || len(listed) != 1 || listed[0].Path == "" {
		t.Errorf("after stopping, yomihon vaults lists %q, want the one vault left", out)
	}
}

// loopbackBlock hands each test that starts a process a block of ports of its
// own, below the ephemeral ports other tests' listeners are given and below the
// blocks the in-process tests use. The vaults a process serves take the ports
// above its starting one, and a port of the ephemeral range that has just been
// freed can be given to another test's listener before this one looks again.
var loopbackBlock atomic.Int32

// freeLoopbackPort is the starting port for a process a test starts, with the
// few above it left to that test alone, chosen from the process's own id so that
// two runs of these tests on one machine do not count up from the same port. The
// last port of the block is held until the test ends, which is how a run that
// does meet it knows the block is taken before looking at the rest of it.
func freeLoopbackPort(t *testing.T) int {
	t.Helper()
	const block = 8
	bind := func(port int) (net.Listener, error) {
		return (&net.ListenConfig{}).Listen(t.Context(), "tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	}
	for range 1000 {
		port := 10000 + block*((os.Getpid()+int(loopbackBlock.Add(1)))%1000)
		claim, err := bind(port + block - 1)
		if err != nil {
			continue
		}
		free := true
		for offset := range block - 1 {
			listener, bindErr := bind(port + offset)
			if bindErr != nil {
				free = false
				break
			}
			if err = listener.Close(); err != nil {
				t.Fatal(err)
			}
		}
		if !free {
			_ = claim.Close() //nolint:errcheck // the port is released either way
			continue
		}
		t.Cleanup(func() { _ = claim.Close() }) //nolint:errcheck // the port is released either way
		return port
	}
	t.Fatal("no block of ports is free for this test")
	return 0
}

// waitForPage waits until the address answers with a page that is not the one
// that says the vault is being read.
func waitForPage(t *testing.T, address string) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, address, http.NoBody)
		if err != nil {
			t.Fatal(err)
		}
		if resp, doErr := (&http.Client{Timeout: 5 * time.Second}).Do(req); doErr == nil {
			body, readErr := io.ReadAll(resp.Body)
			closeErr := resp.Body.Close()
			if readErr == nil && closeErr == nil && resp.StatusCode == http.StatusOK && !strings.Contains(string(body), "data-scanning") {
				return
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s never answered with a page", address)
		}
		time.Sleep(25 * time.Millisecond)
	}
}
