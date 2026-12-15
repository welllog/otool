package app

import (
	"context"
	"fmt"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/welllog/otool/internal/services/mount"
	"github.com/welllog/otool/internal/storage"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type mountUIState struct {
	loaded          bool
	profiles        *mount.MountProfilesFile
	profilesLoadErr string
	env             mount.SidecarStatus
	envLoaded       bool
	envLoading      bool
	staleRecords    []mount.ActiveMountRecord
	cleaningStale   bool

	// Config modal state
	editingIdx        int // -1 for new
	editPointAuto     bool
	editDecryptFailed bool
	editTesting       bool
	editTestMsg       string
	editTestErr       bool
	logProfileID      string
	logProfileName    string
	logModalOpen      atomic.Bool

	// Reactive signals
	stateSig        *ui.Signal[uint64]
	logSig          *ui.Signal[uint64]
	logTextSig      *ui.Signal[string]
	showConfigSig   *ui.Signal[bool]
	showLogSig      *ui.Signal[bool]
	secretVisSig    *ui.Signal[bool]
	editProtoSig    *ui.Signal[string]
	editNameSig     *ui.Signal[string]
	editPointSig    *ui.Signal[string]
	editReadOnlySig *ui.Signal[bool]
	editCacheSig    *ui.Signal[string]

	// S3 fields
	editS3ProviderSig  *ui.Signal[string]
	editS3EndpointSig  *ui.Signal[string]
	editS3RegionSig    *ui.Signal[string]
	editS3BucketSig    *ui.Signal[string]
	editS3PrefixSig    *ui.Signal[string]
	editS3AKSig        *ui.Signal[string]
	editS3SKSig        *ui.Signal[string]
	editS3PathStyleSig *ui.Signal[bool]

	// WebDAV fields
	editDAVURLSig  *ui.Signal[string]
	editDAVUserSig *ui.Signal[string]
	editDAVPassSig *ui.Signal[string]
	editDAVRootSig *ui.Signal[string]

	// NFS fields
	editNFSHostSig   *ui.Signal[string]
	editNFSExportSig *ui.Signal[string]
	editNFSVerSig    *ui.Signal[string]
	editNFSOptsSig   *ui.Signal[string]

	// SMB fields
	editSMBHostSig    *ui.Signal[string]
	editSMBPortSig    *ui.Signal[string]
	editSMBShareSig   *ui.Signal[string]
	editSMBSubPathSig *ui.Signal[string]
	editSMBDomainSig  *ui.Signal[string]
	editSMBUserSig    *ui.Signal[string]
	editSMBPassSig    *ui.Signal[string]

	// SFTP fields
	editSFTPHostSig    *ui.Signal[string]
	editSFTPPortSig    *ui.Signal[string]
	editSFTPUserSig    *ui.Signal[string]
	editSFTPPassSig    *ui.Signal[string]
	editSFTPKeyFileSig *ui.Signal[string]
	editSFTPKeyPassSig *ui.Signal[string]
	editSFTPRemoteSig  *ui.Signal[string]

	// FTP fields
	editFTPHostSig        *ui.Signal[string]
	editFTPPortSig        *ui.Signal[string]
	editFTPUserSig        *ui.Signal[string]
	editFTPPassSig        *ui.Signal[string]
	editFTPTLSSig         *ui.Signal[string]
	editFTPRemoteSig      *ui.Signal[string]
	editFTPDisableEPSVSig *ui.Signal[bool]
}

func newMountUIState() *mountUIState {
	return &mountUIState{
		editingIdx:            -1,
		stateSig:              ui.NewSignal[uint64](0),
		logSig:                ui.NewSignal[uint64](0),
		logTextSig:            ui.NewSignal(""),
		showConfigSig:         ui.NewSignal(false),
		showLogSig:            ui.NewSignal(false),
		secretVisSig:          ui.NewSignal(false),
		editProtoSig:          ui.NewSignal(mountProtocolLabel(mount.ProtocolS3)),
		editNameSig:           ui.NewSignal(""),
		editPointSig:          ui.NewSignal(""),
		editReadOnlySig:       ui.NewSignal(false),
		editCacheSig:          ui.NewSignal("写入缓存 (writes，推荐)"),
		editS3ProviderSig:     ui.NewSignal(mount.S3ProviderPresets[2].Label),
		editS3EndpointSig:     ui.NewSignal(""),
		editS3RegionSig:       ui.NewSignal(""),
		editS3BucketSig:       ui.NewSignal(""),
		editS3PrefixSig:       ui.NewSignal(""),
		editS3AKSig:           ui.NewSignal(""),
		editS3SKSig:           ui.NewSignal(""),
		editS3PathStyleSig:    ui.NewSignal(true),
		editDAVURLSig:         ui.NewSignal(""),
		editDAVUserSig:        ui.NewSignal(""),
		editDAVPassSig:        ui.NewSignal(""),
		editDAVRootSig:        ui.NewSignal("/"),
		editNFSHostSig:        ui.NewSignal(""),
		editNFSExportSig:      ui.NewSignal("/"),
		editNFSVerSig:         ui.NewSignal("自动"),
		editNFSOptsSig:        ui.NewSignal(""),
		editSMBHostSig:        ui.NewSignal(""),
		editSMBPortSig:        ui.NewSignal("445"),
		editSMBShareSig:       ui.NewSignal(""),
		editSMBSubPathSig:     ui.NewSignal(""),
		editSMBDomainSig:      ui.NewSignal(""),
		editSMBUserSig:        ui.NewSignal(""),
		editSMBPassSig:        ui.NewSignal(""),
		editSFTPHostSig:       ui.NewSignal(""),
		editSFTPPortSig:       ui.NewSignal("22"),
		editSFTPUserSig:       ui.NewSignal(""),
		editSFTPPassSig:       ui.NewSignal(""),
		editSFTPKeyFileSig:    ui.NewSignal(""),
		editSFTPKeyPassSig:    ui.NewSignal(""),
		editSFTPRemoteSig:     ui.NewSignal("/"),
		editFTPHostSig:        ui.NewSignal(""),
		editFTPPortSig:        ui.NewSignal("21"),
		editFTPUserSig:        ui.NewSignal(""),
		editFTPPassSig:        ui.NewSignal(""),
		editFTPTLSSig:         ui.NewSignal("显式 FTPS (Explicit TLS)"),
		editFTPRemoteSig:      ui.NewSignal("/"),
		editFTPDisableEPSVSig: ui.NewSignal(false),
	}
}

// ShutdownMounts gracefully unmounts all active remote mounts before app exit.
func (a *App) ShutdownMounts() {
	a.mountShutdownOnce.Do(func() {
		if a.mountManager == nil {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		a.mountManager.Shutdown(ctx)
	})
}

func mountProtocolLabels() []string {
	out := make([]string, len(mount.SupportedProtocols))
	for i, p := range mount.SupportedProtocols {
		out[i] = p.Label
	}
	return out
}

func mountProtocolLabel(id string) string {
	for _, p := range mount.SupportedProtocols {
		if p.ID == id {
			return p.Label
		}
	}
	return strings.ToUpper(id)
}

func mountProtocolIDFromLabel(label string) string {
	for _, p := range mount.SupportedProtocols {
		if p.Label == label {
			return p.ID
		}
	}
	return mount.ProtocolS3
}

func mountShortTag(protocol string) string {
	switch protocol {
	case mount.ProtocolS3:
		return "S3"
	case mount.ProtocolWebDAV:
		return "WebDAV"
	case mount.ProtocolNFS:
		return "NFS"
	case mount.ProtocolSMB:
		return "SMB/CIFS"
	case mount.ProtocolSFTP:
		return "SFTP"
	case mount.ProtocolFTP:
		return "FTP/FTPS"
	default:
		return strings.ToUpper(protocol)
	}
}

var mountCacheOptions = []struct {
	Mode  string
	Label string
}{
	{Mode: mount.VFSCacheWrites, Label: "写入缓存 (writes，推荐)"},
	{Mode: mount.VFSCacheFull, Label: "完整缓存 (full，适合影音拖拽)"},
	{Mode: mount.VFSCacheMinimal, Label: "最小缓存 (minimal)"},
	{Mode: mount.VFSCacheOff, Label: "关闭缓存 (off，仅只读浏览)"},
}

func mountCacheLabels() []string {
	out := make([]string, len(mountCacheOptions))
	for i, o := range mountCacheOptions {
		out[i] = o.Label
	}
	return out
}

func mountCacheModeToLabel(mode string) string {
	for _, o := range mountCacheOptions {
		if o.Mode == mode {
			return o.Label
		}
	}
	return mountCacheOptions[0].Label
}

func mountCacheLabelToMode(label string) string {
	for _, o := range mountCacheOptions {
		if o.Label == label {
			return o.Mode
		}
	}
	return mount.VFSCacheWrites
}

var mountFTPTLSOptions = []struct {
	Mode  string
	Label string
}{
	{Mode: mount.FTPTLSNone, Label: "明文 FTP"},
	{Mode: mount.FTPTLSExplicit, Label: "显式 FTPS (Explicit TLS)"},
	{Mode: mount.FTPTLSImplicit, Label: "隐式 FTPS (Implicit TLS)"},
}

func mountFTPTLSLabels() []string {
	out := make([]string, len(mountFTPTLSOptions))
	for i, o := range mountFTPTLSOptions {
		out[i] = o.Label
	}
	return out
}

func mountFTPTLSModeToLabel(mode string) string {
	for _, o := range mountFTPTLSOptions {
		if o.Mode == mode {
			return o.Label
		}
	}
	return mountFTPTLSOptions[0].Label
}

func mountFTPTLSLabelToMode(label string) string {
	for _, o := range mountFTPTLSOptions {
		if o.Label == label {
			return o.Mode
		}
	}
	return mount.FTPTLSNone
}

func mountS3ProviderLabels() []string {
	out := make([]string, len(mount.S3ProviderPresets))
	for i, p := range mount.S3ProviderPresets {
		out[i] = p.Label
	}
	return out
}

func mountS3PresetFromLabel(label string) mount.S3ProviderPreset {
	for _, p := range mount.S3ProviderPresets {
		if p.Label == label {
			return p
		}
	}
	return mount.S3ProviderPresets[len(mount.S3ProviderPresets)-1]
}

func (a *App) ensureMountLoaded() {
	m := a.mountUI
	if !m.loaded {
		m.loaded = true
		pf, err := a.mountManager.Store().LoadProfiles()
		if err != nil {
			m.profilesLoadErr = err.Error()
			m.profiles = &mount.MountProfilesFile{Version: 1, Profiles: []mount.MountProfile{}}
		} else {
			m.profilesLoadErr = ""
			m.profiles = pf
			a.mountManager.SetCustomRclonePath(pf.CustomRclonePath)
		}
		m.staleRecords = a.mountManager.DetectStaleMounts()
		bumpSig(m.stateSig)
	}
	if !m.envLoaded && !m.envLoading {
		a.refreshMountEnvironment()
	}
}

func (a *App) refreshMountEnvironment() {
	m := a.mountUI
	if a.win == nil {
		m.envLoaded = true
		return
	}
	if m.envLoading {
		return
	}
	m.envLoading = true
	customPath := ""
	if m.profiles != nil {
		customPath = m.profiles.CustomRclonePath
	}
	bumpSig(m.stateSig)

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		status := mount.DetectEnvironment(ctx, customPath)
		a.updateSignals(func() {
			m.env = status
			m.envLoaded = true
			m.envLoading = false
		}, m.stateSig)
	}()
}

func (a *App) retryLoadMountProfiles() {
	m := a.mountUI
	m.loaded = false
	m.profilesLoadErr = ""
	a.ensureMountLoaded()
}

func (a *App) openNewMountModal() {
	m := a.mountUI
	m.editingIdx = -1
	m.editPointAuto = true
	m.editDecryptFailed = false
	m.editTesting = false
	m.editTestMsg = ""
	m.editTestErr = false
	m.secretVisSig.Set(false)

	m.editProtoSig.Set(mountProtocolLabel(mount.ProtocolS3))
	m.editNameSig.Set("")
	m.editPointSig.Set(defaultMountSuggestion(""))
	m.editReadOnlySig.Set(false)
	m.editCacheSig.Set(mountCacheModeToLabel(mount.VFSCacheWrites))

	preset := mount.FindS3ProviderPreset("minio")
	m.editS3ProviderSig.Set(preset.Label)
	m.editS3EndpointSig.Set("")
	m.editS3RegionSig.Set("")
	m.editS3BucketSig.Set("")
	m.editS3PrefixSig.Set("")
	m.editS3AKSig.Set("")
	m.editS3SKSig.Set("")
	m.editS3PathStyleSig.Set(preset.DefaultForcePathStyle)

	m.editDAVURLSig.Set("")
	m.editDAVUserSig.Set("")
	m.editDAVPassSig.Set("")
	m.editDAVRootSig.Set("/")

	m.editNFSHostSig.Set("")
	m.editNFSExportSig.Set("/")
	m.editNFSVerSig.Set("自动")
	m.editNFSOptsSig.Set("")

	m.editSMBHostSig.Set("")
	m.editSMBPortSig.Set("445")
	m.editSMBShareSig.Set("")
	m.editSMBSubPathSig.Set("")
	m.editSMBDomainSig.Set("")
	m.editSMBUserSig.Set("")
	m.editSMBPassSig.Set("")

	m.editSFTPHostSig.Set("")
	m.editSFTPPortSig.Set("22")
	m.editSFTPUserSig.Set("")
	m.editSFTPPassSig.Set("")
	m.editSFTPKeyFileSig.Set("")
	m.editSFTPKeyPassSig.Set("")
	m.editSFTPRemoteSig.Set("/")

	m.editFTPHostSig.Set("")
	m.editFTPPortSig.Set("21")
	m.editFTPUserSig.Set("")
	m.editFTPPassSig.Set("")
	m.editFTPTLSSig.Set(mountFTPTLSModeToLabel(mount.FTPTLSExplicit))
	m.editFTPRemoteSig.Set("/")
	m.editFTPDisableEPSVSig.Set(false)

	m.showConfigSig.Set(true)
	bumpSig(m.stateSig)
}

func clearProfileSecrets(p *mount.MountProfile) {
	p.S3.SecretKey = ""
	p.WebDAV.Password = ""
	p.SMB.Password = ""
	p.SFTP.Password = ""
	p.SFTP.KeyPassphrase = ""
	p.FTP.Password = ""
}

func profileHasAnySecret(p mount.MountProfile) bool {
	switch p.Protocol {
	case mount.ProtocolS3:
		return p.S3.SecretKey != ""
	case mount.ProtocolWebDAV:
		return p.WebDAV.Password != ""
	case mount.ProtocolSMB:
		return p.SMB.Password != ""
	case mount.ProtocolSFTP:
		return p.SFTP.Password != "" || p.SFTP.KeyPassphrase != ""
	case mount.ProtocolFTP:
		return p.FTP.Password != ""
	default:
		return false
	}
}

func (a *App) openEditMountModal(idx int) {
	m := a.mountUI
	if m.profiles == nil || idx < 0 || idx >= len(m.profiles.Profiles) {
		return
	}
	raw := m.profiles.Profiles[idx]
	prof, decErr := a.mountManager.Store().DecryptProfileSecrets(raw)
	if decErr != nil {
		prof = raw
		clearProfileSecrets(&prof)
		m.editDecryptFailed = true
		m.editTestMsg = "部分加密凭据解密失败，请重新输入密码/密钥后再保存"
		m.editTestErr = true
	} else {
		m.editDecryptFailed = false
		m.editTestMsg = ""
		m.editTestErr = false
	}

	m.editingIdx = idx
	m.editPointAuto = false
	m.editTesting = false
	m.secretVisSig.Set(false)
	m.editProtoSig.Set(mountProtocolLabel(prof.Protocol))
	m.editNameSig.Set(prof.Name)
	m.editPointSig.Set(prof.MountPoint)
	m.editReadOnlySig.Set(prof.ReadOnly)
	m.editCacheSig.Set(mountCacheModeToLabel(prof.VFSCacheMode))

	preset := mount.FindS3ProviderPreset(prof.S3.Provider)
	m.editS3ProviderSig.Set(preset.Label)
	m.editS3EndpointSig.Set(prof.S3.Endpoint)
	m.editS3RegionSig.Set(prof.S3.Region)
	m.editS3BucketSig.Set(prof.S3.Bucket)
	m.editS3PrefixSig.Set(prof.S3.Prefix)
	m.editS3AKSig.Set(prof.S3.AccessKey)
	m.editS3SKSig.Set(prof.S3.SecretKey)
	m.editS3PathStyleSig.Set(prof.S3.ForcePathStyle)

	m.editDAVURLSig.Set(prof.WebDAV.URL)
	m.editDAVUserSig.Set(prof.WebDAV.Username)
	m.editDAVPassSig.Set(prof.WebDAV.Password)
	m.editDAVRootSig.Set(prof.WebDAV.RootPath)

	m.editNFSHostSig.Set(prof.NFS.Host)
	m.editNFSExportSig.Set(prof.NFS.ExportPath)
	switch prof.NFS.Version {
	case "3":
		m.editNFSVerSig.Set("NFSv3")
	case "4":
		m.editNFSVerSig.Set("NFSv4")
	default:
		m.editNFSVerSig.Set("自动")
	}
	m.editNFSOptsSig.Set(prof.NFS.ExtraOptions)

	m.editSMBHostSig.Set(prof.SMB.Host)
	smbPort := prof.SMB.Port
	if smbPort <= 0 {
		smbPort = 445
	}
	m.editSMBPortSig.Set(strconv.Itoa(smbPort))
	m.editSMBShareSig.Set(prof.SMB.Share)
	m.editSMBSubPathSig.Set(prof.SMB.SubPath)
	m.editSMBDomainSig.Set(prof.SMB.Domain)
	m.editSMBUserSig.Set(prof.SMB.Username)
	m.editSMBPassSig.Set(prof.SMB.Password)

	m.editSFTPHostSig.Set(prof.SFTP.Host)
	sftpPort := prof.SFTP.Port
	if sftpPort <= 0 {
		sftpPort = 22
	}
	m.editSFTPPortSig.Set(strconv.Itoa(sftpPort))
	m.editSFTPUserSig.Set(prof.SFTP.Username)
	m.editSFTPPassSig.Set(prof.SFTP.Password)
	m.editSFTPKeyFileSig.Set(prof.SFTP.KeyFile)
	m.editSFTPKeyPassSig.Set(prof.SFTP.KeyPassphrase)
	m.editSFTPRemoteSig.Set(prof.SFTP.RemotePath)

	m.editFTPHostSig.Set(prof.FTP.Host)
	ftpPort := prof.FTP.Port
	if ftpPort <= 0 {
		ftpPort = 21
	}
	m.editFTPPortSig.Set(strconv.Itoa(ftpPort))
	m.editFTPUserSig.Set(prof.FTP.Username)
	m.editFTPPassSig.Set(prof.FTP.Password)
	m.editFTPTLSSig.Set(mountFTPTLSModeToLabel(prof.FTP.TLSMode))
	m.editFTPRemoteSig.Set(prof.FTP.RemotePath)
	m.editFTPDisableEPSVSig.Set(prof.FTP.DisableEPSV)

	m.showConfigSig.Set(true)
	bumpSig(m.stateSig)
}

func defaultMountSuggestion(name string) string {
	if runtime.GOOS == "windows" {
		if free := mount.AvailableDriveLetters(); len(free) > 0 {
			return free[0]
		}
		return "Z:"
	}
	return mount.DefaultMountPoint(name)
}

func (a *App) buildProfileFromForm() mount.MountProfile {
	m := a.mountUI
	proto := mountProtocolIDFromLabel(m.editProtoSig.Peek())
	prof := mount.MountProfile{
		Name:            strings.TrimSpace(m.editNameSig.Peek()),
		Protocol:        proto,
		MountPoint:      strings.TrimSpace(m.editPointSig.Peek()),
		ReadOnly:        m.editReadOnlySig.Peek(),
		VFSCacheMode:    mountCacheLabelToMode(m.editCacheSig.Peek()),
		VFSCacheMaxSize: "2G",
		UpdatedAt:       time.Now(),
	}

	switch proto {
	case mount.ProtocolS3:
		preset := mountS3PresetFromLabel(m.editS3ProviderSig.Peek())
		prof.S3 = mount.S3MountConfig{
			Provider:       preset.ID,
			Endpoint:       m.editS3EndpointSig.Peek(),
			Region:         m.editS3RegionSig.Peek(),
			Bucket:         m.editS3BucketSig.Peek(),
			Prefix:         m.editS3PrefixSig.Peek(),
			AccessKey:      m.editS3AKSig.Peek(),
			SecretKey:      m.editS3SKSig.Peek(),
			ForcePathStyle: m.editS3PathStyleSig.Peek(),
		}
	case mount.ProtocolWebDAV:
		prof.WebDAV = mount.WebDAVMountConfig{
			URL:      m.editDAVURLSig.Peek(),
			Username: m.editDAVUserSig.Peek(),
			Password: m.editDAVPassSig.Peek(),
			RootPath: m.editDAVRootSig.Peek(),
		}
	case mount.ProtocolNFS:
		ver := ""
		switch m.editNFSVerSig.Peek() {
		case "NFSv3":
			ver = "3"
		case "NFSv4":
			ver = "4"
		}
		prof.NFS = mount.NFSMountConfig{
			Host:         m.editNFSHostSig.Peek(),
			ExportPath:   m.editNFSExportSig.Peek(),
			Version:      ver,
			ExtraOptions: m.editNFSOptsSig.Peek(),
		}
	case mount.ProtocolSMB:
		port, _ := strconv.Atoi(strings.TrimSpace(m.editSMBPortSig.Peek()))
		prof.SMB = mount.SMBMountConfig{
			Host:     m.editSMBHostSig.Peek(),
			Port:     port,
			Share:    m.editSMBShareSig.Peek(),
			SubPath:  m.editSMBSubPathSig.Peek(),
			Domain:   m.editSMBDomainSig.Peek(),
			Username: m.editSMBUserSig.Peek(),
			Password: m.editSMBPassSig.Peek(),
		}
	case mount.ProtocolSFTP:
		port, _ := strconv.Atoi(strings.TrimSpace(m.editSFTPPortSig.Peek()))
		prof.SFTP = mount.SFTPMountConfig{
			Host:          m.editSFTPHostSig.Peek(),
			Port:          port,
			Username:      m.editSFTPUserSig.Peek(),
			Password:      m.editSFTPPassSig.Peek(),
			KeyFile:       m.editSFTPKeyFileSig.Peek(),
			KeyPassphrase: m.editSFTPKeyPassSig.Peek(),
			RemotePath:    m.editSFTPRemoteSig.Peek(),
		}
	case mount.ProtocolFTP:
		port, _ := strconv.Atoi(strings.TrimSpace(m.editFTPPortSig.Peek()))
		prof.FTP = mount.FTPMountConfig{
			Host:        m.editFTPHostSig.Peek(),
			Port:        port,
			Username:    m.editFTPUserSig.Peek(),
			Password:    m.editFTPPassSig.Peek(),
			TLSMode:     mountFTPTLSLabelToMode(m.editFTPTLSSig.Peek()),
			RemotePath:  m.editFTPRemoteSig.Peek(),
			DisableEPSV: m.editFTPDisableEPSVSig.Peek(),
		}
	}

	prof.Normalize()
	return prof
}

func (a *App) saveMountProfileFromForm() {
	m := a.mountUI
	if m.profilesLoadErr != "" {
		a.Toast("配置文件读取失败，已禁止保存以避免覆盖原配置")
		return
	}
	prof := a.buildProfileFromForm()
	if err := prof.Validate(); err != nil {
		m.editTestMsg = err.Error()
		m.editTestErr = true
		bumpSig(m.stateSig)
		return
	}

	if m.editingIdx >= 0 && m.editingIdx < len(m.profiles.Profiles) {
		existing := m.profiles.Profiles[m.editingIdx]
		if m.editDecryptFailed && profileHasAnySecret(existing) && !profileHasAnySecret(prof) {
			m.editTestMsg = "原配置包含加密凭据，请重新输入密码/密钥后再保存"
			m.editTestErr = true
			bumpSig(m.stateSig)
			return
		}
		prof.ID = existing.ID
		prof.CreatedAt = existing.CreatedAt
		if existing.VFSCacheMaxSize != "" {
			prof.VFSCacheMaxSize = existing.VFSCacheMaxSize
		}
		if prof.Protocol == mount.ProtocolWebDAV && existing.WebDAV.Vendor != "" {
			prof.WebDAV.Vendor = existing.WebDAV.Vendor
		}
		m.profiles.Profiles[m.editingIdx] = prof
	} else {
		prof.ID = fmt.Sprintf("mnt_%d", time.Now().UnixNano())
		prof.CreatedAt = time.Now()
		m.profiles.Profiles = append(m.profiles.Profiles, prof)
	}

	if err := a.mountManager.Store().SaveProfiles(m.profiles); err != nil {
		a.Toast("保存挂载配置失败: " + err.Error())
		return
	}
	if reloaded, err := a.mountManager.Store().LoadProfiles(); err == nil {
		m.profiles = reloaded
	}
	m.showConfigSig.Set(false)
	bumpSig(m.stateSig)
	a.Toast("挂载配置已保存")
}

func (a *App) deleteMountProfile(idx int) {
	m := a.mountUI
	if m.profiles == nil || idx < 0 || idx >= len(m.profiles.Profiles) {
		return
	}
	prof := m.profiles.Profiles[idx]
	info := a.mountManager.RuntimeInfo(prof.ID)
	if info.State == mount.StateMounted || info.State == mount.StateMounting {
		a.Toast("请先卸载后再删除该配置")
		return
	}
	m.profiles.Profiles = append(m.profiles.Profiles[:idx], m.profiles.Profiles[idx+1:]...)
	if err := a.mountManager.Store().SaveProfiles(m.profiles); err != nil {
		a.Toast("删除配置失败: " + err.Error())
		return
	}
	bumpSig(m.stateSig)
	a.Toast("已删除挂载配置: " + prof.Name)
}

func (a *App) startMountProfile(prof mount.MountProfile) {
	go func() {
		timeout := 20 * time.Second
		if prof.Protocol == mount.ProtocolNFS && runtime.GOOS == "darwin" {
			timeout = 60 * time.Second
		}
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		if err := a.mountManager.Mount(ctx, prof); err != nil {
			a.Toast("挂载失败: " + err.Error())
			return
		}
		a.Toast("已挂载: " + prof.Name)
	}()
}

func (a *App) stopMountProfile(prof mount.MountProfile) {
	go func() {
		timeout := 15 * time.Second
		if prof.Protocol == mount.ProtocolNFS && runtime.GOOS == "darwin" {
			timeout = 45 * time.Second
		}
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		if err := a.mountManager.Unmount(ctx, prof.ID); err != nil {
			a.Toast("卸载失败: " + err.Error())
			return
		}
		a.Toast("已卸载: " + prof.Name)
	}()
}

func (a *App) viewMount() {
	a.ensureMountLoaded()
	m := a.mountUI

	ui.Column().Style(s.Gap(14)).Children(func() {
		PageHeader("远程挂载", "通过 Sidecar rclone 与系统原生挂载 S3、WebDAV、NFS、SMB/CIFS、SFTP、FTP/FTPS", func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Button("刷新环境").
					Disabled(func() bool {
						_ = m.stateSig.Get()
						return m.envLoading
					}).
					OnClick(func() {
						a.refreshMountEnvironment()
					})
				ui.PrimaryButton("新增挂载").
					Disabled(func() bool {
						_ = m.stateSig.Get()
						return m.profilesLoadErr != ""
					}).
					OnClick(func() {
						a.openNewMountModal()
					})
			})
		})

		ui.Dynamic(func() {
			_ = m.stateSig.Get()
			if m.profilesLoadErr == "" {
				return
			}
			AlertBanner(BadgeDanger, "挂载配置文件读取失败",
				"为防止覆盖原配置，当前已禁用保存: "+m.profilesLoadErr,
				func() {
					ui.Button("重试读取").OnClick(func() {
						a.retryLoadMountProfiles()
					})
				})
		})

		ui.Dynamic(func() {
			_ = m.stateSig.Get()
			if len(m.staleRecords) == 0 {
				return
			}
			AlertBanner(BadgeWarning,
				fmt.Sprintf("检测到 %d 个上次异常残留的挂载点", len(m.staleRecords)),
				"如对应目录无法访问或卡顿，建议先执行一键强制清理。",
				func() {
					ui.Button("强制清理").
						Disabled(func() bool {
							_ = m.stateSig.Get()
							return m.cleaningStale
						}).
						OnClick(func() {
							m.cleaningStale = true
							bumpSig(m.stateSig)
							go func() {
								ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
								defer cancel()
								errs := a.mountManager.CleanupStaleMounts(ctx)
								a.updateSignals(func() {
									m.cleaningStale = false
									m.staleRecords = a.mountManager.DetectStaleMounts()
								}, m.stateSig)
								if len(errs) > 0 {
									a.Toast("部分残留挂载清理失败，请手动检查")
								} else {
									a.Toast("已清理全部残留挂载点")
								}
							}()
						})
				})
		})

		Card("挂载引擎与本地环境", IconMount, func() {
			ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
				ui.Button("指定 rclone").
					Disabled(func() bool {
						_ = m.stateSig.Get()
						return m.profilesLoadErr != ""
					}).
					OnClick(func() {
						go func() {
							paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
								Title: "选择自定义 rclone 可执行文件",
							})
							if err == nil && len(paths) > 0 {
								a.updateSignals(func() {
									if m.profiles == nil {
										return
									}
									m.profiles.CustomRclonePath = paths[0]
									a.mountManager.SetCustomRclonePath(paths[0])
									if sErr := a.mountManager.Store().SaveProfiles(m.profiles); sErr != nil {
										a.Toast("保存 rclone 路径失败: " + sErr.Error())
									} else {
										a.Toast("已设置自定义 rclone 路径")
									}
									a.refreshMountEnvironment()
								}, m.stateSig)
							}
						}()
					})
				ui.Show(func() bool {
					_ = m.stateSig.Get()
					return m.profiles != nil && m.profiles.CustomRclonePath != ""
				}, func() {
					ui.Button("清除自定义").OnClick(func() {
						m.profiles.CustomRclonePath = ""
						a.mountManager.SetCustomRclonePath("")
						_ = a.mountManager.Store().SaveProfiles(m.profiles)
						bumpSig(m.stateSig)
						a.refreshMountEnvironment()
						a.Toast("已恢复默认 rclone 查找策略")
					})
				})
				ui.Button("配置目录").OnClick(func() {
					_ = storage.OpenConfigFolder()
					ui.Current().Toast("已在系统文件管理器中打开配置目录")
				})
			})
		}, func() {
			ui.Dynamic(func() {
				_ = m.stateSig.Get()
				if m.envLoading && !m.envLoaded {
					ui.Text("正在检测本地 rclone 与系统挂载环境...").Style(s.FontSize(11), s.TextColor(colTextMuted))
					return
				}

				env := m.env
				ui.Column().Style(s.Gap(8)).Children(func() {
					ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
						if env.RcloneFound {
							srcLabel := "PATH"
							switch env.RcloneSource {
							case mount.RcloneSourceBundled:
								srcLabel = "随包内置"
							case mount.RcloneSourceCustom:
								srcLabel = "自定义"
							}
							StatusBadge(fmt.Sprintf("rclone %s (%s)", env.RcloneVersion, srcLabel), BadgeSuccess)
						} else {
							StatusBadge("未检测到 rclone", BadgeDanger)
						}

						switch env.Platform {
						case "darwin":
							if env.NFSMountAvailable {
								StatusBadge("macOS 原生 nfsmount 就绪（零驱动）", BadgeSuccess)
							} else {
								StatusBadge("缺少 mount_nfs", BadgeWarning)
							}
						case "linux":
							if env.FUSEAvailable {
								StatusBadge("Linux FUSE 就绪", BadgeSuccess)
							} else {
								StatusBadge("缺少 /dev/fuse 或 fusermount", BadgeWarning)
							}
						case "windows":
							if env.WinFspInstalled {
								StatusBadge("WinFsp 驱动已安装", BadgeSuccess)
							} else {
								StatusBadge("未安装 WinFsp 驱动", BadgeWarning)
							}
						}

						if env.NFSMountAvailable {
							StatusBadge("原生 NFS 支持", BadgeNeutral)
						}
					})

					if env.RcloneFound {
						ui.Text("引擎路径: "+env.RclonePath).Style(s.FontSize(10), s.Font("monospace"), s.TextColor(colTextMuted), s.MaxLines(1))
					} else {
						ui.Text("未找到随包或系统 PATH 中的 rclone；NFS 原生挂载仍可独立使用，S3/WebDAV/SMB/SFTP/FTP 需要 rclone。").
							Style(s.FontSize(11), s.TextColor(colTextSecondary))
					}

					if env.Platform == "windows" && !env.WinFspInstalled && env.WinFspInstallerPath != "" {
						ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
							ui.Text("检测到随包 WinFsp 安装程序，安装后即可在 Windows 上挂载远程盘符。").
								Style(s.FontSize(11), s.TextColor(colTextSecondary))
							ui.Button("安装本地 WinFsp").OnClick(func() {
								if err := mount.LaunchWinFspInstaller(env.WinFspInstallerPath); err != nil {
									a.Toast("启动 WinFsp 安装失败: " + err.Error())
								} else {
									a.Toast("已启动本地 WinFsp 安装向导，安装完成后请点击“刷新环境”")
								}
							})
						})
					}
				})
			})
		})

		ui.Dynamic(func() {
			_ = m.stateSig.Get()
			if m.profiles == nil || len(m.profiles.Profiles) == 0 {
				Card("", nil, nil, func() {
					ui.Column().Style(s.Padding(24, 12), s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Icon(IconMount).Style(s.Width(28), s.Height(28), s.TextColor(colTextMuted))
						ui.Text("暂无远程挂载配置").Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(colText))
						ui.Text("支持将 S3 / R2 / MinIO / OSS / WebDAV / SMB / SFTP / FTP / NFS 一键挂载为本地目录或盘符。").
							Style(s.FontSize(11), s.TextColor(colTextMuted))
						ui.PrimaryButton("创建第一个挂载").OnClick(func() {
							a.openNewMountModal()
						})
					})
				})
				return
			}

			ui.Column().Style(s.Gap(10)).Children(func() {
				for idx, prof := range m.profiles.Profiles {
					i := idx
					p := prof
					info := a.mountManager.RuntimeInfo(p.ID)

					stateLabel := "已停止"
					stateTone := BadgeNeutral
					switch info.State {
					case mount.StateMounted:
						stateLabel = "已挂载"
						stateTone = BadgeSuccess
					case mount.StateMounting:
						stateLabel = "挂载中..."
						stateTone = BadgeAccent
					case mount.StateUnmounting:
						stateLabel = "卸载中..."
						stateTone = BadgeWarning
					case mount.StateError:
						stateLabel = "异常"
						stateTone = BadgeDanger
					}

					busy := info.State == mount.StateMounting || info.State == mount.StateUnmounting
					mounted := info.State == mount.StateMounted
					canRetryUnmount := info.State == mount.StateError && info.ActiveHandle
					displayPoint := p.MountPoint
					if info.MountPoint != "" {
						displayPoint = info.MountPoint
					}

					Card(p.Name, IconMount, func() {
						ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
							StatusBadge(mountShortTag(p.Protocol), BadgeAccent)
							if p.ReadOnly {
								StatusBadge("只读", BadgeNeutral)
							}
							StatusBadge(stateLabel, stateTone)
						})
					}, func() {
						ui.Column().Style(s.Gap(8)).Children(func() {
							ui.Column().Style(s.Gap(3)).Children(func() {
								ui.Text("远程源: "+p.DisplayEndpoint()).Style(s.FontSize(11), s.Font("monospace"), s.TextColor(colTextSecondary), s.MaxLines(1))
								ui.Text("挂载点: "+displayPoint).Style(s.FontSize(11), s.Font("monospace"), s.TextColor(colTextMuted), s.MaxLines(1))
							})

							if info.LastError != "" {
								ui.Text("错误: "+info.LastError).Style(s.FontSize(11), s.TextColor(colDanger))
							}

							ui.Row().Style(s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
								ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
									if mounted {
										DangerButton("卸载", func() bool { return busy }, func() {
											a.stopMountProfile(p)
										})
										ui.Button("打开目录").OnClick(func() {
											if err := mount.OpenMountPoint(displayPoint); err != nil {
												a.Toast(err.Error())
											}
										})
									} else if canRetryUnmount {
										DangerButton("重试卸载", func() bool { return busy }, func() {
											a.stopMountProfile(p)
										})
									} else {
										ui.PrimaryButton("挂载").
											Disabled(func() bool { return busy }).
											OnClick(func() {
												a.startMountProfile(p)
											})
									}

									ui.Button("日志").OnClick(func() {
										m.logProfileID = p.ID
										m.logProfileName = p.Name
										a.syncMountLogText()
										m.logModalOpen.Store(true)
										m.showLogSig.Set(true)
										bumpSig(m.logSig)
									})
								})

								ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
									ui.Button("编辑").
										Disabled(func() bool { return mounted || busy || canRetryUnmount }).
										OnClick(func() {
											a.openEditMountModal(i)
										})
									ui.Button("删除").
										Disabled(func() bool { return mounted || busy || canRetryUnmount }).
										OnClick(func() {
											a.deleteMountProfile(i)
										})
								})
							})
						})
					})
				}
			})
		})
	})

	a.viewMountConfigModal()
	a.viewMountLogModal()
}

