//go:build windows

package mount

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

func nullConfigPath() string {
	return "NUL"
}

func isDriveLetterMount(p string) bool {
	p = strings.TrimSpace(p)
	if len(p) == 2 && p[1] == ':' {
		c := p[0]
		return (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z')
	}
	if len(p) == 3 && p[1] == ':' && (p[2] == '\\' || p[2] == '/') {
		c := p[0]
		return (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z')
	}
	return false
}

// AvailableDriveLetters returns free Windows drive letters from Z: down to D:.
func AvailableDriveLetters() []string {
	var free []string
	for ch := byte('Z'); ch >= 'D'; ch-- {
		drive := string([]byte{ch, ':'})
		if _, err := os.Stat(drive + `\`); err != nil {
			free = append(free, drive)
		}
	}
	return free
}

func isProcessAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	p, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	// On Windows, FindProcess always succeeds; query via tasklist.
	_ = p
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "tasklist", "/FI", fmt.Sprintf("PID eq %d", pid), "/NH")
	configureSubprocess(cmd)
	out, err := cmd.Output()
	if err != nil {
		return false
	}
	return strings.Contains(string(out), strconv.Itoa(pid))
}

func terminateProcess(pid int) {
	if pid <= 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "taskkill", "/PID", strconv.Itoa(pid), "/T")
	configureSubprocess(cmd)
	_ = cmd.Run()
}

func killProcess(pid int) {
	if pid <= 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "taskkill", "/PID", strconv.Itoa(pid), "/T", "/F")
	configureSubprocess(cmd)
	_ = cmd.Run()
}

func unmountPath(ctx context.Context, mountPoint string, force bool) error {
	if strings.TrimSpace(mountPoint) == "" {
		return nil
	}
	uCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	args := []string{mountPoint}
	if force {
		args = []string{"-f", mountPoint}
	}
	if bin, err := exec.LookPath("umount.exe"); err == nil {
		cmd := exec.CommandContext(uCtx, bin, args...)
		configureSubprocess(cmd)
		if out, err := cmd.CombinedOutput(); err == nil {
			return nil
		} else {
			return fmt.Errorf("umount.exe: %s", strings.TrimSpace(string(out)))
		}
	}
	return nil
}

// OpenMountPoint opens the mounted drive or folder in Windows Explorer.
func OpenMountPoint(mountPoint string) error {
	if mountPoint == "" {
		return fmt.Errorf("挂载路径为空")
	}
	target := mountPoint
	if isDriveLetterMount(target) && len(target) == 2 {
		target += `\`
	}
	cmd := exec.Command("explorer.exe", target)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
