package app

import (
	"bytes"
	"context"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"strings"
	"sync"
	"time"

	_ "github.com/SeriousBug/webp-go-pure/std"
	"github.com/welllog/otool/internal/services"
	"github.com/welllog/otool/internal/services/dedup"
	"github.com/welllog/otool/internal/storage"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const dedupGroupPageSize = 50

// dedupVisibleGroupCount returns how many result groups are currently expanded
// for review. Results are paginated so huge scans stay responsive; cleaning
// groups beyond this window requires the explicit authorization in the
// confirm dialog.
func (a *App) dedupVisibleGroupCount() int {
	n := len(a.dedupGroups)
	if a.dedupVisibleGroupLimit <= 0 || a.dedupVisibleGroupLimit >= n {
		return n
	}
	return a.dedupVisibleGroupLimit
}

// dedupSelectionStats counts selected photos and their bytes within the first
// groupCount groups. groupCount is clamped to the slice length.
func dedupSelectionStats(groups []*dedup.DuplicateGroup, groupCount int) (int, int64) {
	if groupCount > len(groups) {
		groupCount = len(groups)
	}
	if groupCount < 0 {
		groupCount = 0
	}
	var count int
	var bytes int64
	for _, g := range groups[:groupCount] {
		for _, p := range g.Photos {
			if p.Selected {
				count++
				bytes += p.Size
			}
		}
	}
	return count, bytes
}

func anyDedupSelection(groups []*dedup.DuplicateGroup) bool {
	for _, g := range groups {
		for _, p := range g.Photos {
			if p.Selected {
				return true
			}
		}
	}
	return false
}

func defaultDedupProfiles() *storage.ProfilesFile {
	return &storage.ProfilesFile{
		Version:    1,
		LastUsedID: "local_default",
		Profiles: []storage.Profile{
			{
				ID:        "local_default",
				Name:      "本地磁盘",
				Type:      storage.DriverLocal,
				CreatedAt: time.Now(),
				UpdatedAt: time.Now(),
			},
		},
	}
}

func (a *App) dedupProfileNames() []string {
	if a.dedupProfiles == nil || len(a.dedupProfiles.Profiles) == 0 {
		return nil
	}
	profileNames := make([]string, len(a.dedupProfiles.Profiles))
	nameCounts := make(map[string]int)
	rawNames := make([]string, len(a.dedupProfiles.Profiles))
	for i, prof := range a.dedupProfiles.Profiles {
		typeName := "本地"
		if prof.Type == storage.DriverWebDAV {
			typeName = "WebDAV"
		}
		rawNames[i] = fmt.Sprintf("%s (%s)", prof.Name, typeName)
		nameCounts[rawNames[i]]++
	}
	for i, name := range rawNames {
		if nameCounts[name] > 1 {
			profileNames[i] = fmt.Sprintf("%s #%d", name, i+1)
		} else {
			profileNames[i] = name
		}
	}
	return profileNames
}

func (a *App) ensureDedupCacheMaintenance() {
	if a.dedupCacheMaintenance {
		return
	}
	a.dedupCacheMaintenance = true
	if a.win == nil {
		return
	}
	// Called on the UI thread; set the flag synchronously so a scan started in
	// the same event cannot slip in before the queued update runs.
	a.dedupCacheBusy = true
	go func() {
		_, _ = storage.GetCacheManager().PruneCache(storage.DefaultCacheMaxBytes, storage.DefaultCacheMaxAge)
		a.updateSignals(func() {
			a.dedupCacheBusy = false
			a.refreshDedupCacheStats()
		}, a.dedupStateSig)
	}()
}

func (a *App) ensureDedupProfilesLoaded() {
	if a.dedupProfiles != nil && len(a.dedupProfiles.Profiles) > 0 {
		a.ensureDedupCacheMaintenance()
		return
	}
	pf, err := storage.LoadProfiles()
	if err != nil {
		// Do not silently replace a corrupt/unreadable config on disk. Keep an
		// in-memory fallback so the page remains usable, but disable saving
		// until the user fixes or retries loading the original file.
		a.dedupProfilesLoadErr = err.Error()
		pf = defaultDedupProfiles()
	} else if pf == nil || len(pf.Profiles) == 0 {
		pf = defaultDedupProfiles()
	}
	a.dedupProfiles = pf

	// Match last used
	for i, p := range pf.Profiles {
		if p.ID == pf.LastUsedID {
			a.dedupActiveProfileIdx = i
			break
		}
	}
	if a.dedupActiveProfileIdx < 0 || a.dedupActiveProfileIdx >= len(pf.Profiles) {
		a.dedupActiveProfileIdx = 0
	}

	if a.dedupActiveProfileIdx >= 0 && a.dedupActiveProfileIdx < len(pf.Profiles) {
		active := pf.Profiles[a.dedupActiveProfileIdx]
		if active.Type == storage.DriverLocal || active.Type == "" {
			if active.Local.DefaultPath != "" {
				a.dedupScanOpts.TargetDir = active.Local.DefaultPath
			}
		}
	}

	if a.dedupScanOpts.TargetDir == "" {
		a.dedupScanOpts.TargetDir = defaultUserPath()
	}

	a.ensureDedupCacheMaintenance()
	a.syncSignals()
	bumpSig(a.dedupStateSig)
}

func (a *App) saveDedupProfiles() error {
	if a.dedupProfiles == nil {
		return fmt.Errorf("配置尚未加载")
	}
	if a.dedupProfilesLoadErr != "" {
		err := fmt.Errorf("配置文件读取失败，已禁止保存以避免覆盖原配置")
		a.Toast(err.Error())
		return err
	}
	if err := storage.SaveProfiles(a.dedupProfiles); err != nil {
		a.Toast("保存配置失败: " + err.Error())
		return err
	}
	return nil
}

func (a *App) retryLoadDedupProfiles() {
	// Retrying replaces the profile/target configuration. Drop any result set
	// and pinned scan store so the UI cannot show new profiles beside old
	// results and delete through an obsolete storage session.
	a.dedupProfiles = nil
	a.dedupProfilesLoadErr = ""
	a.dedupActiveProfileIdx = 0
	a.dedupScanOpts.TargetDir = ""
	a.dedupGroups = nil
	a.dedupVisibleGroupLimit = dedupGroupPageSize
	a.dedupScanStore = nil
	a.dedupScanProfileID = ""
	a.dedupScanReadOnly = false
	a.dedupSelectedDeleteCount = 0
	a.dedupSelectedDeleteBytes = 0
	a.resetDedupThumbCache()
	a.ensureDedupProfilesLoaded()
	bumpSig(a.dedupGroupsSig)
}

func (a *App) getActiveDedupStorage() (storage.Storage, string, error) {
	a.ensureDedupProfilesLoaded()

	if len(a.dedupProfiles.Profiles) == 0 {
		return nil, "", fmt.Errorf("没有可用的存储配置")
	}

	if a.dedupActiveProfileIdx < 0 || a.dedupActiveProfileIdx >= len(a.dedupProfiles.Profiles) {
		a.dedupActiveProfileIdx = 0
	}

	p := a.dedupProfiles.Profiles[a.dedupActiveProfileIdx]

	switch p.Type {
	case storage.DriverWebDAV:
		pass, err := storage.DecryptSecret(p.WebDAV.Password)
		if err != nil {
			return nil, "", fmt.Errorf("解密 WebDAV 密码失败: %w", err)
		}
		store := storage.NewWebDAVStorage(p.ID, p.WebDAV.URL, p.WebDAV.Username, pass, p.WebDAV.RootPath)
		return store, p.WebDAV.RootPath, nil
	case storage.DriverLocal, "":
		store := storage.NewLocalStorage(p.ID)
		target := p.Local.DefaultPath
		if target == "" {
			target = defaultUserPath()
		}
		return store, target, nil
	default:
		return nil, "", fmt.Errorf("暂不支持的存储类型: %s", p.Type)
	}
}

// scheduleDedupCacheStatsRefresh coalesces cache-stat scans while thumbnail
// workers are writing files. The timer is UI-thread owned.
func (a *App) scheduleDedupCacheStatsRefresh() {
	if a.dedupCacheStatsRefreshTimer != nil {
		return
	}
	delay := time.Second - time.Since(a.dedupCacheStatsLastRefresh)
	if delay < 0 {
		delay = 0
	}
	a.dedupCacheStatsRefreshTimer = time.AfterFunc(delay, func() {
		a.updateSignals(func() {
			a.dedupCacheStatsRefreshTimer = nil
			a.refreshDedupCacheStats()
		}, a.dedupStateSig)
	})
}

func (a *App) refreshDedupCacheStats() {
	if a.win == nil {
		a.dedupCacheStatsLoaded = true
		return
	}
	if a.dedupCacheStatsLoading {
		a.dedupCacheStatsDirty = true
		a.dedupCacheStatsLastRefresh = time.Now()
		a.scheduleDedupCacheStatsRefresh()
		return
	}
	a.dedupCacheStatsLoading = true
	a.dedupCacheStatsLastRefresh = time.Now()
	a.dedupCacheStatsRequest++
	requestID := a.dedupCacheStatsRequest
	go func() {
		stats, err := storage.GetCacheManager().RefreshCacheStats()
		a.updateSignals(func() {
			if requestID != a.dedupCacheStatsRequest {
				return
			}
			a.dedupCacheStatsLoading = false
			if err == nil {
				a.dedupCacheStatsBytes = stats.TotalBytes
				a.dedupCacheStatsCount = stats.ThumbnailCount
				a.dedupCacheStatsFpCount = stats.FingerprintCount
			}
			// Mark loaded even on failure so a broken cache directory does not
			// trigger a new directory scan on every rendered frame.
			a.dedupCacheStatsLoaded = true
			if a.dedupCacheStatsDirty {
				a.dedupCacheStatsDirty = false
				a.refreshDedupCacheStats()
			}
		}, a.dedupStateSig)
	}()
}

func (a *App) pruneDedupCache() {
	if a.dedupCacheBusy || a.dedupIsScanning || a.dedupIsDeleting {
		return
	}
	a.dedupCacheBusy = true
	bumpSig(a.dedupStateSig)
	go func() {
		result, err := storage.GetCacheManager().PruneCache(storage.DefaultCacheMaxBytes, storage.DefaultCacheMaxAge)
		a.updateSignals(func() {
			a.dedupCacheBusy = false
		}, a.dedupStateSig)
		if err != nil {
			a.Toast("清理缓存失败: " + err.Error())
			a.updateSignals(a.refreshDedupCacheStats, a.dedupStateSig)
			return
		}
		if result.RemovedThumbnails == 0 && result.RemovedFingerprints == 0 {
			a.Toast("缓存未超过限制，无需清理")
			return
		}
		a.Toast(fmt.Sprintf("已清理 %d 张过期/超额缩略图、%d 条指纹缓存，释放 %s",
			result.RemovedThumbnails, result.RemovedFingerprints, services.FormatFileSize(result.FreedBytes)))
		a.updateSignals(a.refreshDedupCacheStats, a.dedupStateSig)
	}()
}

func (a *App) requestClearDedupCache() {
	if a.dedupCacheBusy || a.dedupIsScanning || a.dedupIsDeleting || a.dedupCacheStatsBytes == 0 {
		return
	}
	a.dedupShowCacheClearModal = true
	setIfChanged(a.dedupShowCacheClearModalSig, true)
	bumpSig(a.dedupStateSig)
}

func (a *App) executeClearDedupCache() {
	if a.dedupCacheBusy || a.dedupIsScanning || a.dedupIsDeleting {
		return
	}
	a.dedupCacheBusy = true
	bumpSig(a.dedupStateSig)
	// Invalidate any in-flight stats scan so it cannot overwrite the zeroed
	// snapshot after ClearCache completes.
	a.dedupCacheStatsRequest++
	a.dedupCacheStatsLoading = false
	// Cancel in-flight thumbnail loaders before deleting the cache so a late
	// completion cannot write a fresh file back after ClearCache.
	a.resetDedupThumbCache()
	oldBytes := a.dedupCacheStatsBytes
	oldCount := a.dedupCacheStatsCount
	go func() {
		err := storage.GetCacheManager().ClearCache()
		if err != nil {
			a.updateSignals(func() {
				a.dedupCacheBusy = false
			}, a.dedupStateSig, a.dedupGroupsSig)
			a.Toast("清空缓存失败: " + err.Error())
			a.updateSignals(a.refreshDedupCacheStats, a.dedupStateSig)
			return
		}
		a.update(func() {
			a.dedupCacheBusy = false
			a.dedupShowCacheClearModal = false
			a.dedupCacheStatsBytes = 0
			a.dedupCacheStatsCount = 0
			a.dedupCacheStatsFpCount = 0
			a.dedupCacheStatsLoaded = true
			a.dedupCacheStatsDirty = false
			a.dedupCacheStatsLastRefresh = time.Now()
		}, a.dedupStateSig, a.dedupGroupsSig)
		a.Toast(fmt.Sprintf("已清空本地缓存：%d 张缩略图，释放 %s", oldCount, services.FormatFileSize(oldBytes)))
	}()
}

func (a *App) resetDedupThumbCache() {
	a.dedupThumbMu.Lock()
	defer a.dedupThumbMu.Unlock()

	a.dedupThumbs = make(map[string]*ui.Bitmap)
	a.dedupThumbOrder = nil
	a.dedupThumbSigs = make(map[string]*ui.Signal[uint64])
	a.dedupThumbPending = make(map[string]bool)
	a.dedupThumbMissing = make(map[string]bool)
	a.dedupThumbQueue = nil
	a.dedupThumbGeneration++
	if a.dedupThumbCancel != nil {
		close(a.dedupThumbCancel)
	}
	a.dedupThumbCancel = make(chan struct{})
}

func (a *App) getDedupThumbSignalLocked(cacheKey string) *ui.Signal[uint64] {
	if cacheKey == "" {
		return nil
	}
	if a.dedupThumbSigs == nil {
		a.dedupThumbSigs = make(map[string]*ui.Signal[uint64])
	}
	sig, ok := a.dedupThumbSigs[cacheKey]
	if !ok {
		sig = ui.NewSignal[uint64](0)
		a.dedupThumbSigs[cacheKey] = sig
	}
	return sig
}

func (a *App) getDedupThumbSignal(cacheKey string) *ui.Signal[uint64] {
	if cacheKey == "" {
		return nil
	}
	a.dedupThumbMu.Lock()
	defer a.dedupThumbMu.Unlock()
	return a.getDedupThumbSignalLocked(cacheKey)
}

func (a *App) dropDedupThumbs(keys []string) {
	if len(keys) == 0 {
		return
	}
	a.dedupThumbMu.Lock()
	defer a.dedupThumbMu.Unlock()

	for _, key := range keys {
		delete(a.dedupThumbs, key)
		delete(a.dedupThumbPending, key)
		// A loader may already be decoding one of these keys. Mark it as gone
		// so a late completion is discarded instead of resurrecting the bitmap.
		a.dedupThumbMissing[key] = true
	}
	if len(a.dedupThumbOrder) == 0 {
		return
	}
	filtered := a.dedupThumbOrder[:0]
	for _, key := range a.dedupThumbOrder {
		if _, ok := a.dedupThumbs[key]; ok {
			filtered = append(filtered, key)
		}
	}
	a.dedupThumbOrder = filtered
}

const (
	// Keep enough decoded thumbnails to cover a large result set. The old
	// limit of 128 caused the full-page view to evict and reload thumbnails
	// on nearly every frame once more than 128 photos were shown. 512 decoded
	// 200px thumbnails is roughly 50 MB of RGBA pixels.
	dedupThumbCacheLimit  = 512
	dedupThumbLoadWorkers = 3
)

type dedupThumbRequest struct {
	key        string
	path       string
	name       string
	store      storage.Storage
	generation uint64
	cancel     <-chan struct{}
	sig        *ui.Signal[uint64]
}

func (a *App) ensureDedupThumbLoadersLocked() {
	a.dedupThumbWorkersOnce.Do(func() {
		a.dedupThumbCond = sync.NewCond(&a.dedupThumbMu)
		for i := 0; i < dedupThumbLoadWorkers; i++ {
			go a.dedupThumbLoader()
		}
	})
}

func (a *App) dedupThumbLoader() {
	for {
		a.dedupThumbMu.Lock()
		for len(a.dedupThumbQueue) == 0 {
			a.dedupThumbCond.Wait()
		}
		req := a.dedupThumbQueue[0]
		a.dedupThumbQueue[0] = dedupThumbRequest{}
		a.dedupThumbQueue = a.dedupThumbQueue[1:]
		if len(a.dedupThumbQueue) == 0 {
			a.dedupThumbQueue = nil
		}
		a.dedupThumbMu.Unlock()

		select {
		case <-req.cancel:
			// resetDedupThumbCache already bumped generation and replaced pending.
			continue
		default:
		}

		img, ok, wroteCache := a.loadDedupThumb(req)
		if !a.dedupThumbStillWanted(req) {
			continue
		}
		a.updateSignals(func() {
			a.dedupThumbMu.Lock()
			defer a.dedupThumbMu.Unlock()
			if req.generation != a.dedupThumbGeneration {
				return
			}
			delete(a.dedupThumbPending, req.key)
			if _, gone := a.dedupThumbMissing[req.key]; gone {
				return
			}
			if !ok || img == nil {
				a.dedupThumbMissing[req.key] = true
				return
			}
			a.storeDedupThumbLocked(req.key, ui.NewBitmap(img))
			if wroteCache {
				a.dedupCacheStatsLoaded = false
				a.dedupCacheStatsDirty = true
				a.scheduleDedupCacheStatsRefresh()
			}
		}, req.sig)
	}
}

func dedupThumbContext(req dedupThumbRequest) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	if req.cancel == nil {
		return ctx, cancel
	}
	stop := make(chan struct{})
	go func() {
		select {
		case <-req.cancel:
			cancel()
		case <-stop:
		}
	}()
	return ctx, func() {
		close(stop)
		cancel()
	}
}

