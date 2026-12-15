//go:build windows

package mount

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
)

func configureSubprocess(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow: true,
	}
}

func detectPlatformMountDeps(ctx context.Context, status *SidecarStatus) {
	status.WinFspInstallerPath = LocateWinFspInstaller()
	status.WinFspInstalled = isWinFspInstalled(ctx)
	status.FUSEAvailable = status.WinFspInstalled

	if _, err := exec.LookPath("mount.exe"); err == nil {
		status.NFSMountAvailable = true
	} else if sysRoot := os.Getenv("SystemRoot"); sysRoot != "" {
		if _, err := os.Stat(filepath.Join(sysRoot, "System32", "mount.exe")); err == nil {
			status.NFSMountAvailable = true
		}
	}
}

func isWinFspInstalled(ctx context.Context) bool {
	candidates := []string{
		`C:\Program Files (x86)\WinFsp\bin\winfsp-x64.dll`,
		`C:\Program Files\WinFsp\bin\winfsp-x64.dll`,
		`C:\Program Files (x86)\WinFsp\bin\winfsp-a64.dll`,
		`C:\Program Files\WinFsp\bin\winfsp-a64.dll`,
	}
	for _, p := range candidates {
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return true
		}
	}

	probeCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	for _, key := range []string{
		`HKLM\SOFTWARE\WinFsp`,
		`HKLM\SOFTWARE\WOW6432Node\WinFsp`,
	} {
		cmd := exec.CommandContext(probeCtx, "reg", "query", key)
		configureSubprocess(cmd)
		if err := cmd.Run(); err == nil {
			return true
		}
	}
	return false
}

// LaunchWinFspInstaller opens the bundled winfsp.msi using msiexec.
func LaunchWinFspInstaller(msiPath string) error {
	cmd := exec.Command("msiexec", "/i", msiPath)
	return cmd.Start()
}
