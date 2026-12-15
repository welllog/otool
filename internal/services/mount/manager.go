package mount

import (
	"context"
	"fmt"
	"sync"
	"time"
)

type managedMount struct {
	profile   MountProfile
	state     MountState
	handle    *MountHandle
	startedAt time.Time
	lastError string
	logs      *logRing
}

// Manager coordinates multiple concurrent remote mounts, tracks subprocess
// lifecycle, persists active mount state for crash recovery, and handles
// graceful unmount on application shutdown.
type Manager struct {
	store  *ProfileStore
	rclone Mounter
	nfs    Mounter

	mu          sync.RWMutex
	entries     map[string]*managedMount
	onChange    func()
	onLogChange func(profileID string)
}

func NewManager(store *ProfileStore, customRclonePath string) *Manager {
	if store == nil {
		store = DefaultProfileStore()
	}
	return &Manager{
		store:   store,
		rclone:  NewRcloneMounter(store.VFSCacheDir(), customRclonePath),
		nfs:     NewNFSMounter(),
		entries: make(map[string]*managedMount),
	}
}

func NewManagerWithMounters(store *ProfileStore, rcloneMounter, nfsMounter Mounter) *Manager {
	if store == nil {
		store = DefaultProfileStore()
	}
	return &Manager{
		store:   store,
		rclone:  rcloneMounter,
		nfs:     nfsMounter,
		entries: make(map[string]*managedMount),
	}
}

func (m *Manager) Store() *ProfileStore {
	return m.store
}

func (m *Manager) SetOnChange(fn func()) {
	m.mu.Lock()
	m.onChange = fn
	m.mu.Unlock()
}

func (m *Manager) SetOnLogChange(fn func(profileID string)) {
	m.mu.Lock()
	m.onLogChange = fn
	m.mu.Unlock()
}

func (m *Manager) SetCustomRclonePath(path string) {
	if rm, ok := m.rclone.(*RcloneMounter); ok {
		rm.SetCustomRclonePath(path)
	}
}

func (m *Manager) notify() {
	m.mu.RLock()
	fn := m.onChange
	m.mu.RUnlock()
	if fn != nil {
		fn()
	}
}

func (m *Manager) notifyLog(profileID string) {
	m.mu.RLock()
	fn := m.onLogChange
	m.mu.RUnlock()
	if fn != nil {
		fn(profileID)
	}
}

func (m *Manager) mounterFor(protocol string) Mounter {
	if protocol == ProtocolNFS {
		return m.nfs
	}
	return m.rclone
}

// TestConnection decrypts secrets if needed and verifies remote reachability.
func (m *Manager) TestConnection(ctx context.Context, p MountProfile) error {
	dec, err := m.store.DecryptProfileSecrets(p)
	if err != nil {
		return err
	}
	if err := dec.Validate(); err != nil {
		return err
	}
	return m.mounterFor(dec.Protocol).TestConnection(ctx, dec)
}

