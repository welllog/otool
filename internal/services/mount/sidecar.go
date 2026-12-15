package mount

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const (
	RcloneSourceCustom  = "custom"
	RcloneSourceBundled = "bundled"
	RcloneSourcePath    = "path"
)

// SidecarStatus summarizes local mount engine availability on the current OS.
type SidecarStatus struct {
	Platform            string
	RcloneFound         bool
	RclonePath          string
	RcloneSource        string
	RcloneVersion       string
	RcloneError         string
	WinFspInstalled     bool
	WinFspInstallerPath string
	FUSEAvailable       bool
	NFSMountAvailable   bool
}

// RcloneReady reports whether rclone-backed mounts can run on the current platform.
func (s SidecarStatus) RcloneReady() bool {
	if !s.RcloneFound {
		return false
	}
	switch s.Platform {
	case "windows":
		return s.WinFspInstalled
	case "linux":
		return s.FUSEAvailable
	default: // darwin uses rclone nfsmount
		return s.NFSMountAvailable
	}
}

type sidecarLocatorDeps struct {
	goos     string
	exePath  func() (string, error)
	stat     func(string) (os.FileInfo, error)
	lookPath func(string) (string, error)
}

func defaultLocatorDeps() sidecarLocatorDeps {
	return sidecarLocatorDeps{
		goos:     runtime.GOOS,
		exePath:  os.Executable,
		stat:     os.Stat,
		lookPath: exec.LookPath,
	}
}

// LocateRclone resolves the rclone binary using the platform priority chain:
// custom path -> bundled sidecar -> system PATH.
func LocateRclone(customPath string) (path string, source string) {
	return locateRcloneWith(customPath, defaultLocatorDeps())
}

func locateRcloneWith(customPath string, deps sidecarLocatorDeps) (string, string) {
	isExecutableFile := func(p string) bool {
		if p == "" {
			return false
		}
		info, err := deps.stat(p)
		if err != nil || info.IsDir() {
			return false
		}
		return true
	}

	if cp := strings.TrimSpace(customPath); cp != "" {
		if isExecutableFile(cp) {
			return cp, RcloneSourceCustom
		}
	}

	binName := "rclone"
	if deps.goos == "windows" {
		binName = "rclone.exe"
	}

	if exe, err := deps.exePath(); err == nil && exe != "" {
		exeDir := filepath.Dir(exe)
		var candidates []string
		switch deps.goos {
		case "darwin":
			// Inside otool.app/Contents/MacOS/otool -> ../Resources/rclone
			candidates = append(candidates,
				filepath.Join(exeDir, "..", "Resources", binName),
				filepath.Join(exeDir, "bin", binName),
				filepath.Join(exeDir, binName),
			)
		default:
			candidates = append(candidates,
				filepath.Join(exeDir, "bin", binName),
				filepath.Join(exeDir, binName),
			)
		}
		for _, cand := range candidates {
			cleaned := filepath.Clean(cand)
			if isExecutableFile(cleaned) {
				return cleaned, RcloneSourceBundled
			}
		}
	}

	if found, err := deps.lookPath(binName); err == nil && found != "" {
		return found, RcloneSourcePath
	}

	return "", ""
}

// LocateWinFspInstaller looks for a bundled winfsp.msi next to the executable.
func LocateWinFspInstaller() string {
	return locateWinFspInstallerWith(defaultLocatorDeps())
}

func locateWinFspInstallerWith(deps sidecarLocatorDeps) string {
	if deps.goos != "windows" {
		return ""
	}
	exe, err := deps.exePath()
	if err != nil || exe == "" {
		return ""
	}
	exeDir := filepath.Dir(exe)
	for _, cand := range []string{
		filepath.Join(exeDir, "bin", "winfsp.msi"),
		filepath.Join(exeDir, "winfsp.msi"),
	} {
		cleaned := filepath.Clean(cand)
		if info, err := deps.stat(cleaned); err == nil && !info.IsDir() {
			return cleaned
		}
	}
	return ""
}

// DetectEnvironment inspects rclone and OS-specific mount dependencies.
func DetectEnvironment(ctx context.Context, customRclonePath string) SidecarStatus {
	status := SidecarStatus{
		Platform: runtime.GOOS,
	}

	rclonePath, source := LocateRclone(customRclonePath)
	if rclonePath != "" {
		status.RclonePath = rclonePath
		status.RcloneSource = source
		ver, err := probeRcloneVersion(ctx, rclonePath)
		if err != nil {
			status.RcloneError = err.Error()
		} else {
			status.RcloneFound = true
			status.RcloneVersion = ver
		}
	}

	detectPlatformMountDeps(ctx, &status)
	return status
}

func probeRcloneVersion(ctx context.Context, rclonePath string) (string, error) {
	probeCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	cmd := exec.CommandContext(probeCtx, rclonePath, "version")
	configureSubprocess(cmd)
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return parseRcloneVersion(string(out)), nil
}

func parseRcloneVersion(output string) string {
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if strings.HasPrefix(strings.ToLower(line), "rclone ") {
			return strings.TrimSpace(line[len("rclone "):])
		}
		return line
	}
	return ""
}
