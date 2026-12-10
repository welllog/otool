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
	"github.com/welllog/otool/internal/storage"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const (
	PageText = iota
	PageFile
	PageConversion
	PageImage
	PageQRCode
	PageDedup
)

type App struct {
	toastMu    sync.Mutex
	stateMu    sync.RWMutex
	win        *mygo.Window
	toastQueue []string

	// Active navigation page & theme mode
	currentPage int
	themeMode   ThemeMode
	isDark      bool
	systemDark  bool

	// Services
	cryptoSrv *services.CryptoService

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
	imgCropPreview    *ui.Bitmap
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
	dedupThumbMu                sync.Mutex
	dedupThumbPending           map[string]bool
	dedupThumbMissing           map[string]bool
	dedupThumbRequests          chan dedupThumbRequest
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

func NewApp() *App {
	app := &App{
		currentPage:     PageText,
		themeMode:       parseThemeMode(storage.LoadThemeMode()),
		cryptoSrv:       services.NewCryptoService(),
		dedupEngine:     dedup.NewEngine(),
		dedupEditingIdx: -1,
	}

	app.resetTextState()
	app.resetFileState()
	app.resetConversionState()
	app.resetQRDecodeState()
	app.resetQREncodeState()
	app.resetImageFineState()
	app.resetImageFolderState()
	app.resetDedupSession()

	return app
}

func (a *App) resetTextState() {
	a.textIn = ""
	a.textOut = ""
	a.textOpt = "opensslAesEnc"
	a.textSecretKey = ""
	a.textSecretVisible = false
	a.textCheckHmac = false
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
}

func (a *App) resetConversionState() {
	a.convInText = "255"
	a.convInBase = 10
	a.convOutBase = 16
	a.convInSelectStr = "10 进制"
	a.convOutSelectStr = "16 进制"
	a.convOutText = "FF"
	a.convHasError = false
}

func (a *App) resetQRDecodeState() {
	if a.qrIsDecoding {
		return
	}
	a.qrDecodeFile = ""
	a.qrDecodeText = ""
	a.qrDecodeThumb = nil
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
}

// setFolderSrc sets source directory and defaults output to [src]_converted unless user customized it
func (a *App) setFolderSrc(src string) {
	a.folderSrcPath = src
	if !a.folderOutCustom || a.folderOutPath == "" {
		a.folderOutPath = src + "_converted"
		a.folderOutCustom = false
	}
}

func (a *App) SetWindow(win *mygo.Window) {
	a.win = win
	if win != nil {
		mygo.Theme.SetSource(a.themeMode.mygoSource())
	}
}

func (a *App) update(fn func()) {
	if a.win != nil {
		a.win.Update(fn)
	} else {
		a.stateMu.Lock()
		defer a.stateMu.Unlock()
		fn()
	}
}

// Toast queues a notification message to be displayed in the UI. Safe from any goroutine.
func (a *App) Toast(msg string) {
	a.toastMu.Lock()
	a.toastQueue = append(a.toastQueue, msg)
	a.toastMu.Unlock()

	if a.win != nil {
		a.win.Invalidate()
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

// View builds the entire native UI tree.
func (a *App) View(c *ui.Context) {
	// Headless tests call View directly on a test goroutine while background
	// workers use App.update. Serialize that test-only path with the same lock
	// used by update when no native window exists.
	if a.win == nil && a.currentPage == PageDedup {
		a.stateMu.Lock()
		defer a.stateMu.Unlock()
	}

	a.applyTheme(c)

	// Flush queued toasts from background tasks
	a.toastMu.Lock()
	for len(a.toastQueue) > 0 {
		msg := a.toastQueue[0]
		a.toastQueue = a.toastQueue[1:]
		c.Toast(msg)
	}
	a.toastMu.Unlock()

	ui.Row(c).
		Fill().
		AlignItems(ui.Stretch).
		Children(func() {
			// 1. Sidebar Navigation
			a.sidebar(c)

			// 2. Main Content Area (re-read palette after sidebar so a theme click applies on the same frame)
			ui.Column(c).
				Grow(1).
				MinWidth(0).
				Background(a.palette(c).Canvas).
				Children(func() {
					// Scrollable page content with balanced whitespace
					ui.Scroll(c).
						Grow(1).
						Padding(20, 28, 28).
						Children(func() {
							switch a.currentPage {
							case PageText:
								a.viewText(c)
							case PageFile:
								a.viewFile(c)
							case PageConversion:
								a.viewConversion(c)
							case PageImage:
								a.viewImage(c)
							case PageQRCode:
								a.viewQRCode(c)
							case PageDedup:
								a.viewDedup(c)
							}
						})
				})
		})
}
