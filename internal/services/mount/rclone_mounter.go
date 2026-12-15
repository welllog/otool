package mount

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

const rcloneRemoteName = "OTOOL"

type obscureFunc func(ctx context.Context, rclonePath, plain string) (string, error)

// RcloneMounter drives S3, WebDAV, SMB/CIFS, SFTP, and FTP/FTPS mounts via
// the sidecar rclone binary using ephemeral environment variables for secrets.
type RcloneMounter struct {
	mu               sync.RWMutex
	customRclonePath string
	vfsCacheDir      string
	goos             string
	obscure          obscureFunc
}

func NewRcloneMounter(vfsCacheDir, customRclonePath string) *RcloneMounter {
	return &RcloneMounter{
		customRclonePath: customRclonePath,
		vfsCacheDir:      vfsCacheDir,
		goos:             runtime.GOOS,
		obscure:          obscureViaRclone,
	}
}

func (m *RcloneMounter) SetCustomRclonePath(p string) {
	m.mu.Lock()
	m.customRclonePath = strings.TrimSpace(p)
	m.mu.Unlock()
}

func (m *RcloneMounter) resolveBinary() (string, error) {
	m.mu.RLock()
	custom := m.customRclonePath
	m.mu.RUnlock()

	bin, _ := LocateRclone(custom)
	if bin == "" {
		return "", fmt.Errorf("未找到 rclone 可执行文件，请检查随包组件或在设置中指定路径")
	}
	return bin, nil
}

func obscureViaRclone(ctx context.Context, rclonePath, plain string) (string, error) {
	if plain == "" {
		return "", nil
	}
	oCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	cmd := exec.CommandContext(oCtx, rclonePath, "obscure", "-")
	configureSubprocess(cmd)
	cmd.Stdin = strings.NewReader(plain)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg != "" {
			return "", fmt.Errorf("rclone obscure 失败: %s", msg)
		}
		return "", fmt.Errorf("rclone obscure 失败: %w", err)
	}
	return strings.TrimSpace(stdout.String()), nil
}

