package app

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/welllog/otool/internal/services"
	"github.com/welllog/otool/internal/services/dedup"
	"github.com/welllog/otool/internal/services/mount"
	"github.com/welllog/otool/internal/storage"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// AppVersion is the single source of truth for the application version.
var AppVersion = "v0.3.1"

const (
	PageText = iota
	PageFile
	PageConversion
	PageImage
	PageQRCode
	PageDedup
	PageMount
)

type App struct {
	toastMu    sync.Mutex
	stateMu    sync.RWMutex
	headlessMu sync.Mutex
	win        *mygo.Window
	uiCtx      *ui.Context
	toastQueue []string

	// Active navigation page & theme mode
	currentPage int
	themeMode   ThemeMode
	isDark      bool
	systemDark  bool

	// Services
	cryptoSrv         *services.CryptoService
	mountManager      *mount.Manager
	mountUI           *mountUIState
	mountShutdownOnce sync.Once

	// --- Text Page State ---
	textIn            string
	textOut           string
	textOpt           string
	textSecretKey     string
	textSecretVisible bool
	textCheckHmac     bool

	// --- File Page State ---
	filePath          string
	fileOpt           string
	fileSecretKey     string
	fileSecretVisible bool
	fileOutText       string
	fileProgress      int64
	fileShowProgress  bool
	fileIsProcessing  bool
	fileConfirmModal  bool

	// --- Conversion Page State ---
	convInText       string
	convInBase       int
	convOutBase      int
	convInSelectStr  string
	convOutSelectStr string
	convOutText      string
	convHasError     bool

	// --- QR Code Page State ---
	qrTab           int
	qrDecodeGen     atomic.Uint64
	qrDecodeFile    string
	qrDecodeText    string
	qrDecodeThumb   *ui.Bitmap
	qrIsDecoding    bool
	qrEncodeText    string
	qrStyle         int    // 0: 标准方块, 1: 精致圆点, 2: 圆角流动
	qrRecover       int    // 0: L, 1: M, 2: Q, 3: H
	qrFormat        string // "png", "jpeg", "svg"
	qrFgColor       string // 前景色 Hex (如 "#000000", "#1e40af")
	qrSize          float64
	qrLogoPath      string
	qrLogoThumb     *ui.Bitmap
	qrSavePath      string
	qrPreviewBitmap *ui.Bitmap
	qrLastSavedName string

	// --- Image Page State ---
	imgTab          int // 0: 精细处理与裁剪, 1: 文件夹全量批处理
	imgListGen      atomic.Uint64
	imgFiles        []string
	imgInfos        []*services.ImageInfo
	imgThumbs       []*ui.Bitmap
	imgOpts         services.ImageOptions
	imgOutPath      string
	imgProgress     int
	imgDoneCount    int
	imgShowProgress bool
	imgCurFile      string
	imgIsProcessing bool

	// --- Image Folder Batch State ---
	folderSrcPath      string
	folderOutPath      string
	folderOutCustom    bool
	folderReplaceOrig  bool
	folderRecursive    bool
	folderSkipSame     bool
	folderKeepTree     bool
	folderIsProcessing bool
	folderShowProgress bool
	folderProgress     int
	folderDoneCount    int
	folderTotalCount   int
	folderCurFile      string
	folderSuccessCount int
	folderCopiedCount  int
	folderFailCount    int
	folderSkippedCount int
	folderConfirmModal bool

	// --- Image Crop Modal State ---
	imgCropModalOpen  bool
	imgCropTempX      int
	imgCropTempY      int
	imgCropTempW      int
	imgCropTempH      int
	imgCropOrigW      int
	imgCropOrigH      int
	imgCropTarget     string
	imgCropDragMode   int
	imgCropDragStartX float32
	imgCropDragStartY float32
	imgCropInitX      int
	imgCropInitY      int
	imgCropInitW      int
	imgCropInitH      int

	// --- Photo Dedup Page State ---
	dedupProfiles               *storage.ProfilesFile
	dedupProfilesLoadErr        string
	dedupActiveProfileIdx       int
	dedupEngine                 *dedup.Engine
	dedupScanOpts               dedup.ScanOptions
	dedupScanCancel             context.CancelFunc
	dedupScanStore              storage.Storage // storage used by the scan that produced dedupGroups
	dedupScanProfileID          string          // profile ID that produced dedupGroups
	dedupScanReadOnly           bool            // read-only flag of the scan that produced dedupGroups
	dedupIsScanning             bool
	dedupProgress               dedup.ScanProgress
	dedupGroups                 []*dedup.DuplicateGroup
	dedupVisibleGroupLimit      int
	dedupSelectedDeleteBytes    int64
	dedupSelectedDeleteCount    int
	dedupThumbs                 map[string]*ui.Bitmap
	dedupThumbOrder             []string
	dedupThumbSigs              map[string]*ui.Signal[uint64]
	dedupThumbMu                sync.Mutex
	dedupThumbPending           map[string]bool
	dedupThumbMissing           map[string]bool
	dedupThumbQueue             []dedupThumbRequest
	dedupThumbCond              *sync.Cond
	dedupThumbCancel            chan struct{}
	dedupThumbGeneration        uint64
	dedupThumbWorkersOnce       sync.Once
	dedupCacheStatsBytes        int64
	dedupCacheStatsCount        int
	dedupCacheStatsFpCount      int
	dedupCacheStatsLoaded       bool
	dedupCacheStatsLoading      bool
	dedupCacheStatsDirty        bool
	dedupCacheStatsLastRefresh  time.Time
	dedupCacheStatsRefreshTimer *time.Timer
	dedupCacheStatsRequest      uint64
	dedupCacheMaintenance       bool
	dedupCacheBusy              bool
	dedupShowCacheClearModal    bool
	dedupStatusMsg              string
	dedupSelectedDistanceIdx    int // 0: 严格(5), 1: 标准(8), 2: 宽松(12)
	dedupSelectedModeIdx        int // 0: 相似/连拍去重, 1: 完全精确去重

	// Dedup profile edit modal state
	dedupShowConfigModal   bool
	dedupEditingIdx        int // -1 for new, >= 0 for editing
	dedupEditName          string
	dedupEditType          string
	dedupEditWebdavURL     string
	dedupEditWebdavUser    string
	dedupEditWebdavPass    string
	dedupEditWebdavRoot    string
	dedupEditWebdavPassVis bool
	dedupEditTestMsg       string
	dedupEditTesting       bool

	// Dedup delete confirmation modal
	dedupShowConfirmModal bool
	dedupConfirmTrashOnly bool
	dedupIsDeleting       bool

	// --- MyGo 1.0 Reactive Signals ---
	pageSig      *ui.Signal[int]
	themeModeSig *ui.Signal[ThemeMode]
	isDarkSig    *ui.Signal[bool]
	toastSig     *ui.Signal[uint64]

	// Text signals
	textInSig        *ui.Signal[string]
	textOutSig       *ui.Signal[string]
	textOptSig       *ui.Signal[string]
	textSecretKeySig *ui.Signal[string]
	textSecretVisSig *ui.Signal[bool]
	textCheckHmacSig *ui.Signal[bool]

	// File signals
	filePathSig         *ui.Signal[string]
	fileOptSig          *ui.Signal[string]
	fileSecretKeySig    *ui.Signal[string]
	fileSecretVisSig    *ui.Signal[bool]
	fileOutTextSig      *ui.Signal[string]
	fileProgressSig     *ui.Signal[int64]
	fileShowProgressSig *ui.Signal[bool]
	fileIsProcessingSig *ui.Signal[bool]
	fileConfirmModalSig *ui.Signal[bool]

	// Conversion signals
	convInTextSig    *ui.Signal[string]
	convInBaseSig    *ui.Signal[int]
	convOutBaseSig   *ui.Signal[int]
	convInSelectSig  *ui.Signal[string]
	convOutSelectSig *ui.Signal[string]
	convOutTextSig   *ui.Signal[string]
	convHasErrorSig  *ui.Signal[bool]

	// QR signals
	qrTabSig        *ui.Signal[int]
	qrDecodeTextSig *ui.Signal[string]
	qrEncodeTextSig *ui.Signal[string]
	qrFgColorSig    *ui.Signal[string]
	qrSizeSig       *ui.Signal[float64]
	qrStateSig      *ui.Signal[uint64]

	// Image signals
	imgTabSig              *ui.Signal[int]
	imgWidthSig            *ui.Signal[float64]
	imgHeightSig           *ui.Signal[float64]
	imgPercentSig          *ui.Signal[float64]
	imgCropXSig            *ui.Signal[float64]
	imgCropYSig            *ui.Signal[float64]
	imgCropWSig            *ui.Signal[float64]
	imgCropHSig            *ui.Signal[float64]
	imgJpgQualitySig       *ui.Signal[float64]
	imgWebpQualitySig      *ui.Signal[float64]
	imgWebpLosslessSig     *ui.Signal[bool]
	imgGifNumColorsSig     *ui.Signal[float64]
	imgGifDrawOnBeforeSig  *ui.Signal[bool]
	imgAvifQualitySig      *ui.Signal[float64]
	imgAvifQualityAlphaSig *ui.Signal[float64]
	imgAvifSpeedSig        *ui.Signal[float64]
	imgHeicQualitySig      *ui.Signal[float64]
	imgHeicLosslessSig     *ui.Signal[bool]
	imgJxlQualitySig       *ui.Signal[float64]
	imgJxlLosslessSig      *ui.Signal[bool]
	folderKeepTreeSig      *ui.Signal[bool]
	folderRecursiveSig     *ui.Signal[bool]
	folderSkipSameSig      *ui.Signal[bool]
	folderConfirmModalSig  *ui.Signal[bool]
	imgCropModalOpenSig    *ui.Signal[bool]
	imgCropTempXSig        *ui.Signal[float64]
	imgCropTempYSig        *ui.Signal[float64]
	imgCropTempWSig        *ui.Signal[float64]
	imgCropTempHSig        *ui.Signal[float64]
	imgStateSig            *ui.Signal[uint64]
	imgCropDragSig         *ui.Signal[uint64]

	// Dedup signals
	dedupSelectedProfileSig     *ui.Signal[string]
	dedupTargetDirSig           *ui.Signal[string]
	dedupWebdavRootSig          *ui.Signal[string]
	dedupSelectedModeSig        *ui.Signal[int]
	dedupSelectedDistSig        *ui.Signal[int]
	dedupRecursiveSig           *ui.Signal[bool]
	dedupReadOnlySig            *ui.Signal[bool]
	dedupShowConfigModalSig     *ui.Signal[bool]
	dedupEditNameSig            *ui.Signal[string]
	dedupEditWebdavURLSig       *ui.Signal[string]
	dedupEditWebdavUserSig      *ui.Signal[string]
	dedupEditWebdavPassSig      *ui.Signal[string]
	dedupEditWebdavPassVisSig   *ui.Signal[bool]
	dedupEditWebdavRootSig      *ui.Signal[string]
	dedupShowConfirmModalSig    *ui.Signal[bool]
	dedupConfirmTrashOnlySig    *ui.Signal[bool]
	dedupShowCacheClearModalSig *ui.Signal[bool]
	dedupStateSig               *ui.Signal[uint64]
	dedupGroupsSig              *ui.Signal[uint64]
}

func defaultUserPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	desk := filepath.Join(home, "Desktop")
	if f, err := os.Stat(desk); err == nil && f.IsDir() {
		return desk
	}
	return home
}

func setIfChanged[T comparable](sig *ui.Signal[T], v T) {
	if sig != nil && sig.Peek() != v {
		sig.Set(v)
	}
}

func bumpSig(sig *ui.Signal[uint64]) {
	if sig != nil {
		sig.Update(func(v uint64) uint64 { return v + 1 })
	}
}

func NewApp() *App {
	app := &App{
		currentPage:     PageText,
		themeMode:       parseThemeMode(storage.LoadThemeMode()),
		cryptoSrv:       services.NewCryptoService(),
		dedupEngine:     dedup.NewEngine(),
		dedupEditingIdx: -1,
		mountManager:    mount.NewManager(mount.DefaultProfileStore(), ""),
		mountUI:         newMountUIState(),
	}
	app.mountManager.SetOnChange(func() {
		app.updateSignals(func() {}, app.mountUI.stateSig)
	})
	app.mountManager.SetOnLogChange(func(profileID string) {
		if app.mountUI.logModalOpen.Load() {
			app.updateSignals(func() {
				if profileID == app.mountUI.logProfileID {
					app.syncMountLogText()
					bumpSig(app.mountUI.logSig)
				}
			})
		}
	})

	app.initSignals()
	app.resetTextState()
	app.resetFileState()
	app.resetConversionState()
	app.resetQRDecodeState()
	app.resetQREncodeState()
	app.resetImageFineState()
	app.resetImageFolderState()
	app.resetDedupSession()
	app.syncSignals()

	return app
}