func (a *App) viewMountConfigModal() {
	m := a.mountUI

	ui.Dialog(m.showConfigSig, func(panel ui.Element) {
		ModalShell(520, func() {
			ui.Text(func() string {
				_ = m.stateSig.Get()
				if m.editingIdx >= 0 {
					return "编辑远程挂载配置"
				}
				return "新增远程挂载配置"
			}).Style(s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(colText))

			ui.Column().Style(s.Gap(10)).Children(func() {
				ui.Row().Style(s.Gap(10)).Children(func() {
					ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
						SectionLabel("挂载协议")
						ui.Select(m.editProtoSig, mountProtocolLabels()).OnChange(func() {
							m.editTestMsg = ""
							bumpSig(m.stateSig)
						})
					})
					ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
						SectionLabel("显示名称")
						ui.TextInput(m.editNameSig).
							Placeholder("例如: 阿里云 OSS 素材库").
							OnChange(func() {
								if m.editingIdx < 0 && m.editPointAuto && runtime.GOOS != "windows" {
									m.editPointSig.Set(defaultMountSuggestion(m.editNameSig.Peek()))
								}
							})
					})
				})

				ui.Column().Style(s.Gap(4)).Children(func() {
					SectionLabel("本地挂载路径 / 盘符")
					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						placeholder := "例如: ~/Mounts/my-remote"
						if runtime.GOOS == "windows" {
							placeholder = "盘符如 Z: 或空文件夹路径"
						}
						ui.TextInput(m.editPointSig).
							Placeholder(placeholder).
							Style(s.Font("monospace"), s.Grow(1)).
							OnChange(func() {
								m.editPointAuto = false
							})
						ui.Button("浏览目录").OnClick(func() {
							go func() {
								paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
									Title:     "选择本地挂载目录",
									Directory: true,
								})
								if err == nil && len(paths) > 0 {
									a.updateSignals(func() {
										m.editPointAuto = false
										m.editPointSig.Set(paths[0])
									}, m.stateSig)
								}
							}()
						})
					})
				})

				ui.DynamicOn(m.editProtoSig.Get, func(protoLabel string) {
					proto := mountProtocolIDFromLabel(protoLabel)
					switch proto {
					case mount.ProtocolS3:
						a.viewMountFormS3()
					case mount.ProtocolWebDAV:
						a.viewMountFormWebDAV()
					case mount.ProtocolNFS:
						a.viewMountFormNFS()
					case mount.ProtocolSMB:
						a.viewMountFormSMB()
					case mount.ProtocolSFTP:
						a.viewMountFormSFTP()
					case mount.ProtocolFTP:
						a.viewMountFormFTP()
					}
				})

				ui.Row().Style(s.Gap(12), s.Align(s.Center), s.Wrap(true)).Children(func() {
					ui.Checkbox(m.editReadOnlySig, "只读挂载")
					ui.Show(func() bool {
						return mountProtocolIDFromLabel(m.editProtoSig.Get()) != mount.ProtocolNFS
					}, func() {
						ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
							ui.Text("VFS 缓存:").Style(s.FontSize(11), s.TextColor(colTextSecondary))
							ui.Select(m.editCacheSig, mountCacheLabels())
						})
					})
				})

				ui.Show(func() bool {
					_ = m.stateSig.Get()
					return m.editTestMsg != ""
				}, func() {
					ui.Text(func() string {
						_ = m.stateSig.Get()
						return m.editTestMsg
					}).Style(s.FontSize(11), s.TextColor(func() s.Color {
						_ = m.stateSig.Get()
						if m.editTestErr {
							return pal().Danger
						}
						return pal().Success
					}))
				})
			})

			ui.Row().Style(s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
				ui.Button("测试连接").
					Disabled(func() bool {
						_ = m.stateSig.Get()
						return m.editTesting
					}).
					OnClick(func() {
						prof := a.buildProfileFromForm()
						if err := prof.Validate(); err != nil {
							m.editTestMsg = err.Error()
							m.editTestErr = true
							bumpSig(m.stateSig)
							return
						}
						m.editTesting = true
						m.editTestMsg = "正在测试远程连接..."
						m.editTestErr = false
						bumpSig(m.stateSig)
						go func() {
							ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
							defer cancel()
							err := a.mountManager.TestConnection(ctx, prof)
							a.updateSignals(func() {
								m.editTesting = false
								if err != nil {
									m.editTestMsg = err.Error()
									m.editTestErr = true
								} else {
									m.editTestMsg = "连接成功，远程存储可正常访问"
									m.editTestErr = false
								}
							}, m.stateSig)
						}()
					})

				ui.Row().Style(s.Gap(8)).Children(func() {
					ui.Button("取消").OnClick(func() {
						m.showConfigSig.Set(false)
					})
					ui.PrimaryButton("保存配置").OnClick(func() {
						a.saveMountProfileFromForm()
					})
				})
			})
		})
	})
}