// Mount starts mounting the given profile and records it in mount_state.json.
func (m *Manager) Mount(ctx context.Context, p MountProfile) error {
	dec, err := m.store.DecryptProfileSecrets(p)
	if err != nil {
		return err
	}
	dec.Normalize()
	if err := dec.Validate(); err != nil {
		return err
	}

	m.mu.Lock()
	if existing, ok := m.entries[dec.ID]; ok {
		if existing.state == StateMounted || existing.state == StateMounting {
			m.mu.Unlock()
			return fmt.Errorf("挂载项 %q 当前已处于 %s 状态", dec.Name, existing.state)
		}
		if existing.state == StateUnmounting {
			m.mu.Unlock()
			return fmt.Errorf("挂载项 %q 正在卸载，请稍候", dec.Name)
		}
		if existing.handle != nil {
			m.mu.Unlock()
			return fmt.Errorf("挂载项 %q 上次卸载未完成，请先重试卸载", dec.Name)
		}
	}
	// Check mountpoint collision against other active mounts.
	for id, e := range m.entries {
		if id != dec.ID && (e.state == StateMounted || e.state == StateMounting || e.handle != nil) {
			activePoint := e.profile.MountPoint
			if e.handle != nil && e.handle.MountPoint != "" {
				activePoint = e.handle.MountPoint
			}
			if activePoint == dec.MountPoint {
				m.mu.Unlock()
				return fmt.Errorf("本地挂载路径 %s 已被 %q 占用", dec.MountPoint, e.profile.Name)
			}
		}
	}

	entry := &managedMount{
		profile: dec,
		state:   StateMounting,
		logs:    newLogRing(100),
	}
	m.entries[dec.ID] = entry
	m.mu.Unlock()
	m.notify()

	mounter := m.mounterFor(dec.Protocol)
	handle, err := mounter.Mount(ctx, dec, func(line string) {
		entry.logs.Add(line)
		m.notifyLog(dec.ID)
	})
	if err != nil {
		m.mu.Lock()
		entry.state = StateError
		entry.lastError = err.Error()
		m.mu.Unlock()
		m.notify()
		return err
	}

	m.mu.Lock()
	if entry.state != StateMounting {
		// Unmount or Shutdown raced while Mount was in flight; clean up the handle.
		entry.state = StateStopped
		entry.handle = nil
		m.mu.Unlock()
		if handle != nil {
			uCtx, uCancel := context.WithTimeout(context.Background(), 10*time.Second)
			_ = mounter.Unmount(uCtx, handle)
			uCancel()
		}
		_ = m.persistActiveState()
		m.notify()
		return context.Canceled
	}
	entry.state = StateMounted
	entry.handle = handle
	entry.startedAt = time.Now()
	entry.lastError = ""
	m.mu.Unlock()

	_ = m.persistActiveState()
	m.notify()

	// Monitor background mount process for unexpected termination.
	if handle != nil && handle.Done != nil {
		go m.watchProcess(dec.ID, entry, handle)
	}
	return nil
}

func (m *Manager) watchProcess(profileID string, entry *managedMount, handle *MountHandle) {
	waitErr := <-handle.Done

	m.mu.Lock()
	cur, ok := m.entries[profileID]
	if !ok || cur != entry {
		m.mu.Unlock()
		return
	}
	// If Unmount() already transitioned state, do not overwrite it with an error.
	if cur.state == StateUnmounting || cur.state == StateStopped {
		cur.state = StateStopped
		cur.handle = nil
		m.mu.Unlock()
		_ = m.persistActiveState()
		m.notify()
		return
	}

	cur.handle = nil
	if waitErr != nil {
		cur.state = StateError
		cur.lastError = fmt.Sprintf("挂载进程异常退出: %v", waitErr)
	} else {
		cur.state = StateStopped
	}
	m.mu.Unlock()

	_ = m.persistActiveState()
	m.notify()
}

// Unmount gracefully unmounts a single active profile.
func (m *Manager) Unmount(ctx context.Context, profileID string) error {
	m.mu.Lock()
	entry, ok := m.entries[profileID]
	if !ok || (entry.state != StateMounted && entry.state != StateMounting && !(entry.state == StateError && entry.handle != nil)) {
		m.mu.Unlock()
		return nil
	}
	entry.state = StateUnmounting
	handle := entry.handle
	protocol := entry.profile.Protocol
	m.mu.Unlock()
	m.notify()

	err := m.mounterFor(protocol).Unmount(ctx, handle)

	m.mu.Lock()
	if err != nil {
		// Retain entry.handle so unmount can be retried and mount_state.json
		// keeps the record for stale-mount recovery on next startup.
		entry.state = StateError
		entry.lastError = fmt.Sprintf("卸载失败: %v", err)
	} else {
		entry.state = StateStopped
		entry.handle = nil
		entry.lastError = ""
	}
	m.mu.Unlock()

	_ = m.persistActiveState()
	m.notify()
	return err
}

func snapshotEntry(id string, entry *managedMount) MountRuntimeInfo {
	info := MountRuntimeInfo{
		ProfileID:    id,
		State:        entry.state,
		MountPoint:   entry.profile.MountPoint,
		Engine:       entry.profile.EngineType(),
		ActiveHandle: entry.handle != nil,
		StartedAt:    entry.startedAt,
		LastError:    entry.lastError,
		Logs:         entry.logs.Snapshot(),
	}
	if entry.handle != nil {
		info.PID = entry.handle.PID
		info.Engine = entry.handle.Engine
		if entry.handle.MountPoint != "" {
			info.MountPoint = entry.handle.MountPoint
		}
	}
	return info
}