func (a *App) initSignals() {
	a.pageSig = ui.NewSignal(a.currentPage)
	a.themeModeSig = ui.NewSignal(a.themeMode)
	a.isDarkSig = ui.NewSignal(a.isDark)
	a.toastSig = ui.NewSignal[uint64](0)

	a.textInSig = ui.NewSignal("")
	a.textOutSig = ui.NewSignal("")
	a.textOptSig = ui.NewSignal("opensslAesEnc")
	a.textSecretKeySig = ui.NewSignal("")
	a.textSecretVisSig = ui.NewSignal(false)
	a.textCheckHmacSig = ui.NewSignal(false)

	a.filePathSig = ui.NewSignal("")
	a.fileOptSig = ui.NewSignal("encrypt")
	a.fileSecretKeySig = ui.NewSignal("")
	a.fileSecretVisSig = ui.NewSignal(false)
	a.fileOutTextSig = ui.NewSignal("")
	a.fileProgressSig = ui.NewSignal[int64](0)
	a.fileShowProgressSig = ui.NewSignal(false)
	a.fileIsProcessingSig = ui.NewSignal(false)
	a.fileConfirmModalSig = ui.NewSignal(false)

	a.convInTextSig = ui.NewSignal("255")
	a.convInBaseSig = ui.NewSignal(10)
	a.convOutBaseSig = ui.NewSignal(16)
	a.convInSelectSig = ui.NewSignal("10 进制")
	a.convOutSelectSig = ui.NewSignal("16 进制")
	a.convOutTextSig = ui.NewSignal("FF")
	a.convHasErrorSig = ui.NewSignal(false)

	a.qrTabSig = ui.NewSignal(0)
	a.qrDecodeTextSig = ui.NewSignal("")
	a.qrEncodeTextSig = ui.NewSignal("")
	a.qrFgColorSig = ui.NewSignal("#000000")
	a.qrSizeSig = ui.NewSignal[float64](256)
	a.qrStateSig = ui.NewSignal[uint64](0)

	a.imgTabSig = ui.NewSignal(0)
	a.imgWidthSig = ui.NewSignal[float64](0)
	a.imgHeightSig = ui.NewSignal[float64](0)
	a.imgPercentSig = ui.NewSignal[float64](100)
	a.imgCropXSig = ui.NewSignal[float64](0)
	a.imgCropYSig = ui.NewSignal[float64](0)
	a.imgCropWSig = ui.NewSignal[float64](0)
	a.imgCropHSig = ui.NewSignal[float64](0)
	a.imgJpgQualitySig = ui.NewSignal[float64](95)
	a.imgWebpQualitySig = ui.NewSignal[float64](90)
	a.imgWebpLosslessSig = ui.NewSignal(false)
	a.imgGifNumColorsSig = ui.NewSignal[float64](256)
	a.imgGifDrawOnBeforeSig = ui.NewSignal(false)
	a.imgAvifQualitySig = ui.NewSignal[float64](60)
	a.imgAvifQualityAlphaSig = ui.NewSignal[float64](60)
	a.imgAvifSpeedSig = ui.NewSignal[float64](10)
	a.imgHeicQualitySig = ui.NewSignal[float64](60)
	a.imgHeicLosslessSig = ui.NewSignal(false)
	a.imgJxlQualitySig = ui.NewSignal[float64](90)
	a.imgJxlLosslessSig = ui.NewSignal(false)
	a.folderKeepTreeSig = ui.NewSignal(true)
	a.folderRecursiveSig = ui.NewSignal(true)
	a.folderSkipSameSig = ui.NewSignal(true)
	a.folderConfirmModalSig = ui.NewSignal(false)
	a.imgCropModalOpenSig = ui.NewSignal(false)
	a.imgCropTempXSig = ui.NewSignal[float64](0)
	a.imgCropTempYSig = ui.NewSignal[float64](0)
	a.imgCropTempWSig = ui.NewSignal[float64](0)
	a.imgCropTempHSig = ui.NewSignal[float64](0)
	a.imgStateSig = ui.NewSignal[uint64](0)
	a.imgCropDragSig = ui.NewSignal[uint64](0)

	a.dedupSelectedProfileSig = ui.NewSignal("")
	a.dedupTargetDirSig = ui.NewSignal("")
	a.dedupWebdavRootSig = ui.NewSignal("")
	a.dedupSelectedModeSig = ui.NewSignal(0)
	a.dedupSelectedDistSig = ui.NewSignal(1)
	a.dedupRecursiveSig = ui.NewSignal(true)
	a.dedupReadOnlySig = ui.NewSignal(false)
	a.dedupShowConfigModalSig = ui.NewSignal(false)
	a.dedupEditNameSig = ui.NewSignal("")
	a.dedupEditWebdavURLSig = ui.NewSignal("")
	a.dedupEditWebdavUserSig = ui.NewSignal("")
	a.dedupEditWebdavPassSig = ui.NewSignal("")
	a.dedupEditWebdavPassVisSig = ui.NewSignal(false)
	a.dedupEditWebdavRootSig = ui.NewSignal("")
	a.dedupShowConfirmModalSig = ui.NewSignal(false)
	a.dedupConfirmTrashOnlySig = ui.NewSignal(true)
	a.dedupShowCacheClearModalSig = ui.NewSignal(false)
	a.dedupStateSig = ui.NewSignal[uint64](0)
	a.dedupGroupsSig = ui.NewSignal[uint64](0)
}