func (a *App) secretToggleButton() {
	m := a.mountUI
	btn := ui.ButtonBase().
		Style(
			s.Padding(2, 6), s.Radius(4), s.Gap(4), s.Align(s.Center), s.Cursor(s.CursorPointer),
			s.Dynamic(func() s.Attr {
				return s.Hover(s.Background(pal().SurfaceHover))
			}),
		).
		OnClick(func() {
			m.secretVisSig.Set(!m.secretVisSig.Peek())
		})
	btn.Children(func() {
		ui.Show(m.secretVisSig.Get, func() {
			ui.Icon(IconEyeOff).Style(s.Width(12), s.Height(12), s.TextColor(colTextMuted))
			ui.Text("隐藏").Style(s.FontSize(10), s.TextColor(colTextMuted))
		}, func() {
			ui.Icon(IconEye).Style(s.Width(12), s.Height(12), s.TextColor(colTextMuted))
			ui.Text("显示").Style(s.FontSize(10), s.TextColor(colTextMuted))
		})
	})
}

func (a *App) viewMountFormS3() {
	m := a.mountUI
	ui.Column().Style(s.Gap(8)).Children(func() {
		ui.Row().Style(s.Gap(10)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
				SectionLabel("服务商预设")
				ui.Select(m.editS3ProviderSig, mountS3ProviderLabels()).OnChange(func() {
					preset := mountS3PresetFromLabel(m.editS3ProviderSig.Peek())
					m.editS3PathStyleSig.Set(preset.DefaultForcePathStyle)
				})
			})
			ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
				SectionLabel("Region (可选)")
				ui.TextInput(m.editS3RegionSig).Placeholder("例如: us-east-1 / auto").Style(s.Font("monospace"))
			})
		})

		SectionLabel("Endpoint")
		ui.TextInput(m.editS3EndpointSig).Placeholder("输入对象存储 Endpoint 或内网 IP:端口").Style(s.Font("monospace"))

		ui.Row().Style(s.Gap(10)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
				SectionLabel("Bucket")
				ui.TextInput(m.editS3BucketSig).Placeholder("存储桶名称").Style(s.Font("monospace"))
			})
			ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
				SectionLabel("子目录前缀 (可选)")
				ui.TextInput(m.editS3PrefixSig).Placeholder("例如: photos/2026").Style(s.Font("monospace"))
			})
		})

		ui.Row().Style(s.Gap(10)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
				SectionLabel("Access Key")
				ui.TextInput(m.editS3AKSig).Placeholder("Access Key ID").Style(s.Font("monospace"))
			})
			ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
				ui.Row().Style(s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
					SectionLabel("Secret Key")
					a.secretToggleButton()
				})
				ui.TextInput(m.editS3SKSig).
					Placeholder("Secret Access Key").
					Password(func() bool { return !m.secretVisSig.Get() }).
					Style(s.Font("monospace"))
			})
		})

		ui.Checkbox(m.editS3PathStyleSig, "强制 Path-Style 访问（MinIO / 自建对象存储建议开启）")
	})
}