// buildRemoteSpec constructs the RCLONE_CONFIG_OTOOL_* environment variables
// and the remote target string (e.g. "OTOOL:bucket/prefix").
func (m *RcloneMounter) buildRemoteSpec(ctx context.Context, rclonePath string, p MountProfile) (env []string, target string, err error) {
	p.Normalize()
	env = append(env, "RCLONE_CONFIG="+nullConfigPath())
	prefix := "RCLONE_CONFIG_" + rcloneRemoteName + "_"

	obs := func(plain string) (string, error) {
		if plain == "" {
			return "", nil
		}
		return m.obscure(ctx, rclonePath, plain)
	}

	switch p.Protocol {
	case ProtocolS3:
		preset := FindS3ProviderPreset(p.S3.Provider)
		env = append(env,
			prefix+"TYPE=s3",
			prefix+"PROVIDER="+preset.RcloneProvider,
			prefix+"ENV_AUTH=false",
			prefix+"ACCESS_KEY_ID="+p.S3.AccessKey,
			prefix+"SECRET_ACCESS_KEY="+p.S3.SecretKey,
		)
		if p.S3.Endpoint != "" {
			env = append(env, prefix+"ENDPOINT="+p.S3.Endpoint)
		}
		if p.S3.Region != "" {
			env = append(env, prefix+"REGION="+p.S3.Region)
		}
		if p.S3.ForcePathStyle {
			env = append(env, prefix+"FORCE_PATH_STYLE=true")
		}
		target = rcloneRemoteName + ":" + p.S3.Bucket
		if p.S3.Prefix != "" {
			target += "/" + p.S3.Prefix
		}

	case ProtocolWebDAV:
		env = append(env,
			prefix+"TYPE=webdav",
			prefix+"URL="+p.WebDAV.URL,
			prefix+"VENDOR="+p.WebDAV.Vendor,
		)
		if p.WebDAV.Username != "" {
			env = append(env, prefix+"USER="+p.WebDAV.Username)
		}
		if p.WebDAV.Password != "" {
			pass, oErr := obs(p.WebDAV.Password)
			if oErr != nil {
				return nil, "", oErr
			}
			env = append(env, prefix+"PASS="+pass)
		}
		root := strings.TrimLeft(p.WebDAV.RootPath, "/")
		target = rcloneRemoteName + ":" + root

	case ProtocolSMB:
		env = append(env,
			prefix+"TYPE=smb",
			prefix+"HOST="+p.SMB.Host,
			prefix+"PORT="+strconv.Itoa(p.SMB.Port),
		)
		if p.SMB.Username != "" {
			env = append(env, prefix+"USER="+p.SMB.Username)
		}
		if p.SMB.Password != "" {
			pass, oErr := obs(p.SMB.Password)
			if oErr != nil {
				return nil, "", oErr
			}
			env = append(env, prefix+"PASS="+pass)
		}
		if p.SMB.Domain != "" {
			env = append(env, prefix+"DOMAIN="+p.SMB.Domain)
		}
		target = rcloneRemoteName + ":" + p.SMB.Share
		if p.SMB.SubPath != "" {
			target += "/" + p.SMB.SubPath
		}

	case ProtocolSFTP:
		env = append(env,
			prefix+"TYPE=sftp",
			prefix+"HOST="+p.SFTP.Host,
			prefix+"PORT="+strconv.Itoa(p.SFTP.Port),
			prefix+"USER="+p.SFTP.Username,
		)
		if p.SFTP.Password != "" {
			pass, oErr := obs(p.SFTP.Password)
			if oErr != nil {
				return nil, "", oErr
			}
			env = append(env, prefix+"PASS="+pass)
		}
		if p.SFTP.KeyFile != "" {
			env = append(env, prefix+"KEY_FILE="+p.SFTP.KeyFile)
		}
		if p.SFTP.KeyPassphrase != "" {
			pass, oErr := obs(p.SFTP.KeyPassphrase)
			if oErr != nil {
				return nil, "", oErr
			}
			env = append(env, prefix+"KEY_FILE_PASS="+pass)
		}
		remotePath := p.SFTP.RemotePath
		if remotePath == "" {
			remotePath = "/"
		}
		target = rcloneRemoteName + ":" + remotePath

	case ProtocolFTP:
		env = append(env,
			prefix+"TYPE=ftp",
			prefix+"HOST="+p.FTP.Host,
			prefix+"PORT="+strconv.Itoa(p.FTP.Port),
		)
		user := p.FTP.Username
		if user == "" {
			user = "anonymous"
		}
		env = append(env, prefix+"USER="+user)
		if p.FTP.Password != "" {
			pass, oErr := obs(p.FTP.Password)
			if oErr != nil {
				return nil, "", oErr
			}
			env = append(env, prefix+"PASS="+pass)
		}
		switch p.FTP.TLSMode {
		case FTPTLSExplicit:
			env = append(env, prefix+"EXPLICIT_TLS=true")
		case FTPTLSImplicit:
			env = append(env, prefix+"TLS=true")
		}
		if p.FTP.DisableEPSV {
			env = append(env, prefix+"DISABLE_EPSV=true")
		}
		remotePath := strings.TrimLeft(p.FTP.RemotePath, "/")
		target = rcloneRemoteName + ":" + remotePath

	default:
		return nil, "", fmt.Errorf("rclone 引擎不支持协议: %s", p.Protocol)
	}

	return env, target, nil
}

func (m *RcloneMounter) buildMountArgs(p MountProfile, target, rcAddr string) []string {
	p.Normalize()
	subcmd := "mount"
	if m.goos == "darwin" {
		subcmd = "nfsmount"
	}

	args := []string{
		subcmd,
		target,
		p.MountPoint,
		"--vfs-cache-mode", p.VFSCacheMode,
		"--vfs-cache-max-size", p.VFSCacheMaxSize,
		"--dir-cache-time", "1m",
		"--log-level", "NOTICE",
	}
	if rcAddr != "" {
		args = append(args, "--rc", "--rc-addr", rcAddr)
	}
	if m.vfsCacheDir != "" {
		args = append(args, "--cache-dir", m.vfsCacheDir)
	}
	// --volname is only supported by FUSE/WinFsp `mount`, not macOS `nfsmount`.
	if subcmd == "mount" && p.Name != "" {
		args = append(args, "--volname", p.Name)
	}
	if p.ReadOnly {
		args = append(args, "--read-only")
	}
	return args
}

func allocateLocalRCAddr() (string, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	return addr, nil
}

func generateRandomToken() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 36)
	}
	return hex.EncodeToString(b[:])
}

func callRcloneRC(ctx context.Context, addr, user, pass, endpoint string) error {
	if addr == "" {
		return fmt.Errorf("empty rc address")
	}
	reqURL := "http" + "://" + addr + endpoint
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, reqURL, bytes.NewReader([]byte("{}")))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if user != "" || pass != "" {
		req.SetBasicAuth(user, pass)
	}
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("rc %s returned status %d", endpoint, resp.StatusCode)
	}
	return nil
}