// syncSignals pushes all App struct fields into their reactive signals.
// It only writes signals whose value actually changed.
func (a *App) syncSignals() {
	setIfChanged(a.pageSig, a.currentPage)
	setIfChanged(a.themeModeSig, a.themeMode)
	setIfChanged(a.isDarkSig, a.isDark)

	setIfChanged(a.textInSig, a.textIn)
	setIfChanged(a.textOutSig, a.textOut)
	setIfChanged(a.textOptSig, a.textOpt)
	setIfChanged(a.textSecretKeySig, a.textSecretKey)
	setIfChanged(a.textSecretVisSig, a.textSecretVisible)
	setIfChanged(a.textCheckHmacSig, a.textCheckHmac)

	setIfChanged(a.filePathSig, a.filePath)
	setIfChanged(a.fileOptSig, a.fileOpt)
	setIfChanged(a.fileSecretKeySig, a.fileSecretKey)
	setIfChanged(a.fileSecretVisSig, a.fileSecretVisible)
	setIfChanged(a.fileOutTextSig, a.fileOutText)
	setIfChanged(a.fileProgressSig, a.fileProgress)
	setIfChanged(a.fileShowProgressSig, a.fileShowProgress)
	setIfChanged(a.fileIsProcessingSig, a.fileIsProcessing)
	setIfChanged(a.fileConfirmModalSig, a.fileConfirmModal)

	setIfChanged(a.convInTextSig, a.convInText)
	setIfChanged(a.convInBaseSig, a.convInBase)
	setIfChanged(a.convOutBaseSig, a.convOutBase)
	setIfChanged(a.convInSelectSig, a.convInSelectStr)
	setIfChanged(a.convOutSelectSig, a.convOutSelectStr)
	setIfChanged(a.convOutTextSig, a.convOutText)
	setIfChanged(a.convHasErrorSig, a.convHasError)

	setIfChanged(a.qrTabSig, a.qrTab)
	setIfChanged(a.qrDecodeTextSig, a.qrDecodeText)
	setIfChanged(a.qrEncodeTextSig, a.qrEncodeText)
	setIfChanged(a.qrFgColorSig, a.qrFgColor)
	setIfChanged(a.qrSizeSig, a.qrSize)

	setIfChanged(a.imgTabSig, a.imgTab)
	setIfChanged(a.imgWidthSig, float64(a.imgOpts.Width))
	setIfChanged(a.imgHeightSig, float64(a.imgOpts.Height))
	setIfChanged(a.imgPercentSig, float64(a.imgOpts.Percent))
	setIfChanged(a.imgCropXSig, float64(a.imgOpts.CropX))
	setIfChanged(a.imgCropYSig, float64(a.imgOpts.CropY))
	setIfChanged(a.imgCropWSig, float64(a.imgOpts.CropWidth))
	setIfChanged(a.imgCropHSig, float64(a.imgOpts.CropHeight))
	setIfChanged(a.imgJpgQualitySig, float64(a.imgOpts.JpgQuality))
	setIfChanged(a.imgWebpQualitySig, float64(a.imgOpts.WebpQuality))
	setIfChanged(a.imgWebpLosslessSig, a.imgOpts.WebpLossless)
	setIfChanged(a.imgGifNumColorsSig, float64(a.imgOpts.GifNumColors))
	setIfChanged(a.imgGifDrawOnBeforeSig, a.imgOpts.GifDrawOnBefore)
	setIfChanged(a.imgAvifQualitySig, float64(a.imgOpts.AvifQuality))
	setIfChanged(a.imgAvifQualityAlphaSig, float64(a.imgOpts.AvifQualityAlpha))
	setIfChanged(a.imgAvifSpeedSig, float64(a.imgOpts.AvifSpeed))
	setIfChanged(a.imgHeicQualitySig, float64(a.imgOpts.HeicQuality))
	setIfChanged(a.imgHeicLosslessSig, a.imgOpts.HeicLossless)
	setIfChanged(a.imgJxlQualitySig, float64(a.imgOpts.JxlQuality))
	setIfChanged(a.imgJxlLosslessSig, a.imgOpts.JxlLossless)
	setIfChanged(a.folderKeepTreeSig, a.folderKeepTree)
	setIfChanged(a.folderRecursiveSig, a.folderRecursive)
	setIfChanged(a.folderSkipSameSig, a.folderSkipSame)
	setIfChanged(a.folderConfirmModalSig, a.folderConfirmModal)
	setIfChanged(a.imgCropModalOpenSig, a.imgCropModalOpen)
	setIfChanged(a.imgCropTempXSig, float64(a.imgCropTempX))
	setIfChanged(a.imgCropTempYSig, float64(a.imgCropTempY))
	setIfChanged(a.imgCropTempWSig, float64(a.imgCropTempW))
	setIfChanged(a.imgCropTempHSig, float64(a.imgCropTempH))

	if names := a.dedupProfileNames(); len(names) > 0 {
		idx := a.dedupActiveProfileIdx
		if idx < 0 || idx >= len(names) {
			idx = 0
		}
		setIfChanged(a.dedupSelectedProfileSig, names[idx])
	}
	setIfChanged(a.dedupTargetDirSig, a.dedupScanOpts.TargetDir)
	if a.dedupProfiles != nil && a.dedupActiveProfileIdx >= 0 && a.dedupActiveProfileIdx < len(a.dedupProfiles.Profiles) {
		setIfChanged(a.dedupWebdavRootSig, a.dedupProfiles.Profiles[a.dedupActiveProfileIdx].WebDAV.RootPath)
	}
	setIfChanged(a.dedupSelectedModeSig, a.dedupSelectedModeIdx)
	setIfChanged(a.dedupSelectedDistSig, a.dedupSelectedDistanceIdx)
	setIfChanged(a.dedupRecursiveSig, a.dedupScanOpts.Recursive)
	setIfChanged(a.dedupReadOnlySig, a.dedupScanOpts.ReadOnly)
	setIfChanged(a.dedupShowConfigModalSig, a.dedupShowConfigModal)
	setIfChanged(a.dedupEditNameSig, a.dedupEditName)
	setIfChanged(a.dedupEditWebdavURLSig, a.dedupEditWebdavURL)
	setIfChanged(a.dedupEditWebdavUserSig, a.dedupEditWebdavUser)
	setIfChanged(a.dedupEditWebdavPassSig, a.dedupEditWebdavPass)
	setIfChanged(a.dedupEditWebdavPassVisSig, a.dedupEditWebdavPassVis)
	setIfChanged(a.dedupEditWebdavRootSig, a.dedupEditWebdavRoot)
	setIfChanged(a.dedupShowConfirmModalSig, a.dedupShowConfirmModal)
	setIfChanged(a.dedupConfirmTrashOnlySig, a.dedupConfirmTrashOnly)
	setIfChanged(a.dedupShowCacheClearModalSig, a.dedupShowCacheClearModal)
}