// RuntimeInfo returns a point-in-time snapshot of a profile's runtime status.
func (m *Manager) RuntimeInfo(profileID string) MountRuntimeInfo {
	m.mu.RLock()
	defer m.mu.RUnlock()

	entry, ok := m.entries[profileID]
	if !ok {
		return MountRuntimeInfo{
			ProfileID: profileID,
			State:     StateStopped,
		}
	}
	return snapshotEntry(profileID, entry)
}

// AllRuntimeInfos returns snapshots for all tracked profiles.
func (m *Manager) AllRuntimeInfos() map[string]MountRuntimeInfo {
	m.mu.RLock()
	defer m.mu.RUnlock()

	out := make(map[string]MountRuntimeInfo, len(m.entries))
	for id, entry := range m.entries {
		out[id] = snapshotEntry(id, entry)
	}
	return out
}

// ActiveCount returns how many profiles are currently mounted or transitioning.
func (m *Manager) ActiveCount() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	n := 0
	for _, e := range m.entries {
		if e.state == StateMounted || e.state == StateMounting || e.state == StateUnmounting || e.handle != nil {
			n++
		}
	}
	return n
}

// DetectStaleMounts reads mount_state.json at startup and returns records that
// were left behind by a previous abnormal exit.
func (m *Manager) DetectStaleMounts() []ActiveMountRecord {
	sf, err := m.store.LoadState()
	if err != nil || len(sf.Active) == 0 {
		return nil
	}
	out := make([]ActiveMountRecord, len(sf.Active))
	copy(out, sf.Active)
	return out
}

// CleanupStaleMounts force-unmounts all stale records from mount_state.json
// and retains only records whose cleanup failed so they can be retried.
func (m *Manager) CleanupStaleMounts(ctx context.Context) []error {
	stale := m.DetectStaleMounts()
	if len(stale) == 0 {
		return nil
	}
	var errs []error
	remaining := make([]ActiveMountRecord, 0)
	for _, rec := range stale {
		if err := m.mounterFor(rec.Protocol).ForceUnmount(ctx, rec.MountPoint, rec.PID); err != nil {
			errs = append(errs, fmt.Errorf("%s (%s): %w", rec.ProfileName, rec.MountPoint, err))
			remaining = append(remaining, rec)
		}
	}
	_ = m.store.SaveState(&MountStateFile{Version: 1, Active: remaining})
	return errs
}

// Shutdown concurrently unmounts all active mounts before application exit.
// Non-interactive mode is passed in ctx so privileged OS dialogs (such as macOS
// administrator prompts for NFS) do not block app quit; any mount that cannot be
// unmounted non-interactively stays in mount_state.json for next-startup cleanup.
func (m *Manager) Shutdown(ctx context.Context) {
	m.mu.RLock()
	var activeIDs []string
	for id, e := range m.entries {
		if e.state == StateMounted || e.state == StateMounting || e.handle != nil {
			activeIDs = append(activeIDs, id)
		}
	}
	m.mu.RUnlock()

	if len(activeIDs) == 0 {
		_ = m.store.SaveState(&MountStateFile{Version: 1, Active: []ActiveMountRecord{}})
		return
	}

	shutdownCtx := withNoInteractiveAuth(ctx)
	var wg sync.WaitGroup
	for _, id := range activeIDs {
		wg.Add(1)
		go func(pid string) {
			defer wg.Done()
			_ = m.Unmount(shutdownCtx, pid)
		}(id)
	}
	wg.Wait()
	_ = m.persistActiveState()
}

func (m *Manager) persistActiveState() error {
	m.mu.RLock()
	active := make([]ActiveMountRecord, 0, len(m.entries))
	for _, e := range m.entries {
		if e.handle != nil && (e.state == StateMounted || e.state == StateError) {
			mp := e.profile.MountPoint
			if e.handle.MountPoint != "" {
				mp = e.handle.MountPoint
			}
			active = append(active, ActiveMountRecord{
				ProfileID:   e.profile.ID,
				ProfileName: e.profile.Name,
				Protocol:    e.profile.Protocol,
				MountPoint:  mp,
				PID:         e.handle.PID,
				Engine:      e.handle.Engine,
				StartedAt:   e.startedAt,
			})
		}
	}
	m.mu.RUnlock()

	return m.store.SaveState(&MountStateFile{
		Version: 1,
		Active:  active,
	})
}
