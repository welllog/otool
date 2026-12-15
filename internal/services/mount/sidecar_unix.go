//go:build !windows

package mount

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"syscall"
)

func configureSubprocess(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Setpgid: true,
	}
}

func detectPlatformMountDeps(_ context.Context, status *SidecarStatus) {
	switch runtime.GOOS {
	case "darwin":
		if _, err := exec.LookPath("mount_nfs"); err == nil {
			status.NFSMountAvailable = true
		} else if _, err := os.Stat("/sbin/mount_nfs"); err == nil {
			status.NFSMountAvailable = true
		}
		// macOS rclone mounts rely on built-in nfsmount (no macFUSE required).
		status.FUSEAvailable = status.NFSMountAvailable
	case "linux":
		if _, err := os.Stat("/dev/fuse"); err == nil {
			if _, err := exec.LookPath("fusermount3"); err == nil {
				status.FUSEAvailable = true
			} else if _, err := exec.LookPath("fusermount"); err == nil {
				status.FUSEAvailable = true
			}
		}
		if _, err := exec.LookPath("gio"); err == nil {
			status.NFSMountAvailable = true
		} else if _, err := exec.LookPath("mount.nfs"); err == nil {
			status.NFSMountAvailable = true
		} else if _, err := os.Stat("/sbin/mount.nfs"); err == nil {
			status.NFSMountAvailable = true
		}
	}
}

// LaunchWinFspInstaller is only supported on Windows.
func LaunchWinFspInstaller(_ string) error {
	return nil
}