func (a *App) dedupThumbStillWanted(req dedupThumbRequest) bool {
	a.dedupThumbMu.Lock()
	defer a.dedupThumbMu.Unlock()
	if req.generation != a.dedupThumbGeneration {
		return false
	}
	_, gone := a.dedupThumbMissing[req.key]
	return !gone
}

func (a *App) loadDedupThumb(req dedupThumbRequest) (image.Image, bool, bool) {
	if !a.dedupThumbStillWanted(req) {
		return nil, false, false
	}
	cache := storage.GetCacheManager()
	if raw, ok := cache.GetThumbnail(req.key); ok && len(raw) > 0 {
		if img, _, err := image.Decode(bytes.NewReader(raw)); err == nil {
			return img, true, false
		}
	}

	// The fingerprint may have survived a thumbnail prune. Regenerate the
	// preview from the original file on demand instead of showing nothing.
	if req.store == nil || req.path == "" {
		return nil, false, false
	}
	ctx, cancel := dedupThumbContext(req)
	defer cancel()
	raw, err := dedup.GenerateThumbnailFromStore(ctx, req.store, req.path, req.name)
	if err != nil || len(raw) == 0 {
		return nil, false, false
	}
	if !a.dedupThumbStillWanted(req) {
		return nil, false, false
	}
	wroteCache := cache.SaveThumbnail(req.key, raw) == nil
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, false, false
	}
	return img, true, wroteCache
}

