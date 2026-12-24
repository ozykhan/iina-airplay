package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// An output directory belongs to whichever process holds the lock on its
// helper.lock. `serve` takes the lock before it touches the directory and
// keeps it until it exits; `stop` takes it only to sweep up. The pidfile just
// says whom to signal.
//
// The pidfile alone was not enough. `stop` and the next cast's `serve` both
// wait for the same old instance to exit, and when `serve` won, `stop` went on
// to delete the new cast's pidfile and first segments. That cast was then
// broken, and with no pidfile a later stop could not end it.
//
// A lock also cannot go stale: the kernel drops it when the holder dies, kill
// -9 included. The file itself is never deleted, because a process waiting on
// a deleted file would lock something nobody else can see.
const (
	pidName  = "helper.pid"
	lockName = "helper.lock"
)

// exitGrace is how long an instance gets to exit after SIGTERM before it is
// killed. A healthy one needs at most about 5s: up to 3s for ffmpeg (RunJob's
// stop) and 2s for a receiver that is mid-download (StartServer's shutdown).
var exitGrace = 6 * time.Second

const pollInterval = 50 * time.Millisecond

// errBusy reaches the sidebar, so it is worded for the user.
var errBusy = errors.New("the previous cast is still shutting down; try again in a moment")

func WritePidfile(path string) error {
	return os.WriteFile(path, []byte(strconv.Itoa(os.Getpid())), 0o644)
}

// readPid returns the pid in dir's pidfile, or 0 if there is none to signal.
func readPid(dir string) int {
	b, err := os.ReadFile(filepath.Join(dir, pidName))
	if err != nil {
		return 0
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil || pid <= 0 {
		return 0
	}
	return pid
}

func processAlive(pid int) bool {
	return pid > 0 && syscall.Kill(pid, 0) == nil
}

// tryLock takes dir's lock if it is free. The caller must keep release
// reachable for as long as it needs the lock: it holds the open file, and the
// lock goes when that file is closed or garbage collected.
func tryLock(dir string) (release func(), ok bool, err error) {
	f, err := os.OpenFile(filepath.Join(dir, lockName), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, false, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, false, nil
		}
		return nil, false, err
	}
	return func() { f.Close() }, true, nil
}

// waitGone waits for pid to exit. It covers helpers up to v0.4.3, which hold
// no lock: one can still be serving when the plugin is updated under it.
func waitGone(pid int, timeout time.Duration) {
	for deadline := time.Now().Add(timeout); processAlive(pid) && time.Now().Before(deadline); {
		time.Sleep(pollInterval)
	}
}

// Claim makes this process the owner of dir, ending whatever instance owns it
// now. The previous owner has swept its files and exited by the time Claim
// returns. Ownership lasts until release is called or the process exits.
func Claim(dir string) (release func(), err error) {
	signalled, killed := 0, false
	deadline := time.Now().Add(exitGrace)
	for first := true; ; first = false {
		release, ok, err := tryLock(dir)
		if err != nil {
			return nil, err
		}
		pid := readPid(dir)
		if ok {
			if first && processAlive(pid) {
				syscall.Kill(pid, syscall.SIGTERM)
				waitGone(pid, 3*time.Second)
			}
			os.Remove(filepath.Join(dir, pidName))
			return release, nil
		}
		// Read the pid on every pass: the owner can change while we wait,
		// when another cast that was also waiting gets in first.
		if processAlive(pid) && pid != signalled {
			syscall.Kill(pid, syscall.SIGTERM)
			signalled = pid
		}
		if time.Now().After(deadline) {
			if killed || !processAlive(pid) {
				return nil, errBusy
			}
			syscall.Kill(pid, syscall.SIGKILL)
			killed = true
			deadline = time.Now().Add(time.Second)
		}
		time.Sleep(pollInterval)
	}
}

// Stop ends the instance serving dir and sweeps what it left behind. If a new
// cast has claimed the directory by the time the old instance is gone, there
// is nothing left to sweep, and Stop touches nothing.
func Stop(dir string) error {
	pid := readPid(dir)
	if processAlive(pid) {
		syscall.Kill(pid, syscall.SIGTERM)
	}
	killed := false
	deadline := time.Now().Add(exitGrace)
	for first := true; ; first = false {
		release, ok, err := tryLock(dir)
		if errors.Is(err, fs.ErrNotExist) {
			return nil // no directory, so no cast
		}
		if err != nil {
			return err
		}
		if ok {
			defer release()
			if first {
				waitGone(pid, 3*time.Second)
			}
			// The instance sweeps its own files on SIGTERM. This is for one
			// that died without getting to it (kill -9).
			cleanOutDir(dir)
			if err := os.Remove(filepath.Join(dir, pidName)); err != nil && !os.IsNotExist(err) {
				return err
			}
			return nil
		}
		if !processAlive(pid) {
			return nil // the lock is a new cast's
		}
		if time.Now().After(deadline) {
			if killed {
				return errBusy
			}
			syscall.Kill(pid, syscall.SIGKILL)
			killed = true
			deadline = time.Now().Add(time.Second)
		}
		time.Sleep(pollInterval)
	}
}