func (a *App) setCurrentPage(page int) {
	a.currentPage = page
	setIfChanged(a.pageSig, page)
}

func (a *App) resetTextState() {
	a.textIn = ""
	a.textOut = ""
	a.textOpt = "opensslAesEnc"
	a.textSecretKey = ""
	a.textSecretVisible = false
	a.textCheckHmac = false
	a.syncSignals()
}

func (a *App) resetFileState() {
	if a.fileIsProcessing {
		return
	}
	a.filePath = ""
	a.fileOpt = "encrypt"
	a.fileSecretKey = ""
	a.fileSecretVisible = false
	a.fileOutText = ""
	a.fileProgress = 0
	a.fileShowProgress = false
	a.fileConfirmModal = false
	a.syncSignals()
}

func (a *App) resetConversionState() {
	a.convInText = "255"
	a.convInBase = 10
	a.convOutBase = 16
	a.convInSelectStr = "10 进制"
	a.convOutSelectStr = "16 进制"
	a.convOutText = "FF"
	a.convHasError = false
	a.syncSignals()
}

func (a *App) resetQRDecodeState() {
	if a.qrIsDecoding {
		return
	}
	a.qrDecodeGen.Add(1)
	a.qrDecodeFile = ""
	a.qrDecodeText = ""
	a.qrDecodeThumb = nil
	a.syncSignals()
	bumpSig(a.qrStateSig)
}