func (a *App) touchDedupThumbLocked(cacheKey string) {
	for i, key := range a.dedupThumbOrder {
		if key != cacheKey {
			continue
		}
		copy(a.dedupThumbOrder[i:], a.dedupThumbOrder[i+1:])
		a.dedupThumbOrder[len(a.dedupThumbOrder)-1] = cacheKey
		return
	}
}

func (a *App) storeDedupThumbLocked(cacheKey string, bmp *ui.Bitmap) {
	if bmp == nil {
		return
	}
	if _, ok := a.dedupThumbs[cacheKey]; ok {
		a.touchDedupThumbLocked(cacheKey)
		return
	}
	a.dedupThumbs[cacheKey] = bmp
	a.dedupThumbOrder = append(a.dedupThumbOrder, cacheKey)

	// Bounded true LRU: move cache hits to the end and evict only the oldest.
	for len(a.dedupThumbOrder) > dedupThumbCacheLimit {
		oldest := a.dedupThumbOrder[0]
		a.dedupThumbOrder = a.dedupThumbOrder[1:]
		delete(a.dedupThumbs, oldest)
	}
}

// getDedupThumbBitmap returns a decoded bitmap for the current frame, or nil
// while the asynchronous loader is fetching it. It never performs disk IO or
// image decoding on the UI thread.
func (a *App) getDedupThumbBitmap(photo *dedup.PhotoMeta) (*ui.Bitmap, bool) {
	if photo == nil || photo.CacheKey == "" {
		return nil, false
	}
	cacheKey := photo.CacheKey

	a.dedupThumbMu.Lock()
	defer a.dedupThumbMu.Unlock()

	if bmp, ok := a.dedupThumbs[cacheKey]; ok && bmp != nil {
		a.touchDedupThumbLocked(cacheKey)
		return bmp, false
	}
	if a.dedupThumbMissing[cacheKey] {
		return nil, false
	}
	if a.dedupThumbPending[cacheKey] {
		return nil, true
	}

	a.ensureDedupThumbLoadersLocked()
	req := dedupThumbRequest{
		key:        cacheKey,
		path:       photo.Path,
		name:       photo.Name,
		store:      a.dedupScanStore,
		generation: a.dedupThumbGeneration,
		cancel:     a.dedupThumbCancel,
		sig:        a.getDedupThumbSignalLocked(cacheKey),
	}
	a.dedupThumbPending[cacheKey] = true
	a.dedupThumbQueue = append(a.dedupThumbQueue, req)
	a.dedupThumbCond.Signal()
	return nil, true
}

func (a *App) recalculateDedupStatsLocked() {
	var count int
	var bytesTotal int64

	for _, g := range a.dedupGroups {
		var groupSelected int64
		for _, p := range g.Photos {
			if p.Selected {
				count++
				groupSelected += p.Size
				bytesTotal += p.Size
			}
		}
		g.TotalWastedBytes = groupSelected
	}

	a.dedupSelectedDeleteCount = count
	a.dedupSelectedDeleteBytes = bytesTotal
}

func (a *App) recalculateDedupStats() {
	a.recalculateDedupStatsLocked()
	bumpSig(a.dedupStateSig)
}

func (a *App) applyRecommendedKeepAll() {
	for _, g := range a.dedupGroups {
		for _, p := range g.Photos {
			if p.ID == g.BestPickID {
				p.Selected = false // Keep
			} else {
				p.Selected = true // Delete
			}
		}
	}
	a.recalculateDedupStats()
	a.Toast("已为所有重复组应用最佳推荐 (保留最高画质)")
}

func cloneDedupGroupsForDeletion(groups []*dedup.DuplicateGroup) []*dedup.DuplicateGroup {
	result := make([]*dedup.DuplicateGroup, 0, len(groups))
	for _, g := range groups {
		photos := make([]*dedup.PhotoMeta, 0, len(g.Photos))
		for _, p := range g.Photos {
			clone := *p
			photos = append(photos, &clone)
		}
		groupClone := *g
		groupClone.Photos = photos
		result = append(result, &groupClone)
	}
	return result
}

// dedupWebdavPasswordSaveError guards against silently overwriting a stored
// WebDAV password with an empty one. The edit form is prefilled with the
// decrypted password, so an empty field while editing a profile that has a
// stored password means the user cleared it or decryption failed and the
// password was never re-entered. New profiles and originally password-less
// profiles may legitimately save an empty password (anonymous WebDAV).
func dedupWebdavPasswordSaveError(editingIdx int, profiles []storage.Profile, typed string) string {
	if editingIdx < 0 || editingIdx >= len(profiles) {
		return ""
	}
	if typed != "" {
		return ""
	}
	if profiles[editingIdx].WebDAV.Password != "" {
		return "密码不能为空：请保留已填入的原密码，或重新输入 WebDAV 密码后再保存，以免覆盖现有连接"
	}
	return ""
}

func dedupFileStillMatches(ctx context.Context, store storage.Storage, p *dedup.PhotoMeta) bool {
	fi, err := store.Stat(ctx, p.Path)
	if err != nil || fi.IsDir {
		return false
	}
	if p.Size <= 0 || fi.Size != p.Size {
		return false
	}
	if p.ETag != "" && fi.ETag != "" && p.ETag != fi.ETag {
		return false
	}
	if !p.ModTime.IsZero() {
		if fi.ModTime.IsZero() || !p.ModTime.Equal(fi.ModTime) {
			return false
		}
	}
	// Never delete a photo when the scan has no full-content hash to prove its
	// identity. Similar-mode scans fill these hashes after clustering, so this
	// normally only rejects stale/corrupt UI state rather than valid photos.
	if p.ContentHash == 0 {
		return false
	}
	// Re-hash before deleting so a same-size/same-mtime replacement cannot be
	// removed. This applies to both exact and similar groups.
	rc, err := store.Open(ctx, p.Path)
	if err != nil {
		return false
	}
	hash, err := dedup.ComputeFullContentHashContext(ctx, rc)
	_ = rc.Close()
	if err != nil || hash != p.ContentHash {
		return false
	}
	return true
}

