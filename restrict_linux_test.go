package main

import (
	"errors"
	"os"
	"os/exec"
	"runtime"
	"testing"

	"golang.org/x/sys/unix"
)

func TestWorkerIsolation(t *testing.T) {
	if os.Getenv("CHECK_WORKER") != "1" {
		exe, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.CommandContext(t.Context(), exe, "-test.run=^TestWorkerIsolation$")
		cmd.Env = []string{"CHECK_WORKER=1", "GOMAXPROCS=2"}
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		return
	}

	// Establish that the host allows both calls before installing the filter.
	probe := func(want error) {
		for _, kind := range []int{unix.SOCK_STREAM, unix.SOCK_DGRAM} {
			fd, err := unix.Socket(unix.AF_INET, kind, 0)
			if err == nil {
				unix.Close(fd)
			}
			if !errors.Is(err, want) {
				t.Errorf("socket %d: got %v, want %v", kind, err, want)
			}
		}
		f, err := os.Open("/")
		if err == nil {
			f.Close()
		}
		if !errors.Is(err, want) {
			t.Errorf("open: got %v, want %v", err, want)
		}
	}
	probe(nil)
	ready, check, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		close(ready)
		<-check
		probe(unix.EPERM)
		close(done)
	}()
	<-ready
	if err := restrictWorker(); err != nil {
		t.Fatal(err)
	}
	close(check)
	probe(unix.EPERM)
	<-done
}
