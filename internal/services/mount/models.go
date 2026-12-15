package mount

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const (
	ProtocolS3     = "s3"
	ProtocolWebDAV = "webdav"
	ProtocolNFS    = "nfs"
	ProtocolSMB    = "smb"
	ProtocolSFTP   = "sftp"
	ProtocolFTP    = "ftp"
)

const (
	FTPTLSNone     = "none"
	FTPTLSExplicit = "explicit"
	FTPTLSImplicit = "implicit"
)

const (
	VFSCacheOff     = "off"
	VFSCacheMinimal = "minimal"
	VFSCacheWrites  = "writes"
	VFSCacheFull    = "full"
)

const (
	EngineRclone = "rclone"
	EngineNative = "native"
)

type MountState string

const (
	StateStopped    MountState = "stopped"
	StateMounting   MountState = "mounting"
	StateMounted    MountState = "mounted"
	StateUnmounting MountState = "unmounting"
	StateError      MountState = "error"
)

// ProtocolOption describes a user-selectable mount protocol for the UI.
type ProtocolOption struct {
	ID    string
	Label string
	Hint  string
}

var SupportedProtocols = []ProtocolOption{
	{ID: ProtocolS3, Label: "S3 及兼容对象存储", Hint: "AWS S3 / Cloudflare R2 / MinIO / 阿里云 OSS / 腾讯云 COS / 七牛"},
	{ID: ProtocolWebDAV, Label: "WebDAV", Hint: "群晖 NAS / Nextcloud / Alist / OpenList"},
	{ID: ProtocolSMB, Label: "SMB / CIFS", Hint: "NAS 共享文件夹 / Windows 局域网共享"},
	{ID: ProtocolSFTP, Label: "SFTP (SSH)", Hint: "Linux 服务器 / VPS 远程目录"},
	{ID: ProtocolFTP, Label: "FTP / FTPS", Hint: "标准 FTP、显式/隐式 TLS 加密传输"},
	{ID: ProtocolNFS, Label: "NFS", Hint: "NAS / Linux NFS 导出目录（系统原生挂载）"},
}

// S3ProviderPreset maps common S3-compatible providers to rclone s3 backend values.
type S3ProviderPreset struct {
	ID                    string
	Label                 string
	RcloneProvider        string
	EndpointPlaceholder   string
	DefaultForcePathStyle bool
}

var S3ProviderPresets = []S3ProviderPreset{
	{ID: "aws", Label: "Amazon AWS S3", RcloneProvider: "AWS", EndpointPlaceholder: "s3.us-east-1.amazonaws.com", DefaultForcePathStyle: false},
	{ID: "r2", Label: "Cloudflare R2", RcloneProvider: "Cloudflare", EndpointPlaceholder: "<account_id>.r2.cloudflarestorage.com", DefaultForcePathStyle: false},
	{ID: "minio", Label: "MinIO", RcloneProvider: "Minio", EndpointPlaceholder: "192.168.1.10:9000", DefaultForcePathStyle: true},
	{ID: "aliyun", Label: "阿里云 OSS", RcloneProvider: "Alibaba", EndpointPlaceholder: "oss-cn-hangzhou.aliyuncs.com", DefaultForcePathStyle: false},
	{ID: "tencent", Label: "腾讯云 COS", RcloneProvider: "TencentCOS", EndpointPlaceholder: "cos.ap-guangzhou.myqcloud.com", DefaultForcePathStyle: false},
	{ID: "qiniu", Label: "七牛云 Kodo", RcloneProvider: "Qiniu", EndpointPlaceholder: "s3-cn-east-1.qiniucs.com", DefaultForcePathStyle: false},
	{ID: "other", Label: "其他 S3 兼容", RcloneProvider: "Other", EndpointPlaceholder: "s3.example.com", DefaultForcePathStyle: true},
}

func FindS3ProviderPreset(id string) S3ProviderPreset {
	for _, p := range S3ProviderPresets {
		if strings.EqualFold(p.ID, id) || strings.EqualFold(p.RcloneProvider, id) {
			return p
		}
	}
	return S3ProviderPresets[len(S3ProviderPresets)-1]
}

type S3MountConfig struct {
	Provider       string `json:"provider"`
	Endpoint       string `json:"endpoint"`
	Region         string `json:"region,omitempty"`
	Bucket         string `json:"bucket"`
	Prefix         string `json:"prefix,omitempty"`
	AccessKey      string `json:"access_key"`
	SecretKey      string `json:"secret_key"` // Encrypted at rest ("enc:...")
	ForcePathStyle bool   `json:"force_path_style,omitempty"`
}

