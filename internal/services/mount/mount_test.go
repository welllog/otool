package mount

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestMountProfileValidate(t *testing.T) {
	tests := []struct {
		name    string
		profile MountProfile
		wantErr bool
	}{
		{
			name: "valid S3 MinIO",
			profile: MountProfile{
				Name:       "MinIO Photos",
				Protocol:   ProtocolS3,
				MountPoint: "/tmp/mnt/minio",
				S3: S3MountConfig{
					Provider:  "minio",
					Endpoint:  "127.0.0.1:9000",
					Bucket:    "photos",
					AccessKey: "ak",
					SecretKey: "sk",
				},
			},
			wantErr: false,
		},
		{
			name: "invalid S3 missing secret",
			profile: MountProfile{
				Name:       "Bad S3",
				Protocol:   ProtocolS3,
				MountPoint: "/tmp/mnt/s3",
				S3: S3MountConfig{
					Provider:  "minio",
					Endpoint:  "127.0.0.1:9000",
					Bucket:    "photos",
					AccessKey: "ak",
				},
			},
			wantErr: true,
		},
		{
			name: "valid WebDAV",
			profile: MountProfile{
				Name:       "NAS WebDAV",
				Protocol:   ProtocolWebDAV,
				MountPoint: "/tmp/mnt/dav",
				WebDAV: WebDAVMountConfig{
					URL: "https" + "://nas.local:5006",
				},
			},
			wantErr: false,
		},
		{
			name: "invalid WebDAV scheme",
			profile: MountProfile{
				Name:       "Bad WebDAV",
				Protocol:   ProtocolWebDAV,
				MountPoint: "/tmp/mnt/dav",
				WebDAV: WebDAVMountConfig{
					URL: "nas.local:5006",
				},
			},
			wantErr: true,
		},
		{
			name: "valid NFS",
			profile: MountProfile{
				Name:       "NAS NFS",
				Protocol:   ProtocolNFS,
				MountPoint: "/tmp/mnt/nfs",
				NFS: NFSMountConfig{
					Host:       "192.168.1.20",
					ExportPath: "/volume1/media",
					Version:    "4",
				},
			},
			wantErr: false,
		},
		{
			name: "invalid NFS relative export path",
			profile: MountProfile{
				Name:       "Bad NFS",
				Protocol:   ProtocolNFS,
				MountPoint: "/tmp/mnt/nfs",
				NFS: NFSMountConfig{
					Host:       "192.168.1.20",
					ExportPath: "volume1/media",
				},
			},
			wantErr: true,
		},
		{
			name: "valid SMB",
			profile: MountProfile{
				Name:       "NAS SMB",
				Protocol:   ProtocolSMB,
				MountPoint: "/tmp/mnt/smb",
				SMB: SMBMountConfig{
					Host:  "192.168.1.20",
					Share: "public",
				},
			},
			wantErr: false,
		},
		{
			name: "valid SFTP with keyfile",
			profile: MountProfile{
				Name:       "Prod Box",
				Protocol:   ProtocolSFTP,
				MountPoint: "/tmp/mnt/sftp",
				SFTP: SFTPMountConfig{
					Host:     "10.0.0.5",
					Username: "ubuntu",
					KeyFile:  "/home/u/.ssh/id_ed25519",
				},
			},
			wantErr: false,
		},
		{
			name: "invalid SFTP missing auth",
			profile: MountProfile{
				Name:       "Bad SFTP",
				Protocol:   ProtocolSFTP,
				MountPoint: "/tmp/mnt/sftp",
				SFTP: SFTPMountConfig{
					Host:     "10.0.0.5",
					Username: "ubuntu",
				},
			},
			wantErr: true,
		},
		{
			name: "valid FTPS explicit",
			profile: MountProfile{
				Name:       "Backup FTPS",
				Protocol:   ProtocolFTP,
				MountPoint: "/tmp/mnt/ftp",
				FTP: FTPMountConfig{
					Host:    "10.0.0.9",
					TLSMode: FTPTLSExplicit,
				},
			},
			wantErr: false,
		},
		{
			name: "unsupported protocol",
			profile: MountProfile{
				Name:       "Unknown",
				Protocol:   "gdrive",
				MountPoint: "/tmp/mnt/g",
			},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.profile.Validate()
			if tc.wantErr && err == nil {
				t.Fatalf("expected error, got nil")
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestProfileStoreEncryptRoundTrip(t *testing.T) {
	dir := t.TempDir()
	store := NewProfileStore(dir, SecretCodec{
		Encrypt: func(s string) (string, error) { return "enc:REV:" + s, nil },
		Decrypt: func(s string) (string, error) { return strings.TrimPrefix(s, "enc:REV:"), nil },
	})

	now := time.Now().Truncate(time.Second)
	in := &MountProfilesFile{
		Version:          1,
		CustomRclonePath: "/custom/rclone",
		Profiles: []MountProfile{
			{
				ID:         "p1",
				Name:       "MinIO",
				Protocol:   ProtocolS3,
				MountPoint: "/tmp/mnt/p1",
				S3: S3MountConfig{
					Provider:  "minio",
					Endpoint:  "127.0.0.1:9000",
					Bucket:    "media",
					AccessKey: "ak-123",
					SecretKey: "super-secret-s3",
				},
				CreatedAt: now,
				UpdatedAt: now,
			},
			{
				ID:         "p2",
				Name:       "SFTP",
				Protocol:   ProtocolSFTP,
				MountPoint: "/tmp/mnt/p2",
				SFTP: SFTPMountConfig{
					Host:          "10.0.0.1",
					Username:      "root",
					Password:      "sftp-pass",
					KeyPassphrase: "key-pass",
				},
				CreatedAt: now,
				UpdatedAt: now,
			},
		},
	}

	if err := store.SaveProfiles(in); err != nil {
		t.Fatalf("SaveProfiles failed: %v", err)
	}

	raw, err := os.ReadFile(store.ProfilesPath())
	if err != nil {
		t.Fatalf("ReadFile failed: %v", err)
	}
	rawStr := string(raw)
	for _, secret := range []string{`"super-secret-s3"`, `"sftp-pass"`, `"key-pass"`} {
		if strings.Contains(rawStr, secret) {
			t.Fatalf("plaintext secret %s leaked into mount_profiles.json", secret)
		}
	}

	loaded, err := store.LoadProfiles()
	if err != nil {
		t.Fatalf("LoadProfiles failed: %v", err)
	}
	if loaded.CustomRclonePath != "/custom/rclone" || len(loaded.Profiles) != 2 {
		t.Fatalf("unexpected loaded profiles: %+v", loaded)
	}
	if !strings.HasPrefix(loaded.Profiles[0].S3.SecretKey, "enc:") {
		t.Fatalf("expected encrypted secret on load, got %q", loaded.Profiles[0].S3.SecretKey)
	}

	dec0, err := store.DecryptProfileSecrets(loaded.Profiles[0])
	if err != nil || dec0.S3.SecretKey != "super-secret-s3" {
		t.Fatalf("DecryptProfileSecrets(p1) = (%q, %v)", dec0.S3.SecretKey, err)
	}
	dec1, err := store.DecryptProfileSecrets(loaded.Profiles[1])
	if err != nil || dec1.SFTP.Password != "sftp-pass" || dec1.SFTP.KeyPassphrase != "key-pass" {
		t.Fatalf("DecryptProfileSecrets(p2) = (%+v, %v)", dec1.SFTP, err)
	}
}

func TestProfileStoreStateRoundTrip(t *testing.T) {
	dir := t.TempDir()
	store := NewProfileStore(dir, SecretCodec{})

	empty, err := store.LoadState()
	if err != nil || len(empty.Active) != 0 {
		t.Fatalf("expected empty initial state, got (%+v, %v)", empty, err)
	}

	rec := ActiveMountRecord{
		ProfileID:   "p1",
		ProfileName: "NAS",
		Protocol:    ProtocolSMB,
		MountPoint:  "/Users/demo/Mounts/NAS",
		PID:         4242,
		Engine:      EngineRclone,
		StartedAt:   time.Now().UTC().Truncate(time.Second),
	}
	if err := store.SaveState(&MountStateFile{Version: 1, Active: []ActiveMountRecord{rec}}); err != nil {
		t.Fatalf("SaveState failed: %v", err)
	}

	got, err := store.LoadState()
	if err != nil || len(got.Active) != 1 || got.Active[0].PID != 4242 {
		t.Fatalf("unexpected loaded state: (%+v, %v)", got, err)
	}
}

func TestLocateRclonePriority(t *testing.T) {
	tmp := t.TempDir()

	macosDir := filepath.Join(tmp, "otool.app", "Contents", "MacOS")
	resDir := filepath.Join(tmp, "otool.app", "Contents", "Resources")
	if err := os.MkdirAll(macosDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(resDir, 0755); err != nil {
		t.Fatal(err)
	}
	exePath := filepath.Join(macosDir, "otool")
	bundledRclone := filepath.Join(resDir, "rclone")
	customRclone := filepath.Join(tmp, "my-rclone")
	for _, f := range []string{exePath, bundledRclone, customRclone} {
		if err := os.WriteFile(f, []byte("#!/bin/sh\n"), 0755); err != nil {
			t.Fatal(err)
		}
	}

	deps := sidecarLocatorDeps{
		goos:     "darwin",
		exePath:  func() (string, error) { return exePath, nil },
		stat:     os.Stat,
		lookPath: func(string) (string, error) { return "/usr/local/bin/rclone", nil },
	}

	p, src := locateRcloneWith(customRclone, deps)
	if p != customRclone || src != RcloneSourceCustom {
		t.Fatalf("custom priority failed: got (%q, %q)", p, src)
	}

	p, src = locateRcloneWith("", deps)
	if p != bundledRclone || src != RcloneSourceBundled {
		t.Fatalf("bundled priority failed: got (%q, %q)", p, src)
	}

	if err := os.Remove(bundledRclone); err != nil {
		t.Fatal(err)
	}
	p, src = locateRcloneWith("", deps)
	if p != "/usr/local/bin/rclone" || src != RcloneSourcePath {
		t.Fatalf("PATH fallback failed: got (%q, %q)", p, src)
	}
}

func TestParseRcloneVersion(t *testing.T) {
	out := "rclone v1.69.1\n- os/version: darwin 15.1 (64 bit)\n- os/kernel: 24.1.0 (arm64)\n"
	if got := parseRcloneVersion(out); got != "v1.69.1" {
		t.Fatalf("parseRcloneVersion = %q, want %q", got, "v1.69.1")
	}
}

func TestRcloneBuildRemoteSpecAndArgs(t *testing.T) {
	m := NewRcloneMounter("/tmp/vfs", "")
	m.goos = "darwin"
	m.obscure = func(_ context.Context, _, plain string) (string, error) {
		return "OBS(" + plain + ")", nil
	}

	ctx := context.Background()

	// 1. S3 MinIO
	s3Prof := MountProfile{
		Name:       "MinIO",
		Protocol:   ProtocolS3,
		MountPoint: "/Users/demo/Mounts/MinIO",
		ReadOnly:   true,
		S3: S3MountConfig{
			Provider:       "minio",
			Endpoint:       "192.168.1.10:9000",
			Bucket:         "photos",
			Prefix:         "2026",
			AccessKey:      "ak",
			SecretKey:      "sk",
			ForcePathStyle: true,
		},
	}
	env, target, err := m.buildRemoteSpec(ctx, "/bin/rclone", s3Prof)
	if err != nil {
		t.Fatalf("S3 buildRemoteSpec error: %v", err)
	}
	if target != "OTOOL:photos/2026" {
		t.Fatalf("S3 target = %q, want OTOOL:photos/2026", target)
	}
	envMap := toEnvMap(env)
	if envMap["RCLONE_CONFIG_OTOOL_PROVIDER"] != "Minio" ||
		envMap["RCLONE_CONFIG_OTOOL_FORCE_PATH_STYLE"] != "true" ||
		envMap["RCLONE_CONFIG_OTOOL_SECRET_ACCESS_KEY"] != "sk" {
		t.Fatalf("unexpected S3 env: %+v", envMap)
	}
	args := m.buildMountArgs(s3Prof, target, "127.0.0.1:5572")
	if args[0] != "nfsmount" || !containsString(args, "--read-only") || !containsString(args, "--rc") {
		t.Fatalf("unexpected darwin mount args: %v", args)
	}
	if containsString(args, "--volname") {
		t.Fatalf("darwin nfsmount must not include --volname: %v", args)
	}
	m.goos = "windows"
	winArgs := m.buildMountArgs(s3Prof, target, "127.0.0.1:5572")
	if winArgs[0] != "mount" || !containsString(winArgs, "--volname") {
		t.Fatalf("windows mount should include --volname: %v", winArgs)
	}
	m.goos = "darwin"

	// 2. SMB with obscured password
	smbProf := MountProfile{
		Name:       "NAS",
		Protocol:   ProtocolSMB,
		MountPoint: "/Users/demo/Mounts/NAS",
		SMB: SMBMountConfig{
			Host:     "192.168.1.20",
			Share:    "media",
			SubPath:  "movies",
			Username: "alice",
			Password: "pw!",
		},
	}
	env, target, err = m.buildRemoteSpec(ctx, "/bin/rclone", smbProf)
	if err != nil {
		t.Fatalf("SMB buildRemoteSpec error: %v", err)
	}
	if target != "OTOOL:media/movies" {
		t.Fatalf("SMB target = %q", target)
	}
	envMap = toEnvMap(env)
	if envMap["RCLONE_CONFIG_OTOOL_PASS"] != "OBS(pw!)" {
		t.Fatalf("SMB password not obscured: %+v", envMap)
	}

	// 3. FTPS explicit TLS + DisableEPSV without stray NO_CHECK_CERTIFICATE
	ftpProf := MountProfile{
		Name:       "FTPS",
		Protocol:   ProtocolFTP,
		MountPoint: "/tmp/mnt/ftps",
		FTP: FTPMountConfig{
			Host:        "10.0.0.2",
			Username:    "bob",
			Password:    "secret",
			TLSMode:     FTPTLSExplicit,
			DisableEPSV: true,
		},
	}
	env, _, err = m.buildRemoteSpec(ctx, "/bin/rclone", ftpProf)
	if err != nil {
		t.Fatalf("FTP buildRemoteSpec error: %v", err)
	}
	envMap = toEnvMap(env)
	if envMap["RCLONE_CONFIG_OTOOL_EXPLICIT_TLS"] != "true" || envMap["RCLONE_CONFIG_OTOOL_PASS"] != "OBS(secret)" || envMap["RCLONE_CONFIG_OTOOL_DISABLE_EPSV"] != "true" {
		t.Fatalf("unexpected FTP env: %+v", envMap)
	}
	if _, exists := envMap["RCLONE_CONFIG_OTOOL_NO_CHECK_CERTIFICATE"]; exists {
		t.Fatalf("unexpected NO_CHECK_CERTIFICATE in FTP env: %+v", envMap)
	}
}

func TestRcloneRCGracefulQuit(t *testing.T) {
	var gotUser, gotPass, gotPath string
	doneCh := make(chan error, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUser, gotPass, _ = r.BasicAuth()
		gotPath = r.URL.Path
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("{}"))
		select {
		case doneCh <- nil:
		default:
		}
	}))
	defer srv.Close()

	addr := strings.TrimPrefix(srv.URL, "http"+"://")
	m := NewRcloneMounter("", "")
	h := &MountHandle{
		ProfileID:  "rc1",
		MountPoint: "Z:",
		Engine:     EngineRclone,
		Done:       doneCh,
		RCAddr:     addr,
		RCUser:     "otool",
		RCPass:     "tok-123",
	}
	if err := m.Unmount(context.Background(), h); err != nil {
		t.Fatalf("Unmount via RC failed: %v", err)
	}
	if gotUser != "otool" || gotPass != "tok-123" || gotPath != "/core/quit" {
		t.Fatalf("unexpected RC call: user=%q pass=%q path=%q", gotUser, gotPass, gotPath)
	}
}

func TestNFSMounterBuildCommand(t *testing.T) {
	p := MountProfile{
		Name:       "NAS NFS",
		Protocol:   ProtocolNFS,
		MountPoint: "/Users/demo/Mounts/NAS",
		ReadOnly:   true,
		NFS: NFSMountConfig{
			Host:       "192.168.1.20",
			ExportPath: "/volume1/data",
			Version:    "4",
		},
	}

	darwinNFS := &NFSMounter{goos: "darwin"}
	_, args, err := darwinNFS.buildMountCommand(p)
	if err != nil {
		t.Fatalf("darwin buildMountCommand error: %v", err)
	}
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "resvport,vers=4,rdonly") || !strings.Contains(joined, "192.168.1.20:/volume1/data") {
		t.Fatalf("unexpected darwin NFS args: %v", args)
	}

	linuxNFS := &NFSMounter{goos: "linux"}
	_, args, err = linuxNFS.buildMountCommand(p)
	if err != nil {
		t.Fatalf("linux buildMountCommand error: %v", err)
	}
	joined = strings.Join(args, " ")
	if !strings.Contains(joined, "nfsvers=4,ro") {
		t.Fatalf("unexpected linux NFS args: %v", args)
	}

	winNFS := &NFSMounter{
		goos:     "windows",
		lookPath: func(string) (string, error) { return `C:\Windows\System32\mount.exe`, nil },
	}
	pWin := p
	pWin.MountPoint = "Z:"
	_, args, err = winNFS.buildMountCommand(pWin)
	if err != nil {
		t.Fatalf("windows buildMountCommand error: %v", err)
	}
	joined = strings.Join(args, " ")
	if !strings.Contains(joined, "-o anon,r") {
		t.Fatalf("windows NFS should merge -o anon,r, got: %v", args)
	}

	if _, err := buildNFSURI(`192.168.1.1"`, "/media"); err == nil {
		t.Fatalf("expected buildNFSURI to reject quote injection")
	}

	pExtra := p
	pExtra.NFS.ExtraOptions = "-o resvport,vers=3,nolock"
	_, args, err = darwinNFS.buildMountCommand(pExtra)
	if err != nil {
		t.Fatalf("darwin buildMountCommand with -o prefix error: %v", err)
	}
	if args[1] != "resvport,vers=4,rdonly,nolock" {
		t.Fatalf("expected normalized key-deduplicated options, got %q", args[1])
	}

	pIPv6 := p
	pIPv6.NFS.Host = "fd00::1"
	_, args, err = darwinNFS.buildMountCommand(pIPv6)
	if err != nil {
		t.Fatalf("darwin buildMountCommand ipv6 error: %v", err)
	}
	if args[2] != "[fd00::1]:/volume1/data" {
		t.Fatalf("expected bracketed IPv6 source, got %q", args[2])
	}

	script, err := buildPrivilegedAppleScript("/sbin/mount_nfs", []string{"-o", "resvport,vers=4", "10.0.100.37:/opt/data/NFS", "/Users/demo/my 'share'"})
	if err != nil {
		t.Fatalf("buildPrivilegedAppleScript error: %v", err)
	}
	if !strings.Contains(script, "with administrator privileges") || !strings.Contains(script, `'/Users/demo/my '\\''share'\\'''`) {
		t.Fatalf("unexpected AppleScript: %s", script)
	}
}

func TestExpandHomePath(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		t.Skip("cannot determine user home directory")
	}
	p := MountProfile{
		Name:       "SFTP",
		Protocol:   ProtocolSFTP,
		MountPoint: "~/Mounts/sftp",
		SFTP: SFTPMountConfig{
			Host:     "10.0.0.1",
			Username: "ubuntu",
			KeyFile:  "~/.ssh/id_ed25519",
		},
	}
	p.Normalize()
	if p.MountPoint != filepath.Join(home, "Mounts", "sftp") {
		t.Fatalf("MountPoint not expanded: %q", p.MountPoint)
	}
	if p.SFTP.KeyFile != filepath.Join(home, ".ssh", "id_ed25519") {
		t.Fatalf("KeyFile not expanded: %q", p.SFTP.KeyFile)
	}
}