func (m *RcloneMounter) TestConnection(ctx context.Context, p MountProfile) error {
	bin, err := m.resolveBinary()
	if err != nil {
		return err
	}

	testCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()

	env, target, err := m.buildRemoteSpec(testCtx, bin, p)
	if err != nil {
		return err
	}

	args := []string{
		"lsd",
		"--max-depth", "1",
		"--contimeout", "8s",
		"--timeout", "10s",
		"--retries", "1",
		"--low-level-retries", "1",
		target,
	}
	cmd := exec.CommandContext(testCtx, bin, args...)
	configureSubprocess(cmd)
	cmd.Env = append(os.Environ(), env...)

	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg != "" {
			return fmt.Errorf("连接测试失败: %s", firstMeaningfulLine(msg))
		}
		return fmt.Errorf("连接测试失败: %w", err)
	}
	return nil
}

func (m *RcloneMounter) Mount(ctx context.Context, p MountProfile, onLog func(line string)) (*MountHandle, error) {
	p.Normalize()
	bin, err := m.resolveBinary()
	if err != nil {
		return nil, err
	}

	if m.vfsCacheDir != "" {
		if err := os.MkdirAll(m.vfsCacheDir, 0700); err != nil {
			return nil, fmt.Errorf("创建 VFS 缓存目录失败: %w", err)
		}
	}

	if !isDriveLetterMount(p.MountPoint) {
		if err := os.MkdirAll(p.MountPoint, 0755); err != nil {
			return nil, fmt.Errorf("创建本地挂载目录失败: %w", err)
		}
	}

	env, target, err := m.buildRemoteSpec(ctx, bin, p)
	if err != nil {
		return nil, err
	}

	rcAddr, rcErr := allocateLocalRCAddr()
	rcUser := "otool"
	rcPass := generateRandomToken()
	if rcErr == nil && rcAddr != "" {
		env = append(env, "RCLONE_RC_USER="+rcUser, "RCLONE_RC_PASS="+rcPass)
	} else {
		rcAddr, rcUser, rcPass = "", "", ""
	}

	args := m.buildMountArgs(p, target, rcAddr)

	cmd := exec.Command(bin, args...)
	configureSubprocess(cmd)
	cmd.Env = append(os.Environ(), env...)

	stderrPipe, err := cmd.StderrPipe()
	if err != nil {
		return nil, fmt.Errorf("初始化日志管道失败: %w", err)
	}
	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("初始化输出管道失败: %w", err)
	}

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("启动 rclone 失败: %w", err)
	}

	var recentErrMu sync.Mutex
	var recentErrLines []string
	emitLog := func(line string) {
		line = strings.TrimSpace(line)
		if line == "" {
			return
		}
		recentErrMu.Lock()
		if len(recentErrLines) < 20 {
			recentErrLines = append(recentErrLines, line)
		}
		recentErrMu.Unlock()
		if onLog != nil {
			onLog(line)
		}
	}

	var pipeWG sync.WaitGroup
	pipeWG.Add(2)
	streamPipe := func(r io.Reader) {
		defer pipeWG.Done()
		sc := bufio.NewScanner(r)
		buf := make([]byte, 0, 16*1024)
		sc.Buffer(buf, 256*1024)
		for sc.Scan() {
			emitLog(sc.Text())
		}
	}
	go streamPipe(stderrPipe)
	go streamPipe(stdoutPipe)

	doneCh := make(chan error, 1)
	go func() {
		pipeWG.Wait()
		doneCh <- cmd.Wait()
		close(doneCh)
	}()

	formatStartupErr := func(waitErr error) error {
		recentErrMu.Lock()
		detail := strings.Join(recentErrLines, " | ")
		recentErrMu.Unlock()
		if detail != "" {
			return fmt.Errorf("挂载启动失败: %s", firstMeaningfulLine(detail))
		}
		if waitErr != nil {
			return fmt.Errorf("挂载进程提前退出: %w", waitErr)
		}
		return fmt.Errorf("挂载进程意外退出")
	}

	// Poll the ephemeral local RC endpoint for readiness rather than sleeping blindly.
	if rcAddr != "" {
		readyDeadline := time.NewTimer(8 * time.Second)
		defer readyDeadline.Stop()
		pollTicker := time.NewTicker(150 * time.Millisecond)
		defer pollTicker.Stop()

		rcReady := false
		for !rcReady {
			select {
			case waitErr := <-doneCh:
				return nil, formatStartupErr(waitErr)
			case <-ctx.Done():
				killProcess(cmd.Process.Pid)
				return nil, ctx.Err()
			case <-readyDeadline.C:
				// Process is still alive; proceed even if RC took longer to come up.
				rcReady = true
			case <-pollTicker.C:
				probeCtx, probeCancel := context.WithTimeout(ctx, 500*time.Millisecond)
				probeErr := callRcloneRC(probeCtx, rcAddr, rcUser, rcPass, "/rc/noop")
				probeCancel()
				if probeErr == nil {
					rcReady = true
				}
			}
		}
		// Short stability window after RC comes up to catch immediate mount/auth exits.
		settleTimer := time.NewTimer(400 * time.Millisecond)
		defer settleTimer.Stop()
		select {
		case waitErr := <-doneCh:
			return nil, formatStartupErr(waitErr)
		case <-ctx.Done():
			killProcess(cmd.Process.Pid)
			return nil, ctx.Err()
		case <-settleTimer.C:
		}
	} else {
		startupTimer := time.NewTimer(1200 * time.Millisecond)
		defer startupTimer.Stop()
		select {
		case waitErr := <-doneCh:
			return nil, formatStartupErr(waitErr)
		case <-ctx.Done():
			killProcess(cmd.Process.Pid)
			return nil, ctx.Err()
		case <-startupTimer.C:
		}
	}

	return &MountHandle{
		ProfileID:  p.ID,
		MountPoint: p.MountPoint,
		Engine:     EngineRclone,
		PID:        cmd.Process.Pid,
		Cmd:        cmd,
		Done:       doneCh,
		RCAddr:     rcAddr,
		RCUser:     rcUser,
		RCPass:     rcPass,
	}, nil
}

