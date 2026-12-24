package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
	"time"
)

// sleeper starts a process for a pidfile to name, reaped as soon as it exits,
// the way IINA reaps its helpers: kill(pid, 0) still succeeds on a zombie.
func sleeper(t *testing.T) (pid int, exited <-chan struct{}) {
	t.Helper()
	cmd := exec.Command("/bin/sleep", "30")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { cmd.Wait(); close(done) }()
	t.Cleanup(func() { cmd.Process.Kill(); <-done })
	return cmd.Process.Pid, done
}

func writePid(t *testing.T, dir string, pid int) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, pidName), []byte(strconv.Itoa(pid)), 0o644); err != nil {
		t.Fatal(err)
	}
}

func mustLock(t *testing.T, dir string) func() {
	t.Helper()
	release, ok, err := tryLock(dir)
	if err != nil || !ok {
		t.Fatalf("tryLock = %v, %v; want the lock", ok, err)
	}
	return release
}

func TestClaimEmptyDir(t *testing.T) {
	dir := t.TempDir()
	release, err := Claim(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := tryLock(dir); ok {
		t.Fatal("the directory is still up for grabs after Claim")
	}
	release()
	mustLock(t, dir)()
}

func TestClaimRemovesStalePidfile(t *testing.T) {
	dir := t.TempDir()
	writePid(t, dir, 999999) // beyond macOS pid range
	release, err := Claim(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if _, err := os.Stat(filepath.Join(dir, pidName)); !os.IsNotExist(err) {
		t.Fatal("stale pidfile not removed")
	}
}

// Helpers up to v0.4.3 hold no lock. One can still be serving when the plugin
// is updated, so a pidfile naming a live process counts even with the lock free.
func TestClaimEndsInstanceWithoutLock(t *testing.T) {
	dir := t.TempDir()
	pid, exited := sleeper(t)
	writePid(t, dir, pid)
	release, err := Claim(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	select {
	case <-exited:
	case <-time.After(time.Second):
		t.Fatal("predecessor still alive after Claim")
	}
}

func TestStopWithoutADirectoryIsNoop(t *testing.T) {
	if err := Stop(filepath.Join(t.TempDir(), "never-created")); err != nil {
		t.Fatal(err)
	}
}

// The race itself, with its outcome fixed: the instance being stopped is gone,
// and the next cast took the directory before Stop could. Its pidfile and
// segments are not Stop's to delete.
func TestStopLeavesTheNextCastAlone(t *testing.T) {
	dir := t.TempDir()
	old, exited := sleeper(t)
	writePid(t, dir, old)
	defer mustLock(t, dir)() // the next cast
	seg := filepath.Join(dir, "seg_0000.m4s")
	if err := os.WriteFile(seg, []byte("new cast"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Stop(dir); err != nil {
		t.Fatal(err)
	}
	select {
	case <-exited:
	default:
		t.Fatal("Stop returned with the old instance still running")
	}
	for _, f := range []string{seg, filepath.Join(dir, pidName)} {
		if _, err := os.Stat(f); err != nil {
			t.Errorf("Stop deleted the next cast's %s", filepath.Base(f))
		}
	}
}

// An instance that never reacts to SIGTERM still has to go, or it would keep
// the directory from every later cast. SIGSTOP makes a real one unresponsive.
func TestUnresponsiveInstanceIsKilled(t *testing.T) {
	bin := buildHelper(t)
	grace := exitGrace
	exitGrace = 300 * time.Millisecond
	t.Cleanup(func() { exitGrace = grace })
	for name, end := range map[string]func(string) error{
		"Stop": Stop,
		"Claim": func(dir string) error {
			release, err := Claim(dir)
			if err == nil {
				release()
			}
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			out := t.TempDir()
			cmd, stdout := startServe(t, bin, out, castingStub(t, out, "echo progress=end\nexit 0"), os.Getpid())
			waitReady(t, stdout, 15*time.Second)
			cmd.Process.Signal(syscall.SIGSTOP)
			if err := end(out); err != nil {
				t.Fatal(err)
			}
			waitExit(t, cmd, time.Second)
			mustLock(t, out)()
		})
	}
}

// Stop then Start in the sidebar runs `stop` and `serve` side by side, both
// waiting for the old instance. The new cast must come out whole: files and
// pidfile there, and a later stop must end it. The old instance is made slow
// to exit so the two always overlap, and the start is offset by a few
// different amounts because the outcome used to depend on whose poll came
// first.
func TestRecastDuringStop(t *testing.T) {
	bin := buildHelper(t)
	for _, offset := range []int{10, 25, 40, 55, 70, 85} {
		t.Run(fmt.Sprintf("start %dms after stop", offset), func(t *testing.T) {
			t.Parallel()
			out := t.TempDir()
			stub := castingStub(t, out, "trap 'sleep 0.5; exit 0' TERM\nsleep 60 &\nwait")
			old, oldOut := startServe(t, bin, out, stub, os.Getpid())
			waitReady(t, oldOut, 15*time.Second)
			reaped := make(chan struct{})
			go func() { old.Wait(); close(reaped) }() // at once, as IINA does

			stop := exec.Command(bin, "stop", "-out", out)
			if err := stop.Start(); err != nil {
				t.Fatal(err)
			}
			time.Sleep(time.Duration(offset) * time.Millisecond)
			next, nextOut := startServe(t, bin, out, stub, os.Getpid())
			waitReady(t, nextOut, 15*time.Second)
			if err := stop.Wait(); err != nil {
				t.Fatalf("stop: %v", err)
			}
			<-reaped

			for _, f := range append([]string{pidName}, castFiles...) {
				if _, err := os.Stat(filepath.Join(out, f)); err != nil {
					t.Errorf("the new cast lost %s", f)
				}
			}
			if err := exec.Command(bin, "stop", "-out", out).Run(); err != nil {
				t.Fatalf("second stop: %v", err)
			}
			waitExit(t, next, 2*time.Second)
			assertSwept(t, out)
		})
	}
}