func (a *App) startDedupScan() {
	if a.dedupIsScanning {
		return
	}
	if a.dedupIsDeleting {
		a.Toast("正在清理照片，请等待清理完成后再扫描")
		return
	}
	if a.dedupCacheBusy {
		a.Toast("正在处理缓存，请稍后再开始扫描")
		return
	}
	if a.dedupProfilesLoadErr != "" {
		a.Toast("配置文件读取失败，请先修复配置或重试读取后再扫描")
		return
	}
	store, targetDir, err := a.getActiveDedupStorage()
	if err != nil {
		a.Toast("初始化存储失败: " + err.Error())
		return
	}
	if a.dedupCacheBusy {
		a.Toast("正在维护缓存，请稍后再开始扫描")
		return
	}

	profileID := ""
	if a.dedupActiveProfileIdx >= 0 && a.dedupActiveProfileIdx < len(a.dedupProfiles.Profiles) {
		profileID = a.dedupProfiles.Profiles[a.dedupActiveProfileIdx].ID
	}

	a.dedupScanOpts.TargetDir = targetDir
	if a.dedupSelectedModeIdx == 0 {
		a.dedupScanOpts.Mode = dedup.ModeSimilar
		switch a.dedupSelectedDistanceIdx {
		case 0:
			a.dedupScanOpts.SimilarDistance = 5 // 严格
		case 1:
			a.dedupScanOpts.SimilarDistance = 8 // 标准
		case 2:
			a.dedupScanOpts.SimilarDistance = 12 // 宽松连拍
		}
	} else {
		a.dedupScanOpts.Mode = dedup.ModeExact
	}
	scanOpts := a.dedupScanOpts // snapshot: UI settings may change during the scan

	ctx, cancel := context.WithCancel(context.Background())
	a.dedupScanCancel = cancel
	a.dedupIsScanning = true
	a.dedupProgress = dedup.ScanProgress{Phase: "starting", PhaseTitle: "准备扫描..."}
	a.dedupGroups = nil
	a.dedupVisibleGroupLimit = dedupGroupPageSize
	a.dedupScanStore = store
	a.dedupScanProfileID = profileID
	a.dedupScanReadOnly = scanOpts.ReadOnly
	a.resetDedupThumbCache()
	a.syncSignals()
	bumpSig(a.dedupStateSig)
	bumpSig(a.dedupGroupsSig)

	var progressMu sync.Mutex
	var lastProgress dedup.ScanProgress
	lastProgressAt := time.Now()

	reportProgress := func(p dedup.ScanProgress) {
		progressMu.Lock()
		lastProgress = p
		now := time.Now()
		// Engine workers can report every few files. Throttle main-loop posts;
		// the final progress is committed together with the result groups.
		if now.Sub(lastProgressAt) < 100*time.Millisecond {
			progressMu.Unlock()
			return
		}
		lastProgressAt = now
		progressMu.Unlock()
		a.updateSignals(func() {
			a.dedupProgress = p
		}, a.dedupStateSig)
	}

	go func() {
		defer func() {
			a.updateSignals(func() {
				a.dedupIsScanning = false
			}, a.dedupStateSig)
		}()

		groups, err := a.dedupEngine.RunScan(ctx, store, scanOpts, reportProgress)
		if err != nil {
			if ctx.Err() != nil {
				a.Toast("已停止扫描")
			} else {
				a.Toast("扫描失败: " + err.Error())
			}
			return
		}
		if ctx.Err() != nil {
			a.Toast("已停止扫描")
			return
		}

		progressMu.Lock()
		finalProgress := lastProgress
		skipped := lastProgress.SkippedCount
		skippedDirs := lastProgress.SkippedDirs
		progressMu.Unlock()

		a.updateSignals(func() {
			a.dedupProgress = finalProgress
			a.dedupGroups = groups
			a.dedupVisibleGroupLimit = dedupGroupPageSize
			a.resetDedupThumbCache()
			a.recalculateDedupStatsLocked()
			a.refreshDedupCacheStats()
			// Publish the busy state together with the result frame so the
			// delete button cannot act before post-scan cache maintenance starts.
			a.dedupCacheBusy = true
		}, a.dedupStateSig, a.dedupGroupsSig)

		// A scan can write many thumbnails in one pass. Enforce the cache
		// ceiling in the background as soon as the scan finishes instead of
		// waiting for the next app launch.
		go func() {
			_, _ = storage.GetCacheManager().PruneCache(storage.DefaultCacheMaxBytes, storage.DefaultCacheMaxAge)
			a.updateSignals(func() {
				a.dedupCacheBusy = false
				a.refreshDedupCacheStats()
			}, a.dedupStateSig)
		}()

		dirNote := ""
		if skippedDirs > 0 {
			dirNote = fmt.Sprintf("，%d 个目录无法读取已跳过", skippedDirs)
		}
		// Exact-mode groups whose representative could not be decoded keep
		// their photos in the results; tell the user previews are missing
		// instead of miscounting those photos as skipped.
		previewNote := ""
		if finalProgress.PreviewFailedGroups > 0 {
			previewNote = fmt.Sprintf("，%d 组未能生成预览信息（照片仍保留在结果中）", finalProgress.PreviewFailedGroups)
		}
		switch {
		case len(groups) == 0 && skipped > 0:
			a.Toast(fmt.Sprintf("扫描完成，未发现重复或相似照片（%d 张图片无法读取或解码，已跳过%s）", skipped, dirNote))
		case len(groups) == 0:
			a.Toast("扫描完成，未发现重复或相似照片" + dirNote)
		case skipped > 0:
			a.Toast(fmt.Sprintf("扫描完成，发现 %d 组重复照片（%d 张图片无法读取或解码，已跳过%s%s）", len(groups), skipped, dirNote, previewNote))
		default:
			a.Toast(fmt.Sprintf("扫描完成，发现 %d 组重复照片%s%s", len(groups), dirNote, previewNote))
		}
	}()
}

func (a *App) cancelDedupScan() {
	if a.dedupScanCancel != nil {
		a.dedupScanCancel()
	}
}

// executeDedupDeletion deletes the currently selected photos. cleanAll picks
// the scope: when false, only groups already expanded for review are touched
// and the remaining groups keep their selections for a later batch; when true,
// every group — including ones never expanded — is cleaned as authorized by
// the confirm dialog.
func (a *App) executeDedupDeletion(cleanAll bool) {
	if a.dedupIsDeleting || a.dedupIsScanning || a.dedupCacheBusy || len(a.dedupGroups) == 0 {
		return
	}

	// Always use the store that produced the scan results. The user is allowed
	// to switch profiles in the picker, but cleanup must never be redirected to
	// a different server/local directory that merely shares the same paths.
	store := a.dedupScanStore
	if store == nil {
		a.Toast("清理会话已失效，请重新扫描后再清理")
		return
	}
	if a.dedupScanReadOnly || a.dedupScanOpts.ReadOnly {
		a.Toast("当前扫描为只读模式，无法执行清理")
		return
	}

	// Freeze the selection before starting the worker. The confirmation modal
	// may be dismissed while the worker is running, so it must never read the
	// live checkboxes again.
	allGroups := cloneDedupGroupsForDeletion(a.dedupGroups)
	visible := a.dedupVisibleGroupCount()
	if cleanAll || visible > len(allGroups) {
		visible = len(allGroups)
	}
	// Groups past the expanded review window keep their selections for a later
	// batch; they must survive the result rebuild untouched.
	deferred := allGroups[visible:]
	groups := allGroups[:visible]
	if !anyDedupSelection(groups) {
		if cleanAll {
			a.Toast("没有勾选任何待清理照片")
		} else {
			a.Toast("已展开审阅的分组中没有勾选待清理照片")
		}
		return
	}
	for _, g := range groups {
		if len(g.Photos) == 0 {
			continue
		}
		selected := 0
		for _, p := range g.Photos {
			if !p.Selected {
				continue
			}
			selected++
			if a.dedupScanProfileID != "" && p.StorageID != "" && p.StorageID != a.dedupScanProfileID {
				a.Toast("扫描结果中的存储源与清理会话不一致，已取消清理")
				return
			}
		}
		if selected == len(g.Photos) {
			a.Toast("每组至少需要保留 1 张照片，请取消勾选每组中的一张后重试")
			return
		}
	}

	trashOnly := a.dedupConfirmTrashOnly
	a.dedupIsDeleting = true
	bumpSig(a.dedupStateSig)
	ctx := context.Background()

	go func() {
		defer func() {
			a.update(func() {
				a.dedupIsDeleting = false
				a.dedupShowConfirmModal = false
			}, a.dedupStateSig)
		}()

		var deletedCount, failedCount int
		var freedBytes int64
		var deletedCacheKeys []string
		cacheMgr := storage.GetCacheManager()

		// Build new groups from immutable snapshots instead of mutating the
		// slices currently being rendered by the UI thread.
		newGroups := make([]*dedup.DuplicateGroup, 0, len(groups))
		for _, g := range groups {
			remainingPhotos := make([]*dedup.PhotoMeta, 0, len(g.Photos))
			for _, p := range g.Photos {
				if p.Selected {
					// Never delete based on a stale path: use a bounded per-file
					// context so a hung remote Stat/Open cannot freeze cleanup.
					opCtx, cancelOp := context.WithTimeout(ctx, 60*time.Second)
					matches := dedupFileStillMatches(opCtx, store, p)
					if !matches {
						cancelOp()
						failedCount++
						clone := *p
						remainingPhotos = append(remainingPhotos, &clone)
						continue
					}
					var delErr error
					if trashOnly {
						delErr = store.MoveToTrash(opCtx, p.Path)
					} else {
						delErr = store.Delete(opCtx, p.Path)
					}
					cancelOp()

					if delErr == nil {
						deletedCount++
						freedBytes += p.Size
						if p.CacheKey != "" {
							_ = cacheMgr.RemoveThumbnail(p.CacheKey)
							deletedCacheKeys = append(deletedCacheKeys, p.CacheKey)
						}
						continue
					}
					failedCount++
				}

				clone := *p
				remainingPhotos = append(remainingPhotos, &clone)
			}

			if len(remainingPhotos) >= 2 {
				ng := &dedup.DuplicateGroup{
					GroupID: g.GroupID,
					Mode:    g.Mode,
					Photos:  remainingPhotos,
				}
				// Preserve the user's explicit keep/delete choices after a
				// partial cleanup; only the scores and BestPick are refreshed.
				dedup.EvaluateAndScoreGroupPreserveSelection(ng)
				newGroups = append(newGroups, ng)
			}
		}
		// Groups outside the cleaned scope were never reviewed in this round;
		// reattach them unchanged so their selections survive for later.
		newGroups = append(newGroups, deferred...)

		// RemoveThumbnail marks the fingerprint map dirty; flush once after the
		// whole batch instead of writing fingerprints.json per deleted photo.
		_ = cacheMgr.FlushFingerprints()

		a.updateSignals(func() {
			a.dedupGroups = newGroups
			a.dropDedupThumbs(deletedCacheKeys)
			a.recalculateDedupStatsLocked()
			a.refreshDedupCacheStats()
		}, a.dedupStateSig, a.dedupGroupsSig)

		actionName := "移入回收站/隔离区"
		if !trashOnly {
			actionName = "彻底删除"
		}

		msg := fmt.Sprintf("清理完成！已%s %d 张废片，释放 %s 空间", actionName, deletedCount, services.FormatFileSize(freedBytes))
		if failedCount > 0 {
			msg += fmt.Sprintf("；%d 张删除失败，已保留在列表中", failedCount)
		}
		a.Toast(msg)
	}()
}

