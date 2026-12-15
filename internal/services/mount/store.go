package mount

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/welllog/otool/internal/storage"
)

const (
	mountProfilesFileName = "mount_profiles.json"
	mountStateFileName    = "mount_state.json"
)

type SecretCodec struct {
	Encrypt func(string) (string, error)
	Decrypt func(string) (string, error)
}

// ProfileStore persists mount profiles (with encrypted secrets) and active
// mount runtime state under a dedicated config directory (~/.otool by default).
type ProfileStore struct {
	mu    sync.RWMutex
	dir   string
	codec SecretCodec
}

func DefaultProfileStore() *ProfileStore {
	return NewProfileStore(storage.GetConfigDir(), SecretCodec{
		Encrypt: storage.EncryptSecret,
		Decrypt: storage.DecryptSecret,
	})
}

func NewProfileStore(dir string, codec SecretCodec) *ProfileStore {
	if codec.Encrypt == nil {
		codec.Encrypt = storage.EncryptSecret
	}
	if codec.Decrypt == nil {
		codec.Decrypt = storage.DecryptSecret
	}
	return &ProfileStore{
		dir:   dir,
		codec: codec,
	}
}

func (s *ProfileStore) ProfilesPath() string {
	return filepath.Join(s.dir, mountProfilesFileName)
}

func (s *ProfileStore) StatePath() string {
	return filepath.Join(s.dir, mountStateFileName)
}

func (s *ProfileStore) VFSCacheDir() string {
	return filepath.Join(s.dir, "cache", "vfs")
}

func (s *ProfileStore) encryptIfNeeded(val string) (string, error) {
	if val == "" || strings.HasPrefix(val, "enc:") {
		return val, nil
	}
	return s.codec.Encrypt(val)
}

func (s *ProfileStore) decryptIfNeeded(val string) (string, error) {
	if val == "" || !strings.HasPrefix(val, "enc:") {
		return val, nil
	}
	return s.codec.Decrypt(val)
}

// EncryptProfileSecrets returns a copy of p with all sensitive fields encrypted.
func (s *ProfileStore) EncryptProfileSecrets(p MountProfile) (MountProfile, error) {
	var err error
	if p.S3.SecretKey, err = s.encryptIfNeeded(p.S3.SecretKey); err != nil {
		return MountProfile{}, fmt.Errorf("加密 S3 SecretKey 失败: %w", err)
	}
	if p.WebDAV.Password, err = s.encryptIfNeeded(p.WebDAV.Password); err != nil {
		return MountProfile{}, fmt.Errorf("加密 WebDAV 密码失败: %w", err)
	}
	if p.SMB.Password, err = s.encryptIfNeeded(p.SMB.Password); err != nil {
		return MountProfile{}, fmt.Errorf("加密 SMB 密码失败: %w", err)
	}
	if p.SFTP.Password, err = s.encryptIfNeeded(p.SFTP.Password); err != nil {
		return MountProfile{}, fmt.Errorf("加密 SFTP 密码失败: %w", err)
	}
	if p.SFTP.KeyPassphrase, err = s.encryptIfNeeded(p.SFTP.KeyPassphrase); err != nil {
		return MountProfile{}, fmt.Errorf("加密 SFTP 私钥口令失败: %w", err)
	}
	if p.FTP.Password, err = s.encryptIfNeeded(p.FTP.Password); err != nil {
		return MountProfile{}, fmt.Errorf("加密 FTP 密码失败: %w", err)
	}
	return p, nil
}