func (a *App) viewMountFormWebDAV() {
	m := a.mountUI
	ui.Column().Style(s.Gap(8)).Children(func() {
		SectionLabel("WebDAV URL")
		ui.TextInput(m.editDAVURLSig).Placeholder("输入完整 WebDAV 服务地址（含 http/https 协议头）").Style(s.Font("monospace"))

		ui.Row().Style(s.Gap(10)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
				SectionLabel("账号 (可选)")
				ui.TextInput(m.editDAVUserSig).Placeholder("username").Style(s.Font("monospace"))
			})
			ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
				ui.Row().Style(s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
					SectionLabel("密码 (可选)")
					a.secretToggleButton()
				})
				ui.TextInput(m.editDAVPassSig).
					Placeholder("password").
					Password(func() bool { return !m.secretVisSig.Get() }).
					Style(s.Font("monospace"))
			})
		})

		SectionLabel("远程子目录 (可选)")
		ui.TextInput(m.editDAVRootSig).Placeholder("/").Style(s.Font("monospace"))
	})
}

func (a *App) viewMountFormNFS() {
	m := a.mountUI
	ui.Column().Style(s.Gap(8)).Children(func() {
		ui.Row().Style(s.Gap(10)).Children(func() {
			ui.Column().Style(s.Grow(2), s.Gap(4)).Children(func() {
				SectionLabel("NFS 服务器地址")
				ui.TextInput(m.editNFSHostSig).Placeholder("例如: 192.168.1.20").Style(s.Font("monospace"))
			})
			ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
				SectionLabel("NFS 版本")
				ui.Select(m.editNFSVerSig, []string{"自动", "NFSv3", "NFSv4"})
			})
		})

		SectionLabel("导出路径 (Export Path)")
		ui.TextInput(m.editNFSExportSig).Placeholder("例如: /volume1/media").Style(s.Font("monospace"))

		SectionLabel("附加挂载参数 (可选)")
		ui.TextInput(m.editNFSOptsSig).Placeholder("例如: nolock,rsize=32768").Style(s.Font("monospace"))
	})
}