type fakeMounter struct {
	mu           sync.Mutex
	mountErr     error
	unmountErr   error
	forceErr     error
	unmountCount int
	forceCount   int
	doneCh       chan error
}

func (f *fakeMounter) TestConnection(_ context.Context, _ MountProfile) error { return nil }

func (f *fakeMounter) Mount(_ context.Context, p MountProfile, onLog func(string)) (*MountHandle, error) {
	if f.mountErr != nil {
		return nil, f.mountErr
	}
	if onLog != nil {
		onLog("mounted " + p.Name)
	}
	f.mu.Lock()
	ch := make(chan error, 1)
	f.doneCh = ch
	f.mu.Unlock()
	return &MountHandle{
		ProfileID:  p.ID,
		MountPoint: p.MountPoint,
		Engine:     p.EngineType(),
		PID:        9999,
		Done:       ch,
	}, nil
}

func (f *fakeMounter) Unmount(_ context.Context, h *MountHandle) error {
	f.mu.Lock()
	f.unmountCount++
	uErr := f.unmountErr
	ch := f.doneCh
	f.mu.Unlock()
	if uErr != nil {
		return uErr
	}
	if ch != nil {
		select {
		case ch <- nil:
		default:
		}
	}
	return nil
}

func (f *fakeMounter) ForceUnmount(_ context.Context, _ string, _ int) error {
	f.mu.Lock()
	f.forceCount++
	fErr := f.forceErr
	f.mu.Unlock()
	return fErr
}