func (m *RcloneMounter) Unmount(ctx context.Context, handle *MountHandle) error {
	if handle == nil {
		return nil
	}

	// 1. Prefer rclone RC /core/quit so VFS write cache flushes and FUSE/WinFsp/NFS
	// unmounts gracefully across all platforms (especially Windows hidden console).
	if handle.RCAddr != "" {
		quitCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		_ = callRcloneRC(quitCtx, handle.RCAddr, handle.RCUser, handle.RCPass, "/core/quit")
		cancel()

		if handle.Done != nil {
			select {
			case <-handle.Done:
				return nil
			case <-time.After(3 * time.Second):
			case <-ctx.Done():
			}
		}
	}

	// 2. Fall back to OS-level graceful unmount (Unix only; Windows WinFsp
	// unmounts when rclone.exe exits) + SIGTERM/taskkill.
	if m.goos != "windows" {
		_ = unmountPath(ctx, handle.MountPoint, false)
	}

	if handle.PID > 0 {
		terminateProcess(handle.PID)
	}

	if handle.Done != nil {
		select {
		case <-handle.Done:
			return nil
		case <-time.After(3 * time.Second):
		case <-ctx.Done():
		}
	}

	// 3. Escalate to force unmount (Unix) and SIGKILL/taskkill /F.
	var err error
	if m.goos != "windows" {
		err = unmountPath(ctx, handle.MountPoint, true)
	}
	if handle.PID > 0 && isProcessAlive(handle.PID) {
		killProcess(handle.PID)
	}
	if handle.Done != nil {
		select {
		case <-handle.Done:
			return nil
		case <-time.After(1 * time.Second):
		case <-ctx.Done():
		}
	}
	if handle.PID > 0 && !isProcessAlive(handle.PID) {
		return nil
	}
	if err == nil && handle.PID > 0 && isProcessAlive(handle.PID) {
		return fmt.Errorf("无法终止残留 rclone 进程 (PID %d)", handle.PID)
	}
	return err
}

func (m *RcloneMounter) ForceUnmount(ctx context.Context, mountPoint string, pid int) error {
	if pid > 0 && isProcessAlive(pid) {
		terminateProcess(pid)
		time.Sleep(300 * time.Millisecond)
	}
	if m.goos == "windows" {
		if pid > 0 && isProcessAlive(pid) {
			killProcess(pid)
			time.Sleep(300 * time.Millisecond)
		}
		if pid > 0 && isProcessAlive(pid) {
			return fmt.Errorf("无法终止残留 rclone 进程 (PID %d)", pid)
		}
		return nil
	}

	err := unmountPath(ctx, mountPoint, true)
	if pid > 0 && isProcessAlive(pid) {
		killProcess(pid)
		time.Sleep(200 * time.Millisecond)
	}
	if pid > 0 && !isProcessAlive(pid) {
		return nil
	}
	return err
}

func firstMeaningfulLine(s string) string {
	lines := strings.Split(s, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if line != "" {
			return line
		}
	}
	return strings.TrimSpace(s)
}