func (a *App) viewDedup() {
	a.ensureDedupProfilesLoaded()
	if a.dedupActiveProfileIdx < 0 || a.dedupActiveProfileIdx >= len(a.dedupProfiles.Profiles) {
		a.dedupActiveProfileIdx = 0
	}
	if !a.dedupCacheStatsLoaded && !a.dedupCacheStatsLoading {
		if a.dedupCacheStatsDirty {
			a.scheduleDedupCacheStatsRefresh()
		} else {
			a.refreshDedupCacheStats()
		}
	}

	scanOrDelBusy := func() bool {
		_ = a.dedupStateSig.Get()
		return a.dedupIsScanning || a.dedupIsDeleting
	}
	profileLocked := func() bool {
		_ = a.dedupStateSig.Get()
		return a.dedupIsScanning || a.dedupIsDeleting || len(a.dedupGroups) > 0 || a.dedupProfilesLoadErr != ""
	}
	targetInputDisabled := func() bool {
		_ = a.dedupStateSig.Get()
		return a.dedupIsScanning || a.dedupIsDeleting || a.dedupCacheBusy || a.dedupProfilesLoadErr != ""
	}
	cacheLocked := func() bool {
		_ = a.dedupStateSig.Get()
		return a.dedupCacheBusy || a.dedupIsScanning || a.dedupIsDeleting
	}

	ui.Column().Style(s.Gap(14)).Children(func() {
		PageHeader("照片去重", "本地与 WebDAV 相册的相似连拍及精确重复检测", func() {
			ui.Button("重置扫描").Disabled(scanOrDelBusy).OnClick(func() {
				a.resetDedupSession()
				ui.Current().Toast("已重置扫描结果与检测参数")
			})
		})

		ui.Dynamic(func() {
			_ = a.dedupStateSig.Get()
			if a.dedupProfilesLoadErr == "" {
				return
			}
			AlertBanner(BadgeDanger, "配置文件读取失败",
				"当前使用临时默认配置（不会覆盖原文件）: "+a.dedupProfilesLoadErr,
				func() {
					ui.Button("重试读取").Disabled(scanOrDelBusy).OnClick(func() {
						a.retryLoadDedupProfiles()
					})
				})
		})

		// 1. Storage Source and Target Card
		Card("存储源与扫描目标", IconFolder, func() {
			ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
				ui.Button("新建网盘连接").Disabled(profileLocked).OnClick(func() {
					a.dedupEditingIdx = -1
					a.dedupEditName = "我的 WebDAV"
					a.dedupEditType = storage.DriverWebDAV
					a.dedupEditWebdavURL = "https://"
					a.dedupEditWebdavUser = ""
					a.dedupEditWebdavPass = ""
					a.dedupEditWebdavPassVis = false
					a.dedupEditWebdavRoot = "/"
					a.dedupEditTestMsg = ""
					a.dedupShowConfigModal = true
					a.syncSignals()
					bumpSig(a.dedupStateSig)
				})
				ui.Show(func() bool {
					_ = a.dedupStateSig.Get()
					return a.dedupProfiles != nil &&
						a.dedupActiveProfileIdx >= 0 &&
						a.dedupActiveProfileIdx < len(a.dedupProfiles.Profiles) &&
						a.dedupProfiles.Profiles[a.dedupActiveProfileIdx].Type == storage.DriverWebDAV
				}, func() {
					ui.Button("编辑当前配置").Disabled(profileLocked).OnClick(func() {
						prof := a.dedupProfiles.Profiles[a.dedupActiveProfileIdx]
						a.dedupEditingIdx = a.dedupActiveProfileIdx
						a.dedupEditName = prof.Name
						a.dedupEditType = prof.Type
						a.dedupEditWebdavURL = prof.WebDAV.URL
						a.dedupEditWebdavUser = prof.WebDAV.Username
						a.dedupEditWebdavPassVis = false
						a.dedupEditWebdavRoot = prof.WebDAV.RootPath
						a.dedupEditTestMsg = ""
						if pass, err := storage.DecryptSecret(prof.WebDAV.Password); err != nil {
							a.dedupEditWebdavPass = ""
							a.dedupEditTestMsg = "原密码解密失败，请重新输入 WebDAV 密码"
						} else {
							a.dedupEditWebdavPass = pass
						}
						a.dedupShowConfigModal = true
						a.syncSignals()
						bumpSig(a.dedupStateSig)
					})
				})
				ui.Button("配置目录").OnClick(func() {
					_ = storage.OpenConfigFolder()
					ui.Current().Toast("已在系统文件管理器中打开配置目录")
				})
			})
		}, func() {
			ui.Column().Style(s.Gap(12)).Children(func() {
				// Profile selector (rebuilds only when the list of profile names changes)
				ui.DynamicOn(func() string {
					_ = a.dedupStateSig.Get()
					return strings.Join(a.dedupProfileNames(), "\x00")
				}, func(_ string) {
					profileNames := a.dedupProfileNames()
					if len(profileNames) == 0 {
						return
					}
					if a.dedupActiveProfileIdx < 0 || a.dedupActiveProfileIdx >= len(profileNames) {
						a.dedupActiveProfileIdx = 0
					}
					setIfChanged(a.dedupSelectedProfileSig, profileNames[a.dedupActiveProfileIdx])

					ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
						ui.Text("存储源:").Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(colTextSecondary))
						ui.Select(a.dedupSelectedProfileSig, profileNames).
							Disabled(profileLocked).
							OnChange(func() {
								selectedName := a.dedupSelectedProfileSig.Peek()
								for i, name := range profileNames {
									if name == selectedName {
										a.dedupActiveProfileIdx = i
										a.dedupProfiles.LastUsedID = a.dedupProfiles.Profiles[i].ID
										if a.dedupProfiles.Profiles[i].Type == storage.DriverLocal ||
											a.dedupProfiles.Profiles[i].Type == "" {
											if defP := a.dedupProfiles.Profiles[i].Local.DefaultPath; defP != "" {
												a.dedupScanOpts.TargetDir = defP
											} else {
												a.dedupScanOpts.TargetDir = defaultUserPath()
											}
										}
										a.syncSignals()
										bumpSig(a.dedupStateSig)
										a.saveDedupProfiles()
										break
									}
								}
							})
					})
				})

				// Target directory row (keyed on local vs WebDAV so typing never rebuilds inputs)
				ui.DynamicOn(func() bool {
					_ = a.dedupStateSig.Get()
					if a.dedupProfiles == nil || len(a.dedupProfiles.Profiles) == 0 {
						return true
					}
					idx := a.dedupActiveProfileIdx
					if idx < 0 || idx >= len(a.dedupProfiles.Profiles) {
						idx = 0
					}
					t := a.dedupProfiles.Profiles[idx].Type
					return t == storage.DriverLocal || t == ""
				}, func(isLocal bool) {
					if isLocal {
						ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
							ui.Text("扫描目录:").Style(s.FontSize(12), s.TextColor(colTextSecondary))
							ui.TextInput(a.dedupTargetDirSig).
								Placeholder("选择或输入待去重照片所在文件夹路径...").
								Style(s.Font("monospace"), s.Grow(1)).
								Disabled(targetInputDisabled).
								OnChange(func() {
									dir := a.dedupTargetDirSig.Peek()
									a.dedupScanOpts.TargetDir = dir
									if a.dedupProfiles != nil && a.dedupActiveProfileIdx >= 0 && a.dedupActiveProfileIdx < len(a.dedupProfiles.Profiles) {
										a.dedupProfiles.Profiles[a.dedupActiveProfileIdx].Local.DefaultPath = dir
										a.saveDedupProfiles()
									}
								})

							ui.Button("浏览文件夹").Disabled(targetInputDisabled).OnClick(func() {
								go func() {
									paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
										Title:     "选择待去重照片所在的文件夹",
										Directory: true,
									})
									if err == nil && len(paths) > 0 {
										var saveErrMsg string
										a.update(func() {
											a.dedupScanOpts.TargetDir = paths[0]
											if a.dedupProfiles != nil && a.dedupActiveProfileIdx >= 0 && a.dedupActiveProfileIdx < len(a.dedupProfiles.Profiles) {
												a.dedupProfiles.Profiles[a.dedupActiveProfileIdx].Local.DefaultPath = paths[0]
												if a.dedupProfilesLoadErr != "" {
													saveErrMsg = "配置文件读取失败，已禁止保存以避免覆盖原配置"
												} else if err := storage.SaveProfiles(a.dedupProfiles); err != nil {
													saveErrMsg = "保存配置失败: " + err.Error()
												}
											}
										}, a.dedupStateSig)
										if saveErrMsg != "" {
											a.Toast(saveErrMsg)
										}
									}
								}()
							})
						})
					} else {
						ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
							ui.Text("远程目录:").Style(s.FontSize(12), s.TextColor(colTextSecondary))
							ui.TextInput(a.dedupWebdavRootSig).
								Placeholder("如 /photo/2024").
								Style(s.Font("monospace"), s.Grow(1)).
								Disabled(targetInputDisabled).
								OnChange(func() {
									if a.dedupProfiles != nil && a.dedupActiveProfileIdx >= 0 && a.dedupActiveProfileIdx < len(a.dedupProfiles.Profiles) {
										a.dedupProfiles.Profiles[a.dedupActiveProfileIdx].WebDAV.RootPath = a.dedupWebdavRootSig.Peek()
										a.saveDedupProfiles()
									}
								})

							ui.Button("测试读写权限").Disabled(cacheLocked).OnClick(func() {
								store, rootPath, err := a.getActiveDedupStorage()
								if err != nil {
									a.Toast("创建客户端失败: " + err.Error())
								} else {
									go func() {
										ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
										defer cancel()
										w, d, err := store.CheckPermission(ctx, rootPath)
										if err != nil {
											a.Toast("权限测试未通过: " + err.Error())
										} else if !w || !d {
											a.Toast("权限测试未通过: 缺少写入或删除权限")
										} else {
											a.Toast("测试成功: 具备读写与删除权限")
										}
									}()
								}
							})
						})
					}
				})

				// Transparent config file and cache display row
				ui.Row().
					Style(s.Padding(8, 10), s.Radius(6), s.Background(colSubPanel), s.BorderWidth(1), s.BorderColor(colBorder), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(8), s.Wrap(true)).
					Children(func() {
						ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
							ui.Text("配置:").Style(s.FontSize(11), s.TextColor(colTextMuted))
							ui.Text(storage.GetConfigPath()).Style(s.FontSize(10), s.Font("monospace"), s.TextColor(colTextSecondary))
						})

						ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
							ui.Text(func() string {
								_ = a.dedupStateSig.Get()
								return fmt.Sprintf("缓存 %s · 缩略图 %d · 指纹 %d",
									services.FormatFileSize(a.dedupCacheStatsBytes), a.dedupCacheStatsCount, a.dedupCacheStatsFpCount)
							}).Style(s.FontSize(10), s.Font("monospace"), s.TextColor(colTextMuted))

							ui.Button("查看缓存").OnClick(func() {
								go func() {
									if err := storage.GetCacheManager().OpenCacheFolder(); err != nil {
										a.Toast("打开缓存目录失败: " + err.Error())
										return
									}
									a.Toast("已在文件管理器中打开缓存目录")
								}()
							})

							ui.Button("清理过期").Disabled(cacheLocked).OnClick(func() {
								a.pruneDedupCache()
							})

							ui.Button("清空缓存").
								Disabled(func() bool {
									_ = a.dedupStateSig.Get()
									return a.dedupCacheBusy || a.dedupIsScanning || a.dedupIsDeleting || a.dedupCacheStatsBytes == 0
								}).
								OnClick(func() {
									a.requestClearDedupCache()
								})
						})
					})
			})
		})

		// 2. Scan Options & Actions Card
		Card("去重模式与参数", IconDedup, nil, func() {
			ui.Column().Style(s.Gap(12)).Children(func() {
				// Mode selection
				ui.Row().Style(s.Gap(10), s.Align(s.Center), s.Wrap(true)).Children(func() {
					ui.Text("检测算法:").Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(colTextSecondary))
					ui.Segmented(a.dedupSelectedModeSig, "相似/连拍去重 (推荐)", "完全精确去重 (字节级)").
						Disabled(scanOrDelBusy).
						OnChange(func() {
							a.dedupSelectedModeIdx = a.dedupSelectedModeSig.Peek()
						})
				})

				// Similar threshold
				ui.Show(func() bool { return a.dedupSelectedModeSig.Get() == 0 }, func() {
					ui.Row().Style(s.Gap(10), s.Align(s.Center), s.Wrap(true)).Children(func() {
						ui.Text("灵敏度:").Style(s.FontSize(12), s.TextColor(colTextSecondary))
						ui.Segmented(a.dedupSelectedDistSig, "严格 (5)", "标准 (8)", "宽松连拍 (12)").
							Disabled(scanOrDelBusy).
							OnChange(func() {
								a.dedupSelectedDistanceIdx = a.dedupSelectedDistSig.Peek()
							})
					})
				})

				// Checkboxes & Buttons
				ui.Row().Style(s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(10), s.Wrap(true)).Children(func() {
					ui.Row().Style(s.Gap(16), s.Align(s.Center), s.Wrap(true)).Children(func() {
						ui.Checkbox(a.dedupRecursiveSig, "包含所有子目录").
							Disabled(scanOrDelBusy).
							OnChange(func() {
								a.dedupScanOpts.Recursive = a.dedupRecursiveSig.Peek()
							})
						ui.Checkbox(a.dedupReadOnlySig, "只读扫描 (仅分析，不检查删除权限)").
							Disabled(scanOrDelBusy).
							OnChange(func() {
								a.dedupScanOpts.ReadOnly = a.dedupReadOnlySig.Peek()
								bumpSig(a.dedupStateSig)
							})
					})

					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Show(func() bool {
							_ = a.dedupStateSig.Get()
							return !a.dedupIsScanning
						}, func() {
							ui.PrimaryButton("开始扫描").
								Style(s.Width(136), s.Height(34)).
								Disabled(func() bool {
									_ = a.dedupStateSig.Get()
									return a.dedupIsDeleting || a.dedupCacheBusy
								}).
								OnClick(func() {
									a.startDedupScan()
								})
						}, func() {
							DangerButton("停止扫描", nil, func() {
								a.cancelDedupScan()
							})
						})
					})
				})
			})
		})

		// 3. Scan Progress Section (Displayed when scanning)
		ui.Show(func() bool {
			_ = a.dedupStateSig.Get()
			return a.dedupIsScanning
		}, func() {
			Card("扫描进度", IconRefresh, nil, func() {
				ui.Column().Style(s.Gap(8)).Children(func() {
					ui.Row().Style(s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
						ui.Text(func() string {
							_ = a.dedupStateSig.Get()
							return a.dedupProgress.PhaseTitle
						}).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(colAccentText))
						ui.Text(func() string {
							_ = a.dedupStateSig.Get()
							return fmt.Sprintf("%.0f%%", a.dedupProgress.Percent*100)
						}).Style(s.FontSize(12), s.FontWeight(s.Bold), s.Font("monospace"), s.TextColor(colAccentText))
					})

					ui.ProgressBar(func() float64 {
						_ = a.dedupStateSig.Get()
						pctVal := a.dedupProgress.Percent
						if pctVal < 0 {
							return 0
						}
						if pctVal > 1.0 {
							return 1.0
						}
						return pctVal
					})

					ui.Show(func() bool {
						_ = a.dedupStateSig.Get()
						return a.dedupProgress.CurrentFile != ""
					}, func() {
						ui.Text(func() string {
							_ = a.dedupStateSig.Get()
							return "正在处理: " + a.dedupProgress.CurrentFile
						}).Style(s.FontSize(11), s.Font("monospace"), s.TextColor(colTextMuted), s.MaxLines(1))
					})
				})
			})
		})

		// 4. Results Review Section (Displayed when groups exist)
		ui.Dynamic(func() {
			_ = a.dedupGroupsSig.Get()
			if len(a.dedupGroups) == 0 {
				return
			}

			isDeleting := func() bool {
				_ = a.dedupStateSig.Get()
				return a.dedupIsDeleting
			}

			// Summary Actions Banner
			ui.Row().
				Style(s.Padding(12, 16), s.Radius(8), s.Background(colPanel), s.BorderWidth(1), s.BorderColor(colBorder), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(10), s.Wrap(true)).
				Children(func() {
					ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
						ui.Textf("发现 %d 组重复照片", len(a.dedupGroups)).Style(s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(colText))
						StatusBadge(func() string {
							_ = a.dedupStateSig.Get()
							return fmt.Sprintf("待清理 %d 张", a.dedupSelectedDeleteCount)
						}, BadgeDanger)
						StatusBadge(func() string {
							_ = a.dedupStateSig.Get()
							return fmt.Sprintf("释放 %s", services.FormatFileSize(a.dedupSelectedDeleteBytes))
						}, BadgeSuccess)
					})

					ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
						ui.Button("应用推荐保留").Disabled(isDeleting).OnClick(func() {
							a.applyRecommendedKeepAll()
						})
						ui.Button("反选").Disabled(isDeleting).OnClick(func() {
							for _, g := range a.dedupGroups {
								for _, ph := range g.Photos {
									if ph.ID == g.BestPickID {
										ph.Selected = false
										continue
									}
									ph.Selected = !ph.Selected
								}
							}
							a.recalculateDedupStats()
							a.Toast("已反选（每组推荐保留项不会被勾选）")
						})
						DangerButton(func() string {
							_ = a.dedupStateSig.Get()
							return fmt.Sprintf("开始清理 (%d 张)", a.dedupSelectedDeleteCount)
						}, func() bool {
							_ = a.dedupStateSig.Get()
							return a.dedupSelectedDeleteCount == 0 || a.dedupScanReadOnly || a.dedupScanOpts.ReadOnly || a.dedupIsDeleting || a.dedupIsScanning || a.dedupCacheBusy
						}, func() {
							if a.dedupScanReadOnly || a.dedupScanOpts.ReadOnly {
								a.Toast("当前扫描为只读模式，无法执行清理")
							} else {
								a.dedupConfirmTrashOnly = true
								a.dedupShowConfirmModal = true
								a.syncSignals()
								bumpSig(a.dedupStateSig)
							}
						})
					})
				})

			visibleGroupCount := a.dedupVisibleGroupCount()
			if visibleGroupCount < len(a.dedupGroups) {
				ui.Textf("为保持界面流畅，当前展开前 %d 组（共 %d 组）；未展开的分组已按推荐预选，可在清理确认弹窗中选择分批清理或一并清理。",
					visibleGroupCount, len(a.dedupGroups)).
					Style(s.FontSize(11), s.TextColor(colTextMuted))
			}

			type thumbKey struct {
				bmp     *ui.Bitmap
				loading bool
			}

			for groupIdx := 0; groupIdx < visibleGroupCount; groupIdx++ {
				grp := a.dedupGroups[groupIdx]
				gTitle := fmt.Sprintf("第 %d 组 (%d 张)", groupIdx+1, len(grp.Photos))

				Card(gTitle, IconImage, func() {
					ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
						PillBadge(fmt.Sprintf("相似度 %d%%", grp.SimilarityPercent))
						StatusBadge(func() string {
							_ = a.dedupStateSig.Get()
							return fmt.Sprintf("可释放 %s", services.FormatFileSize(grp.TotalWastedBytes))
						}, BadgeNeutral)
					})
				}, func() {
					ui.Row().Style(s.Gap(10), s.Wrap(true)).Children(func() {
						for _, ph := range grp.Photos {
							photo := ph
							isBest := photo.ID == grp.BestPickID
							thumbSig := a.getDedupThumbSignal(photo.CacheKey)

							cardBorder := func() s.Color {
								_ = a.dedupStateSig.Get()
								switch {
								case photo.Selected:
									return pal().DangerBorder
								case isBest:
									return pal().SuccessBorder
								default:
									return pal().Border
								}
							}

							ui.Column().
								Style(s.Width(212), s.Padding(10), s.Radius(6), s.Background(colSubPanel), s.BorderWidth(1), s.BorderColor(cardBorder), s.Gap(8)).
								Children(func() {
									// Thumbnail with on-demand async load and per-photo O(1) notification
									ui.DynamicOn(func() thumbKey {
										if thumbSig != nil {
											_ = thumbSig.Get()
										}
										bmp, loading := a.getDedupThumbBitmap(photo)
										return thumbKey{bmp: bmp, loading: loading}
									}, func(k thumbKey) {
										if k.bmp != nil {
											ui.Image(k.bmp).Style(s.Width(190), s.Height(128), s.Radius(4))
										} else {
											placeholder := "无预览图"
											if k.loading {
												placeholder = "加载中..."
											}
											ui.Box().Style(s.Width(190), s.Height(128), s.Radius(4), s.Background(colPanel), s.BorderWidth(1), s.BorderColor(colBorder), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
												ui.Text(placeholder).Style(s.FontSize(11), s.TextColor(colTextMuted))
											})
										}
									})

									// Badge & Selection row
									ui.Row().Style(s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
										ui.DynamicOn(func() bool {
											_ = a.dedupStateSig.Get()
											return photo.Selected
										}, func(selected bool) {
											switch {
											case selected:
												StatusBadge("待清理", BadgeDanger)
											case isBest:
												StatusBadge("推荐保留", BadgeSuccess)
											default:
												StatusBadge("保留", BadgeNeutral)
											}
										})
										selSig := ui.NewSignal(photo.Selected)
										ui.Watch(func() bool {
											_ = a.dedupStateSig.Get()
											return photo.Selected
										}, func(sel, _ bool) {
											setIfChanged(selSig, sel)
										})
										ui.Checkbox(selSig, "清理").
											Disabled(isDeleting).
											OnChange(func() {
												photo.Selected = selSig.Peek()
												a.recalculateDedupStats()
											})
									})

									// Filename & Path
									ui.Column().Style(s.Gap(2)).Children(func() {
										ui.Text(photo.Name).Style(s.FontSize(11), s.FontWeight(s.Bold), s.Font("monospace"), s.TextColor(colText), s.MaxLines(1))
										ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
											ui.Text(photo.Path).Style(s.FontSize(9), s.Font("monospace"), s.TextColor(colTextMuted), s.MaxLines(1), s.Grow(1), s.MinWidth(0))
											CopyButton(func() string { return photo.Path })
										})
									})

									// Metadata Info
									ui.Column().Style(s.Gap(2)).Children(func() {
										ui.Textf("%dx%d · %s", photo.Width, photo.Height, services.FormatFileSize(photo.Size)).
											Style(s.FontSize(10), s.Font("monospace"), s.TextColor(colTextSecondary))
										ui.Textf("清晰度 %.1f", photo.BlurScore).
											Style(s.FontSize(10), s.Font("monospace"), s.TextColor(colTextMuted))
										if photo.CameraModel != "" {
											ui.Text("相机: "+photo.CameraModel).Style(s.FontSize(10), s.TextColor(colTextMuted), s.MaxLines(1))
										}
										for _, reason := range photo.ScoreReasons {
											ui.Text("• "+reason).Style(s.FontSize(10), s.TextColor(colAccentText), s.MaxLines(1))
										}
										ui.Textf("%08x / %08x", uint32(photo.PHash), uint32(photo.DHash)).
											Style(s.FontSize(9), s.Font("monospace"), s.TextColor(colTextMuted))
									})
								})
						}
					})
				})
			}

			if visibleGroupCount < len(a.dedupGroups) {
				remaining := len(a.dedupGroups) - visibleGroupCount
				ui.Row().Style(s.Justify(s.Center), s.Padding(6)).Children(func() {
					ui.Button(fmt.Sprintf("加载更多分组（还有 %d 组）", remaining)).OnClick(func() {
						a.dedupVisibleGroupLimit += dedupGroupPageSize
						bumpSig(a.dedupStateSig)
						bumpSig(a.dedupGroupsSig)
					})
				})
			}
		})
	})

	// Modals
	a.viewDedupConfigModal()
	a.viewDedupConfirmModal()
	a.viewDedupCacheClearModal()
}

