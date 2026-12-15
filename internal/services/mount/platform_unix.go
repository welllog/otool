//go:build !windows

package mount

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"syscall"
	"time"
)

func nullConfigPath() string {
	return "/dev/null"
}

func isDriveLetterMount(p string) bool {
	return false
}

// AvailableDriveLetters returns nil on Unix platforms (mounts use directory paths).
func AvailableDriveLetters() []string {
	return nil
}

func isProcessAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || err == syscall.EPERM
}

func terminateProcess(pid int) {
	if pid <= 0 {
		return
	}
	_ = syscall.Kill(-pid, syscall.SIGTERM)
	_ = syscall.Kill(pid, syscall.SIGTERM)
}

func killProcess(pid int) {
	if pid <= 0 {
		return
	}
	_ = syscall.Kill(-pid, syscall.SIGKILL)
	_ = syscall.Kill(pid, syscall.SIGKILL)
}

func unmountPath(ctx context.Context, mountPoint string, force bool) error {
	if strings.TrimSpace(mountPoint) == "" {
		return nil
	}
	uCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	var attempts [][]string
	if runtime.GOOS == "darwin" {
		if force {
			attempts = [][]string{
				{"diskutil", "unmount", "force", mountPoint},
				{"umount", "-f", mountPoint},
			}
		} else {
			attempts = [][]string{
				{"diskutil", "unmount", mountPoint},
				{"umount", mountPoint},
			}
		}
	} else {
		if force {
			attempts = [][]string{
				{"fusermount3", "-uz", mountPoint},
				{"fusermount", "-uz", mountPoint},
				{"umount", "-l", mountPoint},
			}
		} else {
			attempts = [][]string{
				{"fusermount3", "-u", mountPoint},
				{"fusermount", "-u", mountPoint},
				{"umount", mountPoint},
			}
		}
	}

	var lastErr error
	for _, argv := range attempts {
		bin, err := exec.LookPath(argv[0])
		if err != nil {
			continue
		}
		cmd := exec.CommandContext(uCtx, bin, argv[1:]...)
		configureSubprocess(cmd)
		out, err := cmd.CombinedOutput()
		if err == nil {
			return nil
		}
		msg := strings.TrimSpace(string(out))
		if msg != "" {
			lastErr = fmt.Errorf("%s: %s", argv[0], msg)
		} else {
			lastErr = fmt.Errorf("%s: %w", argv[0], err)
		}
	}
	return lastErr
}

// OpenMountPoint opens the mounted directory in the OS file manager.
func OpenMountPoint(mountPoint string) error {
	if mountPoint == "" {
		return fmt.Errorf("挂载路径为空")
	}
	if _, err := os.Stat(mountPoint); err != nil {
		return fmt.Errorf("挂载目录不可访问: %w", err)
	}
	var cmd *exec.Cmd
	if runtime.GOOS == "darwin" {
		cmd = exec.Command("open", mountPoint)
	} else {
		cmd = exec.Command("xdg-open", mountPoint)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