func (a *App) viewMountFormSMB() {
	m := a.mountUI
	ui.Column().Style(s.Gap(8)).Children(func() {
		ui.Row().Style(s.Gap(10)).Children(func() {
			ui.Column().Style(s.Grow(3), s.Gap(4)).Children(func() {
				SectionLabel("SMB 服务器地址")
				ui.TextInput(m.editSMBHostSig).Placeholder("例如: 192.168.1.20").Style(s.Font("monospace"))
			})
			ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
				SectionLabel("端口")
				ui.TextInput(m.editSMBPortSig).Placeholder("445").Style(s.Font("monospace"))
			})
		})

		ui.Row().Style(s.Gap(10)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
				SectionLabel("共享名 (Share)")
				ui.TextInput(m.editSMBShareSig).Placeholder("例如: public").Style(s.Font("monospace"))
			})
			ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
				SectionLabel("子目录 (可选)")
				ui.TextInput(m.editSMBSubPathSig).Placeholder("例如: docs").Style(s.Font("monospace"))
			})
		})

		ui.Row().Style(s.Gap(10)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
				SectionLabel("账号 (可选)")
				ui.TextInput(m.editSMBUserSig).Placeholder("username").Style(s.Font("monospace"))
			})
			ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
				ui.Row().Style(s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
					SectionLabel("密码 (可选)")
					a.secretToggleButton()
				})
				ui.TextInput(m.editSMBPassSig).
					Placeholder("password").
					Password(func() bool { return !m.secretVisSig.Get() }).
					Style(s.Font("monospace"))
			})
		})

		SectionLabel("域 / Workgroup (可选)")
		ui.TextInput(m.editSMBDomainSig).Placeholder("WORKGROUP").Style(s.Font("monospace"))
	})
}