func (a *App) viewDedupConfigModal() {
	ui.Watch(a.dedupShowConfigModalSig.Get, func(open, _ bool) {
		a.dedupShowConfigModal = open
	})

	ui.Dialog(a.dedupShowConfigModalSig, func(panel ui.Element) {
		ModalShell(480, func() {
			ui.Text("配置 WebDAV 远程存储").Style(s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(colText))

			ui.Column().Style(s.Gap(10)).Children(func() {
				ui.Text("配置名称").Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(colTextSecondary))
				ui.TextInput(a.dedupEditNameSig).
					Placeholder("例如: 家用群晖 NAS").
					OnChange(func() {
						a.dedupEditName = a.dedupEditNameSig.Peek()
					})

				ui.Text("WebDAV URL").Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(colTextSecondary))
				ui.TextInput(a.dedupEditWebdavURLSig).
					Placeholder("https://nas.example.com:5006").
					Style(s.Font("monospace")).
					OnChange(func() {
						a.dedupEditWebdavURL = a.dedupEditWebdavURLSig.Peek()
					})

				ui.Row().Style(s.Gap(10)).Children(func() {
					ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
						ui.Text("账号").Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(colTextSecondary))
						ui.TextInput(a.dedupEditWebdavUserSig).
							Placeholder("admin").
							Style(s.Font("monospace")).
							OnChange(func() {
								a.dedupEditWebdavUser = a.dedupEditWebdavUserSig.Peek()
							})
					})
					ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
						ui.Row().Style(s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
							ui.Text("密码").Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(colTextSecondary))
							eyeBtn := ui.ButtonBase().
								Style(
									s.Padding(2, 6), s.Radius(4), s.Gap(4), s.Align(s.Center), s.Cursor(s.CursorPointer),
									s.Dynamic(func() s.Attr {
										return s.Hover(s.Background(pal().SurfaceHover))
									}),
								).
								OnClick(func() {
									a.dedupEditWebdavPassVis = !a.dedupEditWebdavPassVis
									setIfChanged(a.dedupEditWebdavPassVisSig, a.dedupEditWebdavPassVis)
								})
							eyeBtn.Children(func() {
								ui.Show(a.dedupEditWebdavPassVisSig.Get, func() {
									ui.Icon(IconEyeOff).Style(s.Width(12), s.Height(12), s.TextColor(colTextMuted))
									ui.Text("隐藏").Style(s.FontSize(10), s.TextColor(colTextMuted))
								}, func() {
									ui.Icon(IconEye).Style(s.Width(12), s.Height(12), s.TextColor(colTextMuted))
									ui.Text("显示").Style(s.FontSize(10), s.TextColor(colTextMuted))
								})
							})
						})

						ui.TextInput(a.dedupEditWebdavPassSig).
							Placeholder("密码...").
							Password(func() bool { return !a.dedupEditWebdavPassVisSig.Get() }).
							Style(s.Font("monospace")).
							OnChange(func() {
								a.dedupEditWebdavPass = a.dedupEditWebdavPassSig.Peek()
							})
					})
				})

				ui.Text("远程根目录").Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(colTextSecondary))
				ui.TextInput(a.dedupEditWebdavRootSig).
					Placeholder("/photo").
					Style(s.Font("monospace")).
					OnChange(func() {
						a.dedupEditWebdavRoot = a.dedupEditWebdavRootSig.Peek()
					})

				ui.Show(func() bool {
					_ = a.dedupStateSig.Get()
					return a.dedupEditTestMsg != ""
				}, func() {
					ui.Text(func() string {
						_ = a.dedupStateSig.Get()
						return a.dedupEditTestMsg
					}).Style(s.FontSize(11), s.TextColor(colAccentText))
				})
			})

			ui.Row().Style(s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
				ui.Button("测试权限").
					Disabled(func() bool {
						_ = a.dedupStateSig.Get()
						return a.dedupEditTesting
					}).
					OnClick(func() {
						testURL := a.dedupEditWebdavURL
						testUser := a.dedupEditWebdavUser
						testPass := a.dedupEditWebdavPass
						testRoot := a.dedupEditWebdavRoot
						a.dedupEditTesting = true
						a.dedupEditTestMsg = "正在测试连接与权限..."
						bumpSig(a.dedupStateSig)
						go func() {
							store := storage.NewWebDAVStorage("test", testURL, testUser, testPass, testRoot)
							ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
							defer cancel()
							w, d, err := store.CheckPermission(ctx, testRoot)
							a.updateSignals(func() {
								a.dedupEditTesting = false
								switch {
								case err != nil:
									a.dedupEditTestMsg = "测试未通过: " + err.Error()
								case !w || !d:
									a.dedupEditTestMsg = "测试未通过: 缺少写入或删除权限"
								default:
									a.dedupEditTestMsg = "测试成功: 具备读写与删除权限"
								}
							}, a.dedupStateSig)
						}()
					})

				ui.Row().Style(s.Gap(8)).Children(func() {
					ui.Button("取消").OnClick(func() {
						a.dedupShowConfigModal = false
						setIfChanged(a.dedupShowConfigModalSig, false)
					})
					ui.PrimaryButton("保存配置").
						Disabled(func() bool {
							_ = a.dedupStateSig.Get()
							return a.dedupProfilesLoadErr != ""
						}).
						OnClick(func() {
							if msg := dedupWebdavPasswordSaveError(a.dedupEditingIdx, a.dedupProfiles.Profiles, a.dedupEditWebdavPass); msg != "" {
								a.Toast(msg)
								return
							}
							encPass, encErr := storage.EncryptSecret(a.dedupEditWebdavPass)
							if encErr != nil {
								a.Toast("保存配置失败: " + encErr.Error())
								return
							}
							newProf := storage.Profile{
								ID:        fmt.Sprintf("webdav_%d", time.Now().UnixNano()),
								Name:      a.dedupEditName,
								Type:      storage.DriverWebDAV,
								UpdatedAt: time.Now(),
								WebDAV: storage.WebDAVConfig{
									URL:      a.dedupEditWebdavURL,
									Username: a.dedupEditWebdavUser,
									Password: encPass,
									RootPath: a.dedupEditWebdavRoot,
								},
							}

							if a.dedupEditingIdx >= 0 && a.dedupEditingIdx < len(a.dedupProfiles.Profiles) {
								newProf.ID = a.dedupProfiles.Profiles[a.dedupEditingIdx].ID
								newProf.CreatedAt = a.dedupProfiles.Profiles[a.dedupEditingIdx].CreatedAt
								a.dedupProfiles.Profiles[a.dedupEditingIdx] = newProf
							} else {
								newProf.CreatedAt = time.Now()
								a.dedupProfiles.Profiles = append(a.dedupProfiles.Profiles, newProf)
								a.dedupActiveProfileIdx = len(a.dedupProfiles.Profiles) - 1
							}
							a.dedupProfiles.LastUsedID = newProf.ID
							if err := a.saveDedupProfiles(); err != nil {
								return
							}
							a.dedupShowConfigModal = false
							setIfChanged(a.dedupShowConfigModalSig, false)
							a.syncSignals()
							bumpSig(a.dedupStateSig)
							a.Toast("配置已保存")
						})
				})
			})
		})
	})
}