type WebDAVMountConfig struct {
	URL      string `json:"url"`
	Vendor   string `json:"vendor,omitempty"` // other / nextcloud / owncloud / sharepoint
	Username string `json:"username,omitempty"`
	Password string `json:"password,omitempty"` // Encrypted at rest ("enc:...")
	RootPath string `json:"root_path,omitempty"`
}

type NFSMountConfig struct {
	Host         string `json:"host"`
	ExportPath   string `json:"export_path"`
	Version      string `json:"version,omitempty"` // "", "3", "4"
	ExtraOptions string `json:"extra_options,omitempty"`
}

type SMBMountConfig struct {
	Host     string `json:"host"`
	Port     int    `json:"port,omitempty"`
	Share    string `json:"share"`
	SubPath  string `json:"sub_path,omitempty"`
	Domain   string `json:"domain,omitempty"`
	Username string `json:"username,omitempty"`
	Password string `json:"password,omitempty"` // Encrypted at rest ("enc:...")
}

type SFTPMountConfig struct {
	Host          string `json:"host"`
	Port          int    `json:"port,omitempty"`
	RemotePath    string `json:"remote_path,omitempty"`
	Username      string `json:"username"`
	Password      string `json:"password,omitempty"`       // Encrypted at rest ("enc:...")
	KeyFile       string `json:"key_file,omitempty"`       // Path to private key
	KeyPassphrase string `json:"key_passphrase,omitempty"` // Encrypted at rest ("enc:...")
}

type FTPMountConfig struct {
	Host        string `json:"host"`
	Port        int    `json:"port,omitempty"`
	RemotePath  string `json:"remote_path,omitempty"`
	Username    string `json:"username,omitempty"`
	Password    string `json:"password,omitempty"` // Encrypted at rest ("enc:...")
	TLSMode     string `json:"tls_mode,omitempty"` // none / explicit / implicit
	DisableEPSV bool   `json:"disable_epsv,omitempty"`
}

type MountProfile struct {
	ID              string            `json:"id"`
	Name            string            `json:"name"`
	Protocol        string            `json:"protocol"`
	MountPoint      string            `json:"mount_point"`
	ReadOnly        bool              `json:"read_only,omitempty"`
	VFSCacheMode    string            `json:"vfs_cache_mode,omitempty"`
	VFSCacheMaxSize string            `json:"vfs_cache_max_size,omitempty"`
	S3              S3MountConfig     `json:"s3,omitempty"`
	WebDAV          WebDAVMountConfig `json:"webdav,omitempty"`
	NFS             NFSMountConfig    `json:"nfs,omitempty"`
	SMB             SMBMountConfig    `json:"smb,omitempty"`
	SFTP            SFTPMountConfig   `json:"sftp,omitempty"`
	FTP             FTPMountConfig    `json:"ftp,omitempty"`
	CreatedAt       time.Time         `json:"created_at"`
	UpdatedAt       time.Time         `json:"updated_at"`
}

type MountProfilesFile struct {
	Version          int            `json:"version"`
	CustomRclonePath string         `json:"custom_rclone_path,omitempty"`
	Profiles         []MountProfile `json:"profiles"`
}

// ActiveMountRecord is persisted in mount_state.json to detect and clean up
// stale mounts after an unexpected crash or forced exit.
type ActiveMountRecord struct {
	ProfileID   string    `json:"profile_id"`
	ProfileName string    `json:"profile_name"`
	Protocol    string    `json:"protocol"`
	MountPoint  string    `json:"mount_point"`
	PID         int       `json:"pid,omitempty"`
	Engine      string    `json:"engine"`
	StartedAt   time.Time `json:"started_at"`
}

type MountStateFile struct {
	Version int                 `json:"version"`
	Active  []ActiveMountRecord `json:"active"`
}

// MountRuntimeInfo is an immutable snapshot exposed to the UI layer.
type MountRuntimeInfo struct {
	ProfileID    string
	State        MountState
	MountPoint   string
	PID          int
	Engine       string
	ActiveHandle bool
	StartedAt    time.Time
	LastError    string
	Logs         []string
}

// expandHomePath expands a leading "~" or "~/" (or "~\" on Windows) to the
// current user's home directory.
func expandHomePath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" || p[0] != '~' {
		return p
	}
	if len(p) > 1 && p[1] != '/' && p[1] != '\\' {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return p
	}
	if len(p) == 1 {
		return home
	}
	return filepath.Join(home, p[2:])
}

