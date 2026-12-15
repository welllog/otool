package mount

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

type noInteractiveAuthKey struct{}

func withNoInteractiveAuth(ctx context.Context) context.Context {
	return context.WithValue(ctx, noInteractiveAuthKey{}, true)
}

func isNoInteractiveAuth(ctx context.Context) bool {
	v, _ := ctx.Value(noInteractiveAuthKey{}).(bool)
	return v
}

// NFSMounter mounts remote NFS exports using OS-native mount utilities because
// rclone does not ship an NFS client backend.
type NFSMounter struct {
	goos     string
	geteuid  func() int
	lookPath func(string) (string, error)
}

func NewNFSMounter() *NFSMounter {
	return &NFSMounter{
		goos:     runtime.GOOS,
		geteuid:  os.Geteuid,
		lookPath: exec.LookPath,
	}
}

func (m *NFSMounter) isRoot() bool {
	if m.geteuid == nil {
		return false
	}
	return m.geteuid() == 0
}

func (m *NFSMounter) findBin(name string) (string, error) {
	if m.lookPath != nil {
		return m.lookPath(name)
	}
	return exec.LookPath(name)
}

func (m *NFSMounter) TestConnection(ctx context.Context, p MountProfile) error {
	p.Normalize()
	if err := p.Validate(); err != nil {
		return err
	}

	addr := net.JoinHostPort(p.NFS.Host, "2049")
	d := net.Dialer{Timeout: 5 * time.Second}
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("无法连接 NFS 服务器 %s: %w", addr, err)
	}
	_ = conn.Close()
	return nil
}

func buildNFSURI(host, exportPath string) (string, error) {
	if strings.ContainsAny(host, "\"'\r\n\\ ") || strings.ContainsAny(exportPath, "\"'\r\n\\") {
		return "", fmt.Errorf("NFS 地址或导出路径包含非法字符")
	}
	if strings.Contains(host, ":") && !strings.HasPrefix(host, "[") {
		host = "[" + host + "]"
	}
	cleanExport := "/" + strings.TrimLeft(exportPath, "/")
	return "nfs" + "://" + host + cleanExport, nil
}

func (m *NFSMounter) Mount(ctx context.Context, p MountProfile, onLog func(line string)) (*MountHandle, error) {
	p.Normalize()
	if err := p.Validate(); err != nil {
		return nil, err
	}

	// Non-root Linux: prefer GVFS user-space `gio mount` when available.
	if m.goos == "linux" && !m.isRoot() {
		if gioBin, err := m.findBin("gio"); err == nil {
			return m.mountLinuxUserNFS(ctx, gioBin, p, onLog)
		}
	}

	if !isDriveLetterMount(p.MountPoint) {
		if err := os.MkdirAll(p.MountPoint, 0755); err != nil {
			return nil, fmt.Errorf("创建本地挂载目录失败: %w", err)
		}
	}

	bin, args, err := m.buildMountCommand(p)
	if err != nil {
		return nil, err
	}

	// Non-root macOS: use native /sbin/mount_nfs via macOS administrator authorization
	// so resvport, vers=4, rdonly, extra options, and custom local mount points all work.
	if m.goos == "darwin" && !m.isRoot() {
		return m.mountDarwinPrivilegedNFS(ctx, p, bin, args, onLog)
	}

	if onLog != nil {
		onLog(fmt.Sprintf("执行原生 NFS 挂载: %s %s", bin, strings.Join(args, " ")))
	}

	mCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	cmd := exec.CommandContext(mCtx, bin, args...)
	configureSubprocess(cmd)
	out, err := cmd.CombinedOutput()
	if msg := strings.TrimSpace(string(out)); msg != "" && onLog != nil {
		onLog(msg)
	}
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg != "" {
			return nil, fmt.Errorf("NFS 挂载失败: %s", firstMeaningfulLine(msg))
		}
		return nil, fmt.Errorf("NFS 挂载失败: %w", err)
	}

	return &MountHandle{
		ProfileID:  p.ID,
		MountPoint: p.MountPoint,
		Engine:     EngineNative,
	}, nil
}

func shellQuote(arg string) string {
	return "'" + strings.ReplaceAll(arg, "'", `'\''`) + "'"
}