func (a *App) viewDedupConfirmModal() {
	ui.Watch(a.dedupShowConfirmModalSig.Get, func(open, _ bool) {
		a.dedupShowConfirmModal = open
	})

	ui.Dialog(a.dedupShowConfirmModalSig, func(panel ui.Element) {
		ModalShell(440, func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Icon(IconWarn).Style(s.Width(18), s.Height(18), s.TextColor(colDanger))
				ui.Text("确认清理废片照片").Style(s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(colText))
			})

			ui.Dynamic(func() {
				_ = a.dedupStateSig.Get()
				totalCount, totalBytes := dedupSelectionStats(a.dedupGroups, len(a.dedupGroups))
				visibleCount := a.dedupVisibleGroupCount()
				expandedSel, expandedBytes := dedupSelectionStats(a.dedupGroups, visibleCount)
				unexpanded := len(a.dedupGroups) - visibleCount

				if unexpanded > 0 {
					ui.Textf("已展开审阅 %d 组（勾选 %d 张，共 %s）；另有 %d 组未在界面展开审阅（已按推荐预选，勾选 %d 张）。",
						visibleCount, expandedSel, services.FormatFileSize(expandedBytes), unexpanded, totalCount-expandedSel).
						Style(s.FontSize(12), s.TextColor(colText))
					ui.Text("建议优先「仅清理已展开审阅的分组」逐批复核；确认信任系统推荐保留结果时，再选择一并清理全部分组。").
						Style(s.FontSize(11), s.TextColor(colTextMuted))
				} else {
					ui.Textf("即将清理已选中的 %d 张废片，预计可释放 %s 空间。",
						totalCount, services.FormatFileSize(totalBytes)).
						Style(s.FontSize(12), s.TextColor(colText))
				}
			})

			ui.Column().Style(s.Gap(8), s.Padding(10), s.Radius(6), s.Background(colSubPanel), s.BorderWidth(1), s.BorderColor(colBorder)).Children(func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Checkbox(a.dedupConfirmTrashOnlySig, "移至系统回收站 / 隔离目录 (推荐，可安全恢复)").
						Disabled(func() bool {
							_ = a.dedupStateSig.Get()
							return a.dedupIsDeleting
						}).
						OnChange(func() {
							a.dedupConfirmTrashOnly = a.dedupConfirmTrashOnlySig.Peek()
						})
				})
			})

			ui.Dynamic(func() {
				_ = a.dedupStateSig.Get()
				totalCount, _ := dedupSelectionStats(a.dedupGroups, len(a.dedupGroups))
				visibleCount := a.dedupVisibleGroupCount()
				expandedSel, _ := dedupSelectionStats(a.dedupGroups, visibleCount)
				unexpanded := len(a.dedupGroups) - visibleCount

				ui.Row().Style(s.Justify(s.End), s.Gap(8), s.Wrap(true)).Children(func() {
					ui.Button("取消").Disabled(a.dedupIsDeleting).OnClick(func() {
						a.dedupShowConfirmModal = false
						setIfChanged(a.dedupShowConfirmModalSig, false)
					})
					if unexpanded > 0 {
						ui.Button(fmt.Sprintf("仅清理已展开 %d 组 (%d 张)", visibleCount, expandedSel)).
							Disabled(a.dedupIsDeleting || expandedSel == 0).OnClick(func() {
							a.executeDedupDeletion(false)
						})
						DangerButton(
							fmt.Sprintf("一并清理全部 %d 组 (%d 张)", len(a.dedupGroups), totalCount),
							func() bool { return a.dedupIsDeleting || totalCount == 0 },
							func() { a.executeDedupDeletion(true) },
						)
					} else {
						DangerButton(
							"确认执行清理",
							func() bool { return a.dedupIsDeleting },
							func() { a.executeDedupDeletion(true) },
						)
					}
				})
			})
		})
	})
}