func (a *App) resetQREncodeState() {
	a.qrEncodeText = ""
	a.qrStyle = 0
	a.qrRecover = 1
	a.qrFormat = "png"
	a.qrFgColor = "#000000"
	a.qrSize = 256
	a.qrLogoPath = ""
	a.qrLogoThumb = nil
	a.qrSavePath = defaultUserPath()
	a.qrPreviewBitmap = nil
	a.qrLastSavedName = ""
	a.syncSignals()
	bumpSig(a.qrStateSig)
}

func (a *App) resetImageEncoderOpts() {
	def := services.DefaultImageOptions()
	def.Op = a.imgOpts.Op
	def.Width = a.imgOpts.Width
	def.Height = a.imgOpts.Height
	def.Percent = a.imgOpts.Percent
	def.CropX = a.imgOpts.CropX
	def.CropY = a.imgOpts.CropY
	def.CropWidth = a.imgOpts.CropWidth
	def.CropHeight = a.imgOpts.CropHeight
	def.OutPath = a.imgOpts.OutPath
	a.imgOpts = def
	a.syncSignals()
	bumpSig(a.imgStateSig)
}

func (a *App) resetImageFineState() {
	if a.imgIsProcessing {
		return
	}
	a.imgListGen.Add(1)
	a.imgFiles = nil
	a.imgInfos = nil
	a.imgThumbs = nil
	a.imgOpts = services.DefaultImageOptions()
	a.imgOutPath = defaultUserPath()
	a.imgProgress = 0
	a.imgDoneCount = 0
	a.imgShowProgress = false
	a.imgCurFile = ""
	a.resetCropSelection()
	a.syncSignals()
	bumpSig(a.imgStateSig)
}

