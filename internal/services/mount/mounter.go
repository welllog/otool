package mount

import (
	"context"
	"os/exec"
	"sync"
)

// MountHandle represents an active mount. For rclone it tracks the running
// child process and optional local RC endpoint; for native NFS mounts Cmd is nil.
type MountHandle struct {
	ProfileID  string
	MountPoint string
	Engine     string
	PID        int
	Cmd        *exec.Cmd
	Done       <-chan error
	RCAddr     string
	RCUser     string
	RCPass     string
	GIOURI     string
}

// Mounter is the unified interface for rclone-backed and native mount engines.
type Mounter interface {
	TestConnection(ctx context.Context, p MountProfile) error
	Mount(ctx context.Context, p MountProfile, onLog func(line string)) (*MountHandle, error)
	Unmount(ctx context.Context, handle *MountHandle) error
	ForceUnmount(ctx context.Context, mountPoint string, pid int) error
}

// logRing keeps the most recent N log lines safely across goroutines.
type logRing struct {
	mu    sync.Mutex
	limit int
	lines []string
}

func newLogRing(limit int) *logRing {
	if limit <= 0 {
		limit = 100
	}
	return &logRing{
		limit: limit,
		lines: make([]string, 0, limit),
	}
}

func (r *logRing) Add(line string) {
	if line == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.lines) >= r.limit {
		copy(r.lines, r.lines[1:])
		r.lines[len(r.lines)-1] = line
		return
	}
	r.lines = append(r.lines, line)
}

func (r *logRing) Snapshot() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]string, len(r.lines))
	copy(out, r.lines)
	return out
}

func (r *logRing) Clear() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lines = r.lines[:0]
}