func (a *App) viewMountFormSFTP() {
	m := a.mountUI
	ui.Column().Style(s.Gap(8)).Children(func() {
		ui.Row().Style(s.Gap(10)).Children(func() {
			ui.Column().Style(s.Grow(3), s.Gap(4)).Children(func() {
				SectionLabel("主机地址")
				ui.TextInput(m.editSFTPHostSig).Placeholder("例如: 10.0.0.5").Style(s.Font("monospace"))
			})
			ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
				SectionLabel("端口")
				ui.TextInput(m.editSFTPPortSig).Placeholder("22").Style(s.Font("monospace"))
			})
		})

		ui.Row().Style(s.Gap(10)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
				SectionLabel("用户名")
				ui.TextInput(m.editSFTPUserSig).Placeholder("ubuntu / root").Style(s.Font("monospace"))
			})
			ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
				ui.Row().Style(s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
					SectionLabel("密码 (与私钥二选一)")
					a.secretToggleButton()
				})
				ui.TextInput(m.editSFTPPassSig).
					Placeholder("SSH 密码").
					Password(func() bool { return !m.secretVisSig.Get() }).
					Style(s.Font("monospace"))
			})
		})

		ui.Row().Style(s.Gap(10)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
				SectionLabel("私钥路径 (可选)")
				ui.TextInput(m.editSFTPKeyFileSig).Placeholder("~/.ssh/id_ed25519").Style(s.Font("monospace"))
			})
			ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
				SectionLabel("私钥口令 (可选)")
				ui.TextInput(m.editSFTPKeyPassSig).
					Placeholder("Passphrase").
					Password(func() bool { return !m.secretVisSig.Get() }).
					Style(s.Font("monospace"))
			})
		})

		SectionLabel("远程目录")
		ui.TextInput(m.editSFTPRemoteSig).Placeholder("/").Style(s.Font("monospace"))
	})
}