// DecryptProfileSecrets returns a copy of p with all sensitive fields decrypted.
func (s *ProfileStore) DecryptProfileSecrets(p MountProfile) (MountProfile, error) {
	var err error
	if p.S3.SecretKey, err = s.decryptIfNeeded(p.S3.SecretKey); err != nil {
		return MountProfile{}, fmt.Errorf("解密 S3 SecretKey 失败: %w", err)
	}
	if p.WebDAV.Password, err = s.decryptIfNeeded(p.WebDAV.Password); err != nil {
		return MountProfile{}, fmt.Errorf("解密 WebDAV 密码失败: %w", err)
	}
	if p.SMB.Password, err = s.decryptIfNeeded(p.SMB.Password); err != nil {
		return MountProfile{}, fmt.Errorf("解密 SMB 密码失败: %w", err)
	}
	if p.SFTP.Password, err = s.decryptIfNeeded(p.SFTP.Password); err != nil {
		return MountProfile{}, fmt.Errorf("解密 SFTP 密码失败: %w", err)
	}
	if p.SFTP.KeyPassphrase, err = s.decryptIfNeeded(p.SFTP.KeyPassphrase); err != nil {
		return MountProfile{}, fmt.Errorf("解密 SFTP 私钥口令失败: %w", err)
	}
	if p.FTP.Password, err = s.decryptIfNeeded(p.FTP.Password); err != nil {
		return MountProfile{}, fmt.Errorf("解密 FTP 密码失败: %w", err)
	}
	return p, nil
}

func (s *ProfileStore) LoadProfiles() (*MountProfilesFile, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	cfgPath := s.ProfilesPath()
	data, err := os.ReadFile(cfgPath)
	if err != nil {
		if os.IsNotExist(err) {
			return &MountProfilesFile{
				Version:  1,
				Profiles: []MountProfile{},
			}, nil
		}
		return nil, fmt.Errorf("读取挂载配置文件失败 (%s): %w", cfgPath, err)
	}
	_ = os.Chmod(cfgPath, 0600)

	var pf MountProfilesFile
	if err := json.Unmarshal(data, &pf); err != nil {
		return nil, fmt.Errorf("挂载配置文件格式错误 (%s): %w", cfgPath, err)
	}
	if pf.Version == 0 {
		pf.Version = 1
	}
	if pf.Profiles == nil {
		pf.Profiles = []MountProfile{}
	}
	return &pf, nil
}

// SaveProfiles encrypts all profile secrets on a copy and atomically writes
// mount_profiles.json with 0600 permissions.
func (s *ProfileStore) SaveProfiles(pf *MountProfilesFile) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if pf == nil {
		return fmt.Errorf("挂载配置不能为空")
	}

	toWrite := MountProfilesFile{
		Version:          pf.Version,
		CustomRclonePath: strings.TrimSpace(pf.CustomRclonePath),
		Profiles:         make([]MountProfile, len(pf.Profiles)),
	}
	if toWrite.Version == 0 {
		toWrite.Version = 1
	}

	for i, p := range pf.Profiles {
		enc, err := s.EncryptProfileSecrets(p)
		if err != nil {
			return fmt.Errorf("保存配置 %q 失败: %w", p.Name, err)
		}
		toWrite.Profiles[i] = enc
	}

	return s.writeJSONAtomic(s.ProfilesPath(), toWrite)
}

func (s *ProfileStore) LoadState() (*MountStateFile, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	statePath := s.StatePath()
	data, err := os.ReadFile(statePath)
	if err != nil {
		if os.IsNotExist(err) {
			return &MountStateFile{
				Version: 1,
				Active:  []ActiveMountRecord{},
			}, nil
		}
		return nil, fmt.Errorf("读取挂载运行状态失败 (%s): %w", statePath, err)
	}

	var sf MountStateFile
	if err := json.Unmarshal(data, &sf); err != nil {
		return nil, fmt.Errorf("挂载运行状态文件格式错误 (%s): %w", statePath, err)
	}
	if sf.Version == 0 {
		sf.Version = 1
	}
	if sf.Active == nil {
		sf.Active = []ActiveMountRecord{}
	}
	return &sf, nil
}

func (s *ProfileStore) SaveState(sf *MountStateFile) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if sf == nil {
		sf = &MountStateFile{Version: 1, Active: []ActiveMountRecord{}}
	}
	if sf.Version == 0 {
		sf.Version = 1
	}
	return s.writeJSONAtomic(s.StatePath(), sf)
}

func (s *ProfileStore) writeJSONAtomic(targetPath string, v any) error {
	if err := os.MkdirAll(s.dir, 0700); err != nil {
		return err
	}
	_ = os.Chmod(s.dir, 0700)

	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}

	tmpPath := targetPath + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0600); err != nil {
		return err
	}
	if err := os.Chmod(tmpPath, 0600); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, targetPath); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	_ = os.Chmod(targetPath, 0600)
	return nil
}