func (a *App) resetImageFolderState() {
	if a.folderIsProcessing {
		return
	}
	a.folderSrcPath = ""
	a.folderOutPath = ""
	a.folderOutCustom = false
	a.folderReplaceOrig = false
	a.folderRecursive = true
	a.folderSkipSame = true
	a.folderKeepTree = true
	a.folderShowProgress = false
	a.folderProgress = 0
	a.folderDoneCount = 0
	a.folderTotalCount = 0
	a.folderCurFile = ""
	a.folderSuccessCount = 0
	a.folderCopiedCount = 0
	a.folderFailCount = 0
	a.folderSkippedCount = 0
	a.folderConfirmModal = false
	a.resetImageEncoderOpts()
	a.syncSignals()
	bumpSig(a.imgStateSig)
}

// resetDedupSession clears transient scan results and restores default scan
// parameters while keeping saved storage profiles, active target directory,
// and the local disk cache intact.
func (a *App) resetDedupSession() {
	if a.dedupIsScanning || a.dedupIsDeleting {
		return
	}
	targetDir := a.dedupScanOpts.TargetDir
	a.dedupScanOpts = dedup.DefaultScanOptions()
	a.dedupScanOpts.TargetDir = targetDir
	a.dedupScanCancel = nil
	a.dedupSelectedModeIdx = 0
	a.dedupSelectedDistanceIdx = 1 // 标准 8
	a.dedupProgress = dedup.ScanProgress{}
	a.dedupGroups = nil
	a.dedupVisibleGroupLimit = dedupGroupPageSize
	a.dedupScanStore = nil
	a.dedupScanProfileID = ""
	a.dedupScanReadOnly = false
	a.dedupSelectedDeleteBytes = 0
	a.dedupSelectedDeleteCount = 0
	a.dedupStatusMsg = ""
	a.dedupShowConfirmModal = false
	a.dedupConfirmTrashOnly = true
	a.resetDedupThumbCache()
	a.syncSignals()
	bumpSig(a.dedupStateSig)
	bumpSig(a.dedupGroupsSig)
}

// setFolderSrc sets source directory and defaults output to [src]_converted unless user customized it
func (a *App) setFolderSrc(src string) {
	a.folderSrcPath = src
	if !a.folderOutCustom || a.folderOutPath == "" {
		a.folderOutPath = src + "_converted"
		a.folderOutCustom = false
	}
	bumpSig(a.imgStateSig)
}

func (a *App) SetWindow(win *mygo.Window) {
	a.win = win
	if win != nil {
		mygo.Theme.SetSource(a.themeMode.mygoSource())
	}
}

func (a *App) update(fn func(), notify ...*ui.Signal[uint64]) {
	a.dispatchUpdate(fn, true, notify...)
}