func (a *App) viewMountFormFTP() {
	m := a.mountUI
	ui.Column().Style(s.Gap(8)).Children(func() {
		ui.Row().Style(s.Gap(10)).Children(func() {
			ui.Column().Style(s.Grow(3), s.Gap(4)).Children(func() {
				SectionLabel("FTP 主机地址")
				ui.TextInput(m.editFTPHostSig).Placeholder("例如: 192.168.1.30").Style(s.Font("monospace"))
			})
			ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
				SectionLabel("端口")
				ui.TextInput(m.editFTPPortSig).Placeholder("21").Style(s.Font("monospace"))
			})
		})

		ui.Row().Style(s.Gap(10)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
				SectionLabel("加密模式")
				ui.Select(m.editFTPTLSSig, mountFTPTLSLabels())
			})
			ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
				SectionLabel("远程目录")
				ui.TextInput(m.editFTPRemoteSig).Placeholder("/").Style(s.Font("monospace"))
			})
		})

		ui.Row().Style(s.Gap(10)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
				SectionLabel("账号 (留空默认 anonymous)")
				ui.TextInput(m.editFTPUserSig).Placeholder("anonymous").Style(s.Font("monospace"))
			})
			ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
				ui.Row().Style(s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
					SectionLabel("密码 (可选)")
					a.secretToggleButton()
				})
				ui.TextInput(m.editFTPPassSig).
					Placeholder("password").
					Password(func() bool { return !m.secretVisSig.Get() }).
					Style(s.Font("monospace"))
			})
		})

		ui.Checkbox(m.editFTPDisableEPSVSig, "禁用 EPSV（兼容老旧 NAT / FTP 服务端）")
	})
}