// Normalize fills sensible defaults on a profile copy before validation or save.
func (p *MountProfile) Normalize() {
	p.Name = strings.TrimSpace(p.Name)
	p.Protocol = strings.ToLower(strings.TrimSpace(p.Protocol))
	p.MountPoint = expandHomePath(p.MountPoint)

	if p.VFSCacheMode == "" {
		p.VFSCacheMode = VFSCacheWrites
	}
	if p.VFSCacheMaxSize == "" {
		p.VFSCacheMaxSize = "2G"
	}

	switch p.Protocol {
	case ProtocolS3:
		p.S3.Provider = strings.TrimSpace(p.S3.Provider)
		if p.S3.Provider == "" {
			p.S3.Provider = "other"
		}
		p.S3.Endpoint = strings.TrimSpace(p.S3.Endpoint)
		p.S3.Region = strings.TrimSpace(p.S3.Region)
		p.S3.Bucket = strings.Trim(strings.TrimSpace(p.S3.Bucket), "/")
		p.S3.Prefix = strings.Trim(strings.TrimSpace(p.S3.Prefix), "/")
		p.S3.AccessKey = strings.TrimSpace(p.S3.AccessKey)
	case ProtocolWebDAV:
		p.WebDAV.URL = strings.TrimSpace(p.WebDAV.URL)
		p.WebDAV.Username = strings.TrimSpace(p.WebDAV.Username)
		p.WebDAV.RootPath = strings.TrimSpace(p.WebDAV.RootPath)
		if p.WebDAV.Vendor == "" {
			p.WebDAV.Vendor = "other"
		}
	case ProtocolNFS:
		p.NFS.Host = strings.TrimSpace(p.NFS.Host)
		p.NFS.ExportPath = strings.TrimSpace(p.NFS.ExportPath)
		p.NFS.Version = strings.TrimSpace(p.NFS.Version)
		p.NFS.ExtraOptions = strings.TrimSpace(p.NFS.ExtraOptions)
	case ProtocolSMB:
		p.SMB.Host = strings.TrimSpace(p.SMB.Host)
		if p.SMB.Port <= 0 {
			p.SMB.Port = 445
		}
		p.SMB.Share = strings.Trim(strings.TrimSpace(p.SMB.Share), "/\\")
		p.SMB.SubPath = strings.Trim(strings.TrimSpace(p.SMB.SubPath), "/\\")
		p.SMB.Domain = strings.TrimSpace(p.SMB.Domain)
		p.SMB.Username = strings.TrimSpace(p.SMB.Username)
	case ProtocolSFTP:
		p.SFTP.Host = strings.TrimSpace(p.SFTP.Host)
		if p.SFTP.Port <= 0 {
			p.SFTP.Port = 22
		}
		p.SFTP.RemotePath = strings.TrimSpace(p.SFTP.RemotePath)
		p.SFTP.Username = strings.TrimSpace(p.SFTP.Username)
		p.SFTP.KeyFile = expandHomePath(p.SFTP.KeyFile)
	case ProtocolFTP:
		p.FTP.Host = strings.TrimSpace(p.FTP.Host)
		if p.FTP.Port <= 0 {
			p.FTP.Port = 21
		}
		p.FTP.RemotePath = strings.TrimSpace(p.FTP.RemotePath)
		p.FTP.Username = strings.TrimSpace(p.FTP.Username)
		if p.FTP.TLSMode == "" {
			p.FTP.TLSMode = FTPTLSNone
		}
	}
}

// Validate checks required fields for the selected protocol.
func (p MountProfile) Validate() error {
	p.Normalize()
	if p.Name == "" {
		return fmt.Errorf("请填写挂载名称")
	}
	if p.MountPoint == "" {
		return fmt.Errorf("请填写本地挂载路径或盘符")
	}

	switch p.Protocol {
	case ProtocolS3:
		if p.S3.Bucket == "" {
			return fmt.Errorf("S3 Bucket 不能为空")
		}
		if p.S3.Provider != "aws" && p.S3.Endpoint == "" {
			return fmt.Errorf("S3 Endpoint 不能为空")
		}
		if p.S3.AccessKey == "" {
			return fmt.Errorf("S3 Access Key 不能为空")
		}
		if p.S3.SecretKey == "" {
			return fmt.Errorf("S3 Secret Key 不能为空")
		}
	case ProtocolWebDAV:
		if p.WebDAV.URL == "" {
			return fmt.Errorf("WebDAV 地址不能为空")
		}
		if !hasHTTPPrefix(p.WebDAV.URL) {
			return fmt.Errorf("WebDAV 地址必须以 http 或 https 协议开头")
		}
	case ProtocolNFS:
		if p.NFS.Host == "" {
			return fmt.Errorf("NFS 服务器地址不能为空")
		}
		if p.NFS.ExportPath == "" || !strings.HasPrefix(p.NFS.ExportPath, "/") {
			return fmt.Errorf("NFS 导出路径必须以 / 开头")
		}
		if p.NFS.Version != "" && p.NFS.Version != "3" && p.NFS.Version != "4" {
			return fmt.Errorf("NFS 版本仅支持留空（自动）、3 或 4")
		}
	case ProtocolSMB:
		if p.SMB.Host == "" {
			return fmt.Errorf("SMB 服务器地址不能为空")
		}
		if p.SMB.Share == "" {
			return fmt.Errorf("SMB 共享名称不能为空")
		}
		if p.SMB.Port < 1 || p.SMB.Port > 65535 {
			return fmt.Errorf("SMB 端口必须在 1~65535 之间")
		}
	case ProtocolSFTP:
		if p.SFTP.Host == "" {
			return fmt.Errorf("SFTP 主机地址不能为空")
		}
		if p.SFTP.Username == "" {
			return fmt.Errorf("SFTP 用户名不能为空")
		}
		if p.SFTP.Password == "" && p.SFTP.KeyFile == "" {
			return fmt.Errorf("SFTP 密码和私钥文件至少填写一项")
		}
		if p.SFTP.Port < 1 || p.SFTP.Port > 65535 {
			return fmt.Errorf("SFTP 端口必须在 1~65535 之间")
		}
	case ProtocolFTP:
		if p.FTP.Host == "" {
			return fmt.Errorf("FTP 主机地址不能为空")
		}
		if p.FTP.Port < 1 || p.FTP.Port > 65535 {
			return fmt.Errorf("FTP 端口必须在 1~65535 之间")
		}
		switch p.FTP.TLSMode {
		case FTPTLSNone, FTPTLSExplicit, FTPTLSImplicit:
		default:
			return fmt.Errorf("不支持的 FTP TLS 模式: %s", p.FTP.TLSMode)
		}
	default:
		return fmt.Errorf("不支持的挂载协议: %s", p.Protocol)
	}

	return nil
}