func buildPrivilegedAppleScript(bin string, args []string) (string, error) {
	parts := make([]string, 0, len(args)+1)
	for _, a := range append([]string{bin}, args...) {
		if strings.ContainsAny(a, "\r\n\x00") {
			return "", fmt.Errorf("挂载参数包含非法控制字符")
		}
		parts = append(parts, shellQuote(a))
	}
	shellCmd := strings.Join(parts, " ")
	escaped := strings.ReplaceAll(shellCmd, `\`, `\\`)
	escaped = strings.ReplaceAll(escaped, `"`, `\"`)
	return fmt.Sprintf(`do shell script "%s" with administrator privileges`, escaped), nil
}

func (m *NFSMounter) mountDarwinPrivilegedNFS(ctx context.Context, p MountProfile, bin string, args []string, onLog func(line string)) (*MountHandle, error) {
	script, err := buildPrivilegedAppleScript(bin, args)
	if err != nil {
		return nil, err
	}
	if onLog != nil {
		onLog(fmt.Sprintf("通过 macOS 管理员授权执行原生 NFS 挂载: %s %s", bin, strings.Join(args, " ")))
	}

	mCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()

	cmd := exec.CommandContext(mCtx, "osascript", "-e", script)
	configureSubprocess(cmd)
	out, err := cmd.CombinedOutput()
	trimmed := strings.TrimSpace(string(out))
	if trimmed != "" && onLog != nil {
		onLog(trimmed)
	}
	if err != nil {
		if strings.Contains(trimmed, "(-128)") {
			return nil, fmt.Errorf("已取消管理员授权")
		}
		if trimmed != "" {
			return nil, fmt.Errorf("macOS NFS 挂载失败: %s", firstMeaningfulLine(trimmed))
		}
		return nil, fmt.Errorf("macOS NFS 挂载失败: %w", err)
	}

	if onLog != nil {
		onLog("macOS NFS 挂载成功: " + p.MountPoint)
	}

	return &MountHandle{
		ProfileID:  p.ID,
		MountPoint: p.MountPoint,
		Engine:     EngineNative,
	}, nil
}

func (m *NFSMounter) unmountDarwinPrivileged(ctx context.Context, mountPoint string, force bool) error {
	bin := "/sbin/umount"
	if found, err := m.findBin("umount"); err == nil {
		bin = found
	}
	args := []string{mountPoint}
	if force {
		args = []string{"-f", mountPoint}
	}
	script, err := buildPrivilegedAppleScript(bin, args)
	if err != nil {
		return err
	}
	uCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()

	cmd := exec.CommandContext(uCtx, "osascript", "-e", script)
	configureSubprocess(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		trimmed := strings.TrimSpace(string(out))
		if strings.Contains(trimmed, "(-128)") {
			return fmt.Errorf("已取消管理员授权")
		}
		if trimmed != "" {
			return fmt.Errorf("macOS 提权卸载失败: %s", firstMeaningfulLine(trimmed))
		}
		return fmt.Errorf("macOS 提权卸载失败: %w", err)
	}
	return nil
}

func (m *NFSMounter) mountLinuxUserNFS(ctx context.Context, gioBin string, p MountProfile, onLog func(line string)) (*MountHandle, error) {
	uri, err := buildNFSURI(p.NFS.Host, p.NFS.ExportPath)
	if err != nil {
		return nil, err
	}
	if onLog != nil {
		onLog("通过 Linux 用户态 GVFS (gio) 挂载: " + uri)
	}

	mCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()

	cmd := exec.CommandContext(mCtx, gioBin, "mount", uri)
	configureSubprocess(cmd)
	out, err := cmd.CombinedOutput()
	trimmed := strings.TrimSpace(string(out))
	if trimmed != "" && onLog != nil {
		onLog(trimmed)
	}
	if err != nil {
		if trimmed != "" {
			return nil, fmt.Errorf("Linux NFS 挂载失败 (需安装 gvfs-backends 或 root 权限): %s", firstMeaningfulLine(trimmed))
		}
		return nil, fmt.Errorf("Linux NFS 挂载失败 (需安装 gvfs-backends 或 root 权限): %w", err)
	}

	actualPoint := resolveGIOLocalPath(ctx, gioBin, uri, p.NFS.Host, p.NFS.ExportPath)
	if actualPoint == "" {
		actualPoint = p.MountPoint
	}

	return &MountHandle{
		ProfileID:  p.ID,
		MountPoint: actualPoint,
		Engine:     EngineNative,
		GIOURI:     uri,
	}, nil
}

func nfsOptionKey(opt string) string {
	if idx := strings.IndexByte(opt, '='); idx > 0 {
		return opt[:idx]
	}
	return opt
}

func appendNFSExtraOptions(opts []string, extra string) []string {
	s := strings.TrimSpace(extra)
	if s == "" {
		return opts
	}
	if strings.HasPrefix(s, "-o ") || strings.HasPrefix(s, "-o\t") {
		s = strings.TrimSpace(s[2:])
	}
	seen := make(map[string]struct{}, len(opts))
	for _, o := range opts {
		seen[nfsOptionKey(o)] = struct{}{}
	}
	for _, part := range strings.Split(s, ",") {
		tok := strings.TrimSpace(part)
		if tok == "" {
			continue
		}
		key := nfsOptionKey(tok)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		opts = append(opts, tok)
	}
	return opts
}

func (m *NFSMounter) buildMountCommand(p MountProfile) (string, []string, error) {
	host := p.NFS.Host
	if strings.Contains(host, ":") && !strings.HasPrefix(host, "[") {
		host = "[" + host + "]"
	}
	source := fmt.Sprintf("%s:%s", host, p.NFS.ExportPath)

	switch m.goos {
	case "darwin":
		bin := "mount_nfs"
		if found, err := m.findBin("mount_nfs"); err == nil {
			bin = found
		} else if _, err := os.Stat("/sbin/mount_nfs"); err == nil {
			bin = "/sbin/mount_nfs"
		}
		var opts []string
		opts = append(opts, "resvport")
		if p.NFS.Version != "" {
			opts = append(opts, "vers="+p.NFS.Version)
		}
		if p.ReadOnly {
			opts = append(opts, "rdonly")
		}
		opts = appendNFSExtraOptions(opts, p.NFS.ExtraOptions)
		args := []string{"-o", strings.Join(opts, ","), source, p.MountPoint}
		return bin, args, nil

	case "linux":
		bin := "mount"
		if found, err := m.findBin("mount"); err == nil {
			bin = found
		}
		var opts []string
		if p.NFS.Version != "" {
			opts = append(opts, "nfsvers="+p.NFS.Version)
		}
		if p.ReadOnly {
			opts = append(opts, "ro")
		}
		opts = appendNFSExtraOptions(opts, p.NFS.ExtraOptions)
		args := []string{"-t", "nfs"}
		if len(opts) > 0 {
			args = append(args, "-o", strings.Join(opts, ","))
		}
		args = append(args, source, p.MountPoint)
		return bin, args, nil

	case "windows":
		bin, err := m.findBin("mount.exe")
		if err != nil {
			return "", nil, fmt.Errorf("当前 Windows 未启用 NFS 客户端（仅专业版/企业版内置 mount.exe）")
		}
		winSource := fmt.Sprintf(`\\%s%s`, p.NFS.Host, strings.ReplaceAll(p.NFS.ExportPath, "/", `\`))
		opts := []string{"anon"}
		if p.ReadOnly {
			opts = append(opts, "r")
		}
		args := []string{"-o", strings.Join(opts, ","), winSource, p.MountPoint}
		return bin, args, nil

	default:
		return "", nil, fmt.Errorf("当前平台 (%s) 暂不支持原生 NFS 挂载", m.goos)
	}
}

func (m *NFSMounter) Unmount(ctx context.Context, handle *MountHandle) error {
	if handle == nil {
		return nil
	}
	if handle.GIOURI != "" {
		if gioBin, err := m.findBin("gio"); err == nil {
			uCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
			defer cancel()
			cmd := exec.CommandContext(uCtx, gioBin, "mount", "-u", handle.GIOURI)
			configureSubprocess(cmd)
			if out, err := cmd.CombinedOutput(); err == nil {
				return nil
			} else if msg := strings.TrimSpace(string(out)); msg != "" {
				return fmt.Errorf("gio unmount: %s", msg)
			} else {
				return err
			}
		}
	}
	err := unmountPath(ctx, handle.MountPoint, false)
	if err != nil && m.goos == "darwin" && !m.isRoot() && !isNoInteractiveAuth(ctx) {
		return m.unmountDarwinPrivileged(ctx, handle.MountPoint, false)
	}
	return err
}

func (m *NFSMounter) ForceUnmount(ctx context.Context, mountPoint string, _ int) error {
	if m.goos == "linux" && strings.Contains(mountPoint, "/gvfs/") {
		if gioBin, err := m.findBin("gio"); err == nil {
			uCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
			defer cancel()
			cmd := exec.CommandContext(uCtx, gioBin, "mount", "-u", mountPoint)
			configureSubprocess(cmd)
			if err := cmd.Run(); err == nil {
				return nil
			}
		}
	}
	err := unmountPath(ctx, mountPoint, true)
	if err != nil && m.goos == "darwin" && !m.isRoot() {
		return m.unmountDarwinPrivileged(ctx, mountPoint, true)
	}
	return err
}

func resolveGIOLocalPath(ctx context.Context, gioBin, uri, host, exportPath string) string {
	iCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(iCtx, gioBin, "info", uri)
	configureSubprocess(cmd)
	if out, err := cmd.Output(); err == nil {
		for _, line := range strings.Split(string(out), "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "local path:") {
				if lp := strings.TrimSpace(strings.TrimPrefix(line, "local path:")); lp != "" {
					return lp
				}
			}
		}
	}
	if xdgRuntime := os.Getenv("XDG_RUNTIME_DIR"); xdgRuntime != "" {
		gvfsDir := xdgRuntime + "/gvfs"
		cleanExport := "/" + strings.TrimLeft(exportPath, "/")
		if entries, rErr := os.ReadDir(gvfsDir); rErr == nil {
			for _, e := range entries {
				name := e.Name()
				if strings.HasPrefix(name, "nfs:") && strings.Contains(name, "host="+host) && strings.Contains(name, cleanExport) {
					return gvfsDir + "/" + name
				}
			}
		}
	}
	return ""
}