func TestManagerLifecycleAndStaleCleanup(t *testing.T) {
	dir := t.TempDir()
	store := NewProfileStore(dir, SecretCodec{
		Encrypt: func(s string) (string, error) { return "enc:" + s, nil },
		Decrypt: func(s string) (string, error) { return strings.TrimPrefix(s, "enc:"), nil },
	})
	rcFake := &fakeMounter{}
	nfsFake := &fakeMounter{}
	mgr := NewManagerWithMounters(store, rcFake, nfsFake)

	prof := MountProfile{
		ID:         "m1",
		Name:       "Test S3",
		Protocol:   ProtocolS3,
		MountPoint: filepath.Join(dir, "mnt1"),
		S3: S3MountConfig{
			Provider:  "minio",
			Endpoint:  "127.0.0.1:9000",
			Bucket:    "b1",
			AccessKey: "ak",
			SecretKey: "enc:sk",
		},
	}

	ctx := context.Background()
	if err := mgr.Mount(ctx, prof); err != nil {
		t.Fatalf("Mount failed: %v", err)
	}
	info := mgr.RuntimeInfo("m1")
	if info.State != StateMounted || info.PID != 9999 || len(info.Logs) != 1 {
		t.Fatalf("unexpected runtime info after Mount: %+v", info)
	}

	// Verify state file persisted active mount.
	stale := mgr.DetectStaleMounts()
	if len(stale) != 1 || stale[0].ProfileID != "m1" {
		t.Fatalf("expected 1 active record in mount_state.json, got %+v", stale)
	}

	// Unexpected crash transitions state to Error.
	rcFake.doneCh <- errors.New("boom")
	time.Sleep(50 * time.Millisecond)
	info = mgr.RuntimeInfo("m1")
	if info.State != StateError || !strings.Contains(info.LastError, "boom") {
		t.Fatalf("expected StateError after unexpected exit, got %+v", info)
	}

	// Re-mount, simulate failed unmount, verify handle and mount_state.json are preserved.
	if err := mgr.Mount(ctx, prof); err != nil {
		t.Fatalf("re-Mount failed: %v", err)
	}
	rcFake.unmountErr = errors.New("device busy")
	if err := mgr.Unmount(ctx, "m1"); err == nil {
		t.Fatalf("expected Unmount error")
	}
	info = mgr.RuntimeInfo("m1")
	if info.State != StateError || !info.ActiveHandle {
		t.Fatalf("expected StateError with ActiveHandle=true after failed unmount, got %+v", info)
	}
	if left := mgr.DetectStaleMounts(); len(left) != 1 {
		t.Fatalf("expected mount_state.json to keep active record on failed unmount, got %+v", left)
	}

	// Clear unmount error and Shutdown should retry unmount cleanly and empty mount_state.json.
	rcFake.unmountErr = nil
	mgr.Shutdown(ctx)
	if mgr.ActiveCount() != 0 {
		t.Fatalf("expected 0 active mounts after Shutdown, got %d", mgr.ActiveCount())
	}
	if left := mgr.DetectStaleMounts(); len(left) != 0 {
		t.Fatalf("expected empty mount_state.json after Shutdown, got %+v", left)
	}

	// Simulate stale state on next boot and verify CleanupStaleMounts.
	_ = store.SaveState(&MountStateFile{
		Version: 1,
		Active: []ActiveMountRecord{{
			ProfileID:   "old",
			ProfileName: "Old NFS",
			Protocol:    ProtocolNFS,
			MountPoint:  "/tmp/stale",
			Engine:      EngineNative,
		}},
	})
	nfsFake.forceErr = errors.New("permission denied")
	if errs := mgr.CleanupStaleMounts(ctx); len(errs) != 1 {
		t.Fatalf("expected 1 CleanupStaleMounts error, got %v", errs)
	}
	if left := mgr.DetectStaleMounts(); len(left) != 1 || left[0].ProfileID != "old" {
		t.Fatalf("expected failed stale record retained in mount_state.json, got %+v", left)
	}
	nfsFake.forceErr = nil
	if errs := mgr.CleanupStaleMounts(ctx); len(errs) != 0 {
		t.Fatalf("CleanupStaleMounts retry returned errors: %v", errs)
	}
	if left := mgr.DetectStaleMounts(); len(left) != 0 {
		t.Fatalf("expected empty mount_state.json after successful cleanup, got %+v", left)
	}
	if nfsFake.forceCount != 2 {
		t.Fatalf("expected ForceUnmount called twice on NFS mounter, got %d", nfsFake.forceCount)
	}
}

func toEnvMap(env []string) map[string]string {
	m := make(map[string]string, len(env))
	for _, kv := range env {
		if idx := strings.IndexByte(kv, '='); idx > 0 {
			m[kv[:idx]] = kv[idx+1:]
		}
	}
	return m
}

func containsString(ss []string, target string) bool {
	for _, s := range ss {
		if s == target {
			return true
		}
	}
	return false
}