func (a *App) viewDedupCacheClearModal() {
	ui.Watch(a.dedupShowCacheClearModalSig.Get, func(open, _ bool) {
		a.dedupShowCacheClearModal = open
	})

	ui.Dialog(a.dedupShowCacheClearModalSig, func(panel ui.Element) {
		ModalShell(440, func() {
			ui.Text("清空本地缓存").Style(s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(colText))
			ui.Text(func() string {
				_ = a.dedupStateSig.Get()
				return fmt.Sprintf("将删除 %d 张缩略图和 %d 条指纹缓存，共 %s。此操作不会修改原始照片。",
					a.dedupCacheStatsCount, a.dedupCacheStatsFpCount, services.FormatFileSize(a.dedupCacheStatsBytes))
			}).Style(s.FontSize(12), s.TextColor(colText))
			ui.Text("清空后下次扫描需要重新读取和解码图片，但不会影响照片本身。").
				Style(s.FontSize(11), s.TextColor(colTextMuted))

			ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
				ui.Button("取消").
					Disabled(func() bool {
						_ = a.dedupStateSig.Get()
						return a.dedupCacheBusy
					}).
					OnClick(func() {
						a.dedupShowCacheClearModal = false
						setIfChanged(a.dedupShowCacheClearModalSig, false)
					})
				DangerButton("确认清空", func() bool {
					_ = a.dedupStateSig.Get()
					return a.dedupCacheBusy
				}, func() {
					a.executeClearDedupCache()
				})
			})
		})
	})
}