func hasHTTPPrefix(raw string) bool {
	lower := strings.ToLower(raw)
	return strings.HasPrefix(lower, "http"+"://") || strings.HasPrefix(lower, "https"+"://")
}

// EngineType reports which backend engine handles this profile.
func (p MountProfile) EngineType() string {
	if p.Protocol == ProtocolNFS {
		return EngineNative
	}
	return EngineRclone
}

// DisplayEndpoint returns a concise human-readable remote address without secrets.
func (p MountProfile) DisplayEndpoint() string {
	switch p.Protocol {
	case ProtocolS3:
		target := p.S3.Bucket
		if p.S3.Prefix != "" {
			target += "/" + strings.Trim(p.S3.Prefix, "/")
		}
		if p.S3.Endpoint != "" {
			return fmt.Sprintf("%s (%s)", target, p.S3.Endpoint)
		}
		return target
	case ProtocolWebDAV:
		if p.WebDAV.RootPath != "" && p.WebDAV.RootPath != "/" {
			return strings.TrimRight(p.WebDAV.URL, "/") + "/" + strings.TrimLeft(p.WebDAV.RootPath, "/")
		}
		return p.WebDAV.URL
	case ProtocolNFS:
		return fmt.Sprintf("%s:%s", p.NFS.Host, p.NFS.ExportPath)
	case ProtocolSMB:
		base := fmt.Sprintf("//%s/%s", p.SMB.Host, p.SMB.Share)
		if p.SMB.SubPath != "" {
			return base + "/" + p.SMB.SubPath
		}
		return base
	case ProtocolSFTP:
		port := p.SFTP.Port
		if port <= 0 {
			port = 22
		}
		remote := p.SFTP.RemotePath
		if remote == "" {
			remote = "/"
		}
		return fmt.Sprintf("%s@%s:%d%s", p.SFTP.Username, p.SFTP.Host, port, remote)
	case ProtocolFTP:
		port := p.FTP.Port
		if port <= 0 {
			port = 21
		}
		scheme := "ftp"
		if p.FTP.TLSMode != "" && p.FTP.TLSMode != FTPTLSNone {
			scheme = "ftps"
		}
		return fmt.Sprintf("%s://%s:%d%s", scheme, p.FTP.Host, port, p.FTP.RemotePath)
	default:
		return ""
	}
}

// DefaultMountPoint suggests a safe local mount point for a given profile name.
func DefaultMountPoint(name string) string {
	if runtime.GOOS == "windows" {
		return "Z:"
	}
	sanitized := sanitizeMountFolderName(name)
	if sanitized == "" {
		sanitized = "remote"
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return filepath.Join("Mounts", sanitized)
	}
	return filepath.Join(home, "Mounts", sanitized)
}

func sanitizeMountFolderName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	replacer := strings.NewReplacer(
		"/", "_",
		"\\", "_",
		":", "_",
		"*", "_",
		"?", "_",
		"\"", "_",
		"<", "_",
		">", "_",
		"|", "_",
	)
	out := strings.Trim(replacer.Replace(name), ". ")
	return out
}