func (a *App) syncMountLogText() {
	m := a.mountUI
	info := a.mountManager.RuntimeInfo(m.logProfileID)
	if len(info.Logs) == 0 {
		m.logTextSig.Set("暂无运行日志")
		return
	}
	m.logTextSig.Set(strings.Join(info.Logs, "\n"))
}

func (a *App) viewMountLogModal() {
	m := a.mountUI

	ui.Dialog(m.showLogSig, func(panel ui.Element) {
		ModalShell(500, func() {
			ui.Row().Style(s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(10)).Children(func() {
				ui.Text(func() string {
					_ = m.logSig.Get()
					return "挂载运行日志 · " + m.logProfileName
				}).Style(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(colText), s.Grow(1), s.MinWidth(0), s.MaxLines(1))

				CopyButton(func() string {
					info := a.mountManager.RuntimeInfo(m.logProfileID)
					return strings.Join(info.Logs, "\n")
				})
			})

			ui.TextArea(m.logTextSig).
				ReadOnly(true).
				Style(s.Width(s.Fill), s.Height(320), s.Font("monospace"), s.FontSize(11))

			ui.Row().Style(s.Justify(s.End)).Children(func() {
				ui.Button("关闭").OnClick(func() {
					m.logModalOpen.Store(false)
					m.showLogSig.Set(false)
				})
			})
		})
	})
}