// updateSignals runs fn on the UI thread and bumps only the specified signals,
// skipping full syncSignals() for high-frequency updates (such as thumbnail
// completions and scan progress) that do not modify synced input fields.
func (a *App) updateSignals(fn func(), notify ...*ui.Signal[uint64]) {
	a.dispatchUpdate(fn, false, notify...)
}

func (a *App) dispatchUpdate(fn func(), syncAll bool, notify ...*ui.Signal[uint64]) {
	if a.win == nil {
		// Headless / test mode has no UI event loop; MyGO's reactive graph is
		// single-threaded, so off-UI goroutines must only mutate App fields
		// under lock and must not touch ui.Signal instances directly.
		a.headlessMu.Lock()
		defer a.headlessMu.Unlock()
		a.stateMu.Lock()
		fn()
		a.stateMu.Unlock()
		return
	}
	a.win.Update(func() {
		fn()
		if syncAll {
			a.syncSignals()
		}
		for _, sig := range notify {
			bumpSig(sig)
		}
	})
}

func (a *App) flushToasts(c *ui.Context) {
	if c == nil {
		return
	}
	a.toastMu.Lock()
	queued := a.toastQueue
	a.toastQueue = nil
	a.toastMu.Unlock()
	for _, msg := range queued {
		c.Toast(msg)
	}
}

// Toast queues a notification message to be displayed in the UI. Safe from any goroutine.
func (a *App) Toast(msg string) {
	a.toastMu.Lock()
	a.toastQueue = append(a.toastQueue, msg)
	a.toastMu.Unlock()

	if a.win != nil {
		a.win.Update(func() {
			bumpSig(a.toastSig)
		})
	}
}

// GetQRDecodeResult safely reads QR decode state across goroutines.
func (a *App) GetQRDecodeResult() (text string, isDecoding bool) {
	a.stateMu.RLock()
	defer a.stateMu.RUnlock()
	return a.qrDecodeText, a.qrIsDecoding
}

// GetFolderBatchResult safely reads folder batch processing state across goroutines.
func (a *App) GetFolderBatchResult() (isProcessing bool, success, copied, fail, skipped int) {
	a.stateMu.RLock()
	defer a.stateMu.RUnlock()
	return a.folderIsProcessing, a.folderSuccessCount, a.folderCopiedCount, a.folderFailCount, a.folderSkippedCount
}

// View builds the entire native UI tree once and binds reactive updates via signals.
func (a *App) View() {
	c := ui.Current()
	a.uiCtx = c

	if a.win == nil {
		a.headlessMu.Lock()
		a.syncSignals()
		a.headlessMu.Unlock()
	}

	a.applyTheme(c)
	a.flushToasts(c)

	// Flush background toasts reactively whenever Toast() is called.
	ui.Watch(a.toastSig.Get, func(_, _ uint64) {
		a.flushToasts(c)
	})

	// Re-apply theme whenever themeModeSig changes (including from tests).
	ui.Watch(a.themeModeSig.Get, func(mode, _ ThemeMode) {
		a.themeMode = mode
		a.applyTheme(c)
	})

	// Track OS theme changes when in ThemeModeSystem.
	ui.Watch(func() bool { return c.Theme().Dark }, func(_, _ bool) {
		a.applyTheme(c)
	})

	// Keep mount log modal open flag in sync across button, ESC, and backdrop close.
	if a.mountUI != nil {
		ui.Watch(a.mountUI.showLogSig.Get, func(open, _ bool) {
			a.mountUI.logModalOpen.Store(open)
		})
	}

	ui.Row().
		Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch)).
		Children(func() {
			// 1. Sidebar Navigation
			a.sidebar()

			// 2. Main Content Area
			ui.Column().
				Style(s.Grow(1), s.MinWidth(0), s.Background(colCanvas)).
				Children(func() {
					// Scrollable page content with balanced whitespace
					ui.ScrollView().
						Style(s.Grow(1), s.Padding(20, 28, 28, 28)).
						Children(func() {
							ui.DynamicOn(a.pageSig.Get, func(page int) {
								switch page {
								case PageText:
									a.viewText()
								case PageFile:
									a.viewFile()
								case PageConversion:
									a.viewConversion()
								case PageImage:
									a.viewImage()
								case PageQRCode:
									a.viewQRCode()
								case PageDedup:
									a.viewDedup()
								case PageMount:
									a.viewMount()
								}
							})
						})
				})
		})
}
