package services

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/gif"
	"image/png"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	webp "github.com/SeriousBug/webp-go-pure/std"
	"github.com/disintegration/gift"
	"github.com/disintegration/imaging"
	"github.com/gabriel-vasile/mimetype"
	"github.com/gen2brain/avif"
	gav1davif "github.com/gen2brain/gav1d/avif"
	"github.com/gen2brain/h265/heic"
	"github.com/gen2brain/jxl"
	icnsv4 "github.com/jackmordaunt/icns/v4"
	icov4 "github.com/jackmordaunt/icns/v4/ico"
	"github.com/welllog/golib/randz"
	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/tiff"
)

const (
	OpOriginal    = 0 // 保持原尺寸
	OpFixedWidth  = 1 // 固定宽度
	OpMaxWidth    = 2 // 最大宽度
	OpFixedWH     = 3 // 固定宽高
	OpMaxWH       = 4 // 最大宽高
	OpFixedHeight = 5 // 固定高度
	OpMaxHeight   = 6 // 最大高度
	OpPercentage  = 7 // 百分比
	OpCustomCrop  = 8 // 自定义裁剪
)

type ImageInfo struct {
	Name         string
	Path         string
	Format       string
	Width        int
	Height       int
	Size         string
	SizeBytes    int64
	Frames       int
	Thumbnail    image.Image
	NoSuffixName string
}

type ImageOptions struct {
	Op               int
	Encoder          string
	OutPath          string
	Width            int
	Height           int
	Percent          int
	JpgQuality       int
	PngCompression   int
	GifNumColors     int
	GifDropRate      int
	GifDrawOnBefore  bool
	WebpLossless     bool
	WebpQuality      int
	AvifQuality      int
	AvifQualityAlpha int
	AvifSpeed        int
	AvifEncoder      string
	HeicQuality      int
	HeicLossless     bool
	JxlQuality       int
	JxlLossless      bool
	CropX            int
	CropY            int
	CropWidth        int
	CropHeight       int
}

func DefaultImageOptions() ImageOptions {
	return ImageOptions{
		Op:               OpOriginal,
		Encoder:          "png",
		Percent:          100,
		JpgQuality:       95,
		PngCompression:   0,
		GifNumColors:     256,
		GifDropRate:      0,
		GifDrawOnBefore:  false,
		WebpLossless:     false,
		WebpQuality:      90,
		AvifQuality:      60,
		AvifQualityAlpha: 60,
		AvifSpeed:        10,
		AvifEncoder:      "auto",
		HeicQuality:      60,
		HeicLossless:     false,
		JxlQuality:       90,
		JxlLossless:      false,
	}
}

type FolderBatchOptions struct {
	SrcDir          string
	OutDir          string
	ReplaceOriginal bool
	Recursive       bool
	SkipSameFormat  bool
	KeepDirTree     bool
	ImageOpts       ImageOptions
}

type FolderBatchResult struct {
	TotalFiles   int
	SuccessFiles int
	FailedFiles  int
	SkippedFiles int
	CopiedFiles  int
}

func DefaultFolderBatchOptions() FolderBatchOptions {
	return FolderBatchOptions{
		ReplaceOriginal: false,
		Recursive:       true,
		SkipSameFormat:  true,
		KeepDirTree:     true,
		ImageOpts:       DefaultImageOptions(),
	}
}

// decodeStaticImage decodes one still image from f, which must be positioned
// at the start of the data. Formats registered with image.RegisterFormat
// (including HEIC, JXL, ICO and ICNS via their package init) are handled by the
// generic imaging path, while HEIC and AVIF get dedicated branches: HEIC needs
// irot/imir auto-rotation applied explicitly, AVIF prefers the gav1d decoder.
func decodeStaticImage(f *os.File, mime string) (image.Image, error) {
	if strings.HasPrefix(mime, "image/hei") { // image/heic, image/heif and their -sequence variants
		img, err := heic.Decode(f, heic.Options{AutoRotate: true})
		if err == nil {
			return img, nil
		}
		if _, serr := f.Seek(0, io.SeekStart); serr != nil {
			return nil, err
		}
		if img, derr := imaging.Decode(f, imaging.AutoOrientation(true)); derr == nil {
			return img, nil
		}
		return nil, err
	}
	if mime == "image/avif" {
		img, err := gav1davif.Decode(f)
		if err == nil {
			return img, nil
		}
		if _, serr := f.Seek(0, io.SeekStart); serr != nil {
			return nil, err
		}
		return imaging.Decode(f, imaging.AutoOrientation(true))
	}
	return imaging.Decode(f, imaging.AutoOrientation(true))
}

// DecodeImageInfo decodes an image file and returns its metadata and a thumbnail image.
func DecodeImageInfo(pathName string) (*ImageInfo, error) {
	info, err := os.Stat(pathName)
	if err != nil {
		return nil, err
	}

	f, err := os.Open(pathName)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	mTyp, err := mimetype.DetectReader(f)
	if err != nil {
		return nil, err
	}
	_, _ = f.Seek(0, io.SeekStart)

	frames := 1
	var img image.Image
	if mTyp.String() == "image/gif" {
		gifImg, err := gif.DecodeAll(f)
		if err != nil {
			return nil, err
		}
		if len(gifImg.Image) == 0 {
			return nil, errors.New("无效的 GIF 文件: 帧数为 0")
		}
		img = gifImg.Image[0]
		frames = len(gifImg.Image)
	} else {
		img, err = decodeStaticImage(f, mTyp.String())
	}
	if err != nil {
		return nil, err
	}

	w := img.Bounds().Dx()
	h := img.Bounds().Dy()

	// Create thumbnail (max 300x200)
	var thumb image.Image = img
	if w > 300 || h > 200 {
		thumb = imaging.Fit(img, 300, 200, imaging.MitchellNetravali)
	}

	ext := filepath.Ext(pathName)
	noSuffix := filepath.Base(pathName)
	if len(ext) > 0 {
		noSuffix = strings.TrimSuffix(noSuffix, ext)
	}

	return &ImageInfo{
		Name:         filepath.Base(pathName),
		Path:         pathName,
		Format:       strings.ToUpper(strings.TrimPrefix(mTyp.Extension(), ".")),
		Width:        w,
		Height:       h,
		Size:         FormatFileSize(info.Size()),
		SizeBytes:    info.Size(),
		Frames:       frames,
		Thumbnail:    thumb,
		NoSuffixName: noSuffix,
	}, nil
}

// TransformImage transforms a single image file according to ImageOptions and saves it to OutPath.
func TransformImage(srcPath string, opts ImageOptions) (string, error) {
	if opts.OutPath == "" {
		return "", errors.New("未指定输出路径")
	}

	f, err := os.Open(srcPath)
	if err != nil {
		return "", fmt.Errorf("打开图片失败: %w", err)
	}
	defer f.Close()

	mTyp, err := mimetype.DetectReader(f)
	if err != nil {
		return "", fmt.Errorf("检测格式失败: %w", err)
	}
	_, _ = f.Seek(0, io.SeekStart)

	outputName := OutImageName(srcPath, opts)
	of, err := os.Create(outputName)
	if err != nil {
		return "", fmt.Errorf("创建输出文件失败: %w", err)
	}
	closed := false
	defer func() {
		if !closed {
			_ = of.Close()
		}
	}()

	// Special handling for animated GIF when target is GIF
	if mTyp.String() == "image/gif" && strings.ToLower(opts.Encoder) == "gif" {
		gifImg, err := gif.DecodeAll(f)
		if err == nil && len(gifImg.Image) > 1 {
			gifImg = cropGif(gifImg, &opts)
			if err := gif.EncodeAll(of, gifImg); err != nil {
				_ = of.Close()
				closed = true
				_ = os.Remove(outputName)
				return "", fmt.Errorf("编码 GIF 失败: %w", err)
			}
			closed = true
			if err := of.Close(); err != nil {
				_ = os.Remove(outputName)
				return "", fmt.Errorf("保存 GIF 文件失败: %w", err)
			}
			return outputName, nil
		}
		_, _ = f.Seek(0, io.SeekStart)
	}

	var img image.Image
	img, err = decodeStaticImage(f, mTyp.String())
	if err != nil {
		_ = of.Close()
		closed = true
		_ = os.Remove(outputName)
		return "", fmt.Errorf("解码图片失败: %w", err)
	}
	_ = f.Close()

	// Apply Crop / Resize
	img = applyCrop(img, &opts)

	// Save with specific encoder
	if err := encodeImage(of, img, &opts); err != nil {
		_ = of.Close()
		closed = true
		_ = os.Remove(outputName)
		return "", fmt.Errorf("编码文件失败: %w", err)
	}

	closed = true
	if err := of.Close(); err != nil {
		_ = os.Remove(outputName)
		return "", fmt.Errorf("保存输出文件失败: %w", err)
	}

	return outputName, nil
}

// BatchTransform processes a list of image paths concurrently and reports progress.
func BatchTransform(
	paths []string,
	opts ImageOptions,
	onProgress func(done int, total int, current string),
) (successCount int, failCount int) {
	total := len(paths)
	if total == 0 {
		return 0, 0
	}

	sem := make(chan struct{}, 4) // Max 4 concurrent workers
	var mu sync.Mutex
	var wg sync.WaitGroup
	done := 0

	wg.Add(total)
	for _, p := range paths {
		sem <- struct{}{}
		go func(pathName string) {
			defer wg.Done()
			defer func() { <-sem }()

			_, err := TransformImage(pathName, opts)

			mu.Lock()
			done++
			curDone := done
			if err != nil {
				failCount++
			} else {
				successCount++
			}
			mu.Unlock()

			if onProgress != nil {
				onProgress(curDone, total, filepath.Base(pathName))
			}
		}(p)
	}

	// Wait for all workers to finish cleanly
	wg.Wait()
	return successCount, failCount
}

var supportedImageExtensions = map[string]bool{
	".jpg":  true,
	".jpeg": true,
	".png":  true,
	".gif":  true,
	".webp": true,
	".bmp":  true,
	".tiff": true,
	".tif":  true,
	".avif": true,
	".heic": true,
	".heif": true,
	".jxl":  true,
	".ico":  true,
	".icns": true,
}

func IsSupportedImageExt(ext string) bool {
	return supportedImageExtensions[strings.ToLower(ext)]
}

// ScanImageFiles returns all supported image file paths in srcDir.
func ScanImageFiles(srcDir string, recursive bool) ([]string, error) {
	srcDir = filepath.Clean(srcDir)
	fi, err := os.Stat(srcDir)
	if err != nil {
		return nil, err
	}
	if !fi.IsDir() {
		return nil, fmt.Errorf("%s 不是有效的目录", srcDir)
	}

	var files []string
	err = filepath.WalkDir(srcDir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil // Skip items with permission errors
		}
		if d.IsDir() {
			if !recursive && path != srcDir {
				return fs.SkipDir
			}
			return nil
		}
		if IsSupportedImageExt(filepath.Ext(d.Name())) {
			files = append(files, path)
		}
		return nil
	})
	return files, err
}

// ConvertImageTo converts an image from srcPath directly to destPath using opts.
func ConvertImageTo(srcPath, destPath string, opts ImageOptions) error {
	destDir := filepath.Dir(destPath)
	if err := os.MkdirAll(destDir, 0755); err != nil {
		return fmt.Errorf("创建目标目录失败: %w", err)
	}

	f, err := os.Open(srcPath)
	if err != nil {
		return fmt.Errorf("打开图片失败: %w", err)
	}
	defer f.Close()

	mTyp, err := mimetype.DetectReader(f)
	if err != nil {
		return fmt.Errorf("检测格式失败: %w", err)
	}
	_, _ = f.Seek(0, io.SeekStart)

	of, err := os.CreateTemp(destDir, ".otool_tmp_*")
	if err != nil {
		return fmt.Errorf("创建临时输出文件失败: %w", err)
	}
	tmpPath := of.Name()
	committed := false
	defer func() {
		if !committed {
			_ = of.Close()
			_ = os.Remove(tmpPath)
		}
	}()

	finalize := func() error {
		if err := of.Sync(); err != nil {
			return fmt.Errorf("刷新输出文件失败: %w", err)
		}
		if err := of.Chmod(0644); err != nil {
			return fmt.Errorf("设置文件权限失败: %w", err)
		}
		if err := of.Close(); err != nil {
			return fmt.Errorf("关闭输出文件失败: %w", err)
		}
		if err := os.Rename(tmpPath, destPath); err != nil {
			return fmt.Errorf("写入目标文件失败: %w", err)
		}
		committed = true
		return nil
	}

	// Special handling for animated GIF when target is GIF
	if mTyp.String() == "image/gif" && strings.ToLower(opts.Encoder) == "gif" {
		gifImg, err := gif.DecodeAll(f)
		if err == nil && len(gifImg.Image) > 1 {
			gifImg = cropGif(gifImg, &opts)
			if err := gif.EncodeAll(of, gifImg); err != nil {
				return fmt.Errorf("编码 GIF 失败: %w", err)
			}
			_ = f.Close()
			return finalize()
		}
		_, _ = f.Seek(0, io.SeekStart)
	}

	var img image.Image
	img, err = decodeStaticImage(f, mTyp.String())
	if err != nil {
		return fmt.Errorf("解码图片失败: %w", err)
	}
	_ = f.Close()

	// Apply Crop / Resize
	img = applyCrop(img, &opts)

	// Save with specific encoder
	if err := encodeImage(of, img, &opts); err != nil {
		return fmt.Errorf("编码文件失败: %w", err)
	}

	return finalize()
}

func normalizeExt(enc string) string {
	switch strings.ToLower(enc) {
	case "jpeg":
		return ".jpg"
	case "tif":
		return ".tiff"
	default:
		return "." + strings.ToLower(enc)
	}
}

func copyFile(src, dest string) error {
	if filepath.Clean(src) == filepath.Clean(dest) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
		return err
	}
	sf, err := os.Open(src)
	if err != nil {
		return err
	}
	defer sf.Close()

	df, err := os.Create(dest)
	if err != nil {
		return err
	}
	defer df.Close()

	if _, err := io.Copy(df, sf); err != nil {
		return err
	}
	return df.Sync()
}

// BatchConvertFolder converts all supported images in srcDir per FolderBatchOptions.
func BatchConvertFolder(
	opts FolderBatchOptions,
	onProgress func(done, total int, current string),
) (FolderBatchResult, error) {
	var res FolderBatchResult
	files, err := ScanImageFiles(opts.SrcDir, opts.Recursive)
	if err != nil {
		return res, err
	}
	res.TotalFiles = len(files)
	if res.TotalFiles == 0 {
		return res, nil
	}

	// 文件夹批量格式转换必须保留原图原始尺寸，不执行缩放或裁剪
	opts.ImageOpts.Op = OpOriginal
	opts.ImageOpts.Width = 0
	opts.ImageOpts.Height = 0
	opts.ImageOpts.CropWidth = 0
	opts.ImageOpts.CropHeight = 0
	opts.ImageOpts.Percent = 100

	targetExt := normalizeExt(opts.ImageOpts.Encoder)

	type taskItem struct {
		src     string
		dest    string
		isSkip  bool
		isCopy  bool
		delOrig bool
	}

	// Pre-reserve destinations to avoid silent overwrites when multiple source files
	// map to the same output path (e.g. photo.png + photo.jpg -> photo.jpg, or flat output).
	usedDest := make(map[string]string, len(files))
	if opts.ReplaceOriginal {
		for _, f := range files {
			cleanSrc := filepath.Clean(f)
			baseName := strings.TrimSuffix(filepath.Base(f), filepath.Ext(f))
			naturalDest := filepath.Clean(filepath.Join(filepath.Dir(f), baseName+targetExt))
			if strings.EqualFold(cleanSrc, naturalDest) {
				usedDest[strings.ToLower(cleanSrc)] = cleanSrc
			}
		}
	}

	var tasks []taskItem
	for _, f := range files {
		cleanSrc := filepath.Clean(f)
		srcExt := strings.ToLower(filepath.Ext(f))
		isSameFormat := (srcExt == targetExt) || (targetExt == ".jpg" && srcExt == ".jpeg") || (targetExt == ".tiff" && srcExt == ".tif")

		if opts.SkipSameFormat && isSameFormat && opts.ReplaceOriginal {
			// 替换模式下，同格式文件完全忽略，并保留其磁盘路径不被其他同名异后缀文件覆盖
			usedDest[strings.ToLower(cleanSrc)] = cleanSrc
			res.SkippedFiles++
			tasks = append(tasks, taskItem{src: f, isSkip: true})
			continue
		}

		baseName := strings.TrimSuffix(filepath.Base(f), filepath.Ext(f))
		var destPath string
		if opts.ReplaceOriginal {
			destPath = filepath.Join(filepath.Dir(f), baseName+targetExt)
		} else if opts.KeepDirTree {
			rel, _ := filepath.Rel(opts.SrcDir, f)
			relDir := filepath.Dir(rel)
			destPath = filepath.Join(opts.OutDir, relDir, baseName+targetExt)
		} else {
			destPath = filepath.Join(opts.OutDir, baseName+targetExt)
		}

		destPath = reserveUniqueDest(usedDest, destPath, cleanSrc)

		if opts.SkipSameFormat && isSameFormat {
			// 另存新目录模式下，免重新转码压缩，直接复制文件到新目录对应层级
			tasks = append(tasks, taskItem{src: f, dest: destPath, isCopy: true})
			continue
		}

		delOrig := opts.ReplaceOriginal && cleanSrc != filepath.Clean(destPath)
		tasks = append(tasks, taskItem{src: f, dest: destPath, isSkip: false, delOrig: delOrig})
	}

	sem := make(chan struct{}, 4)
	var mu sync.Mutex
	var wg sync.WaitGroup
	done := 0

	for _, item := range tasks {
		t := item
		if t.isSkip {
			mu.Lock()
			done++
			curDone := done
			mu.Unlock()
			if onProgress != nil {
				onProgress(curDone, res.TotalFiles, filepath.Base(t.src)+" (跳过)")
			}
			continue
		}

		sem <- struct{}{}
		wg.Add(1)
		go func(task taskItem) {
			defer wg.Done()
			defer func() { <-sem }()

			var taskErr error
			if task.isCopy {
				taskErr = copyFile(task.src, task.dest)
			} else {
				taskErr = ConvertImageTo(task.src, task.dest, opts.ImageOpts)
			}

			mu.Lock()
			done++
			curDone := done
			if taskErr != nil {
				res.FailedFiles++
			} else {
				res.SuccessFiles++
				if task.isCopy {
					res.CopiedFiles++
				}
				if task.delOrig && !isSamePhysicalFile(task.src, task.dest) {
					_ = os.Remove(task.src)
				}
			}
			mu.Unlock()

			if onProgress != nil {
				suffix := ""
				if task.isCopy {
					suffix = " (免压缩直通)"
				}
				onProgress(curDone, res.TotalFiles, filepath.Base(task.src)+suffix)
			}
		}(t)
	}

	wg.Wait()
	return res, nil
}

func isSamePhysicalFile(a, b string) bool {
	if filepath.Clean(a) == filepath.Clean(b) {
		return true
	}
	fiA, errA := os.Stat(a)
	fiB, errB := os.Stat(b)
	if errA != nil || errB != nil {
		return false
	}
	return os.SameFile(fiA, fiB)
}

func reserveUniqueDest(used map[string]string, destPath, srcPath string) string {
	clean := filepath.Clean(destPath)
	key := strings.ToLower(clean)
	if owner, exists := used[key]; !exists || owner == srcPath {
		used[key] = srcPath
		return clean
	}
	ext := filepath.Ext(clean)
	stem := strings.TrimSuffix(clean, ext)
	for i := 1; ; i++ {
		cand := fmt.Sprintf("%s_%d%s", stem, i, ext)
		ckey := strings.ToLower(cand)
		if _, exists := used[ckey]; !exists {
			used[ckey] = srcPath
			return cand
		}
	}
}

func OutImageName(name string, opts ImageOptions) string {
	base := filepath.Base(name)
	ext := filepath.Ext(base)
	if len(ext) > 0 {
		base = strings.TrimSuffix(base, ext)
	}
	return filepath.Join(opts.OutPath, fmt.Sprintf("%s_%s.%s", base, randz.String(4), opts.Encoder))
}

func FormatFileSize(size int64) string {
	const (
		kb = 1024
		mb = kb * 1024
		gb = mb * 1024
	)
	if size < kb {
		return strconv.FormatInt(size, 10) + " B"
	}
	if size < mb {
		return fmt.Sprintf("%.2f KB", float64(size)/float64(kb))
	}
	if size < gb {
		return fmt.Sprintf("%.2f MB", float64(size)/float64(mb))
	}
	return fmt.Sprintf("%.2f GB", float64(size)/float64(gb))
}

func customCropRect(b image.Rectangle, opts *ImageOptions) (image.Rectangle, bool) {
	if opts.CropWidth <= 0 || opts.CropHeight <= 0 {
		return image.Rectangle{}, false
	}
	x0 := max(b.Min.X, opts.CropX)
	y0 := max(b.Min.Y, opts.CropY)
	x1 := min(b.Max.X, opts.CropX+opts.CropWidth)
	y1 := min(b.Max.Y, opts.CropY+opts.CropHeight)
	if x1 <= x0 || y1 <= y0 {
		return image.Rectangle{}, false
	}
	return image.Rect(x0, y0, x1, y1), true
}

func applyCrop(img image.Image, opts *ImageOptions) image.Image {
	switch opts.Op {
	case OpOriginal:
		return img
	case OpFixedWH:
		if opts.Width <= 0 || opts.Height <= 0 {
			return img
		}
		return imaging.Fill(img, opts.Width, opts.Height, imaging.Center, imaging.Lanczos)
	case OpFixedWidth:
		if opts.Width <= 0 {
			return img
		}
		return imaging.Resize(img, opts.Width, 0, imaging.Lanczos)
	case OpFixedHeight:
		if opts.Height <= 0 {
			return img
		}
		return imaging.Resize(img, 0, opts.Height, imaging.Lanczos)
	case OpPercentage:
		if opts.Percent <= 0 {
			return img
		}
		w := math.Ceil(float64(img.Bounds().Dx()) * float64(opts.Percent) / 100)
		h := math.Ceil(float64(img.Bounds().Dy()) * float64(opts.Percent) / 100)
		return imaging.Fill(img, int(w), int(h), imaging.Center, imaging.Lanczos)
	case OpCustomCrop:
		rect, ok := customCropRect(img.Bounds(), opts)
		if !ok {
			return img
		}
		return imaging.Crop(img, rect)
	case OpMaxWidth:
		if opts.Width <= 0 || img.Bounds().Dx() <= opts.Width {
			return img
		}
		return imaging.Resize(img, opts.Width, 0, imaging.Lanczos)
	case OpMaxHeight:
		if opts.Height <= 0 || img.Bounds().Dy() <= opts.Height {
			return img
		}
		return imaging.Resize(img, 0, opts.Height, imaging.Lanczos)
	case OpMaxWH:
		if opts.Width <= 0 || opts.Height <= 0 || (img.Bounds().Dx() <= opts.Width && img.Bounds().Dy() <= opts.Height) {
			return img
		}
		return imaging.Fit(img, opts.Width, opts.Height, imaging.Lanczos)
	}
	return img
}

func cropGif(g *gif.GIF, opts *ImageOptions) *gif.GIF {
	if len(g.Image) == 0 {
		return g
	}
	c := &gif.GIF{
		Image:           make([]*image.Paletted, 0, len(g.Image)),
		Delay:           make([]int, 0, len(g.Delay)),
		Disposal:        make([]byte, 0, len(g.Disposal)),
		Config:          g.Config,
		BackgroundIndex: g.BackgroundIndex,
	}

	var filters []gift.Filter
	switch opts.Op {
	case OpOriginal:
	case OpFixedWH:
		if opts.Width > 0 && opts.Height > 0 {
			filters = append(filters, gift.ResizeToFill(opts.Width, opts.Height, gift.NearestNeighborResampling, gift.CenterAnchor))
		}
	case OpFixedWidth:
		if opts.Width > 0 {
			filters = append(filters, gift.Resize(opts.Width, 0, gift.NearestNeighborResampling))
		}
	case OpFixedHeight:
		if opts.Height > 0 {
			filters = append(filters, gift.Resize(0, opts.Height, gift.NearestNeighborResampling))
		}
	case OpPercentage:
		if opts.Percent > 0 {
			w := math.Ceil(float64(g.Config.Width) * float64(opts.Percent) / 100)
			h := math.Ceil(float64(g.Config.Height) * float64(opts.Percent) / 100)
			filters = append(filters, gift.ResizeToFill(int(w), int(h), gift.NearestNeighborResampling, gift.CenterAnchor))
		}
	case OpCustomCrop:
		if rect, ok := customCropRect(image.Rect(0, 0, g.Config.Width, g.Config.Height), opts); ok {
			filters = append(filters, gift.Crop(rect))
		}
	case OpMaxWidth:
		if opts.Width > 0 && g.Config.Width > opts.Width {
			filters = append(filters, gift.Resize(opts.Width, 0, gift.NearestNeighborResampling))
		}
	case OpMaxHeight:
		if opts.Height > 0 && g.Config.Height > opts.Height {
			filters = append(filters, gift.Resize(0, opts.Height, gift.NearestNeighborResampling))
		}
	case OpMaxWH:
		if opts.Width > 0 && opts.Height > 0 && (g.Config.Width > opts.Width || g.Config.Height > opts.Height) {
			filters = append(filters, gift.ResizeToFit(opts.Width, opts.Height, gift.NearestNeighborResampling))
		}
	}

	filter := gift.New(filters...)
	delay := 0
	firstFrame := g.Image[0]
	c.Config.Width = filter.Bounds(firstFrame.Bounds()).Dx()
	c.Config.Height = filter.Bounds(firstFrame.Bounds()).Dy()

	if opts.GifDrawOnBefore {
		tmp := image.NewNRGBA(firstFrame.Bounds())
		for i := range g.Image {
			gift.New().DrawAt(tmp, g.Image[i], g.Image[i].Bounds().Min, gift.OverOperator)
			dst := image.NewPaletted(filter.Bounds(tmp.Bounds()), g.Image[i].Palette)
			filter.Draw(dst, tmp)
			delay += g.Delay[i]

			if opts.GifDropRate == 0 || (i+1)%opts.GifDropRate != 0 {
				c.Image = append(c.Image, dst)
				c.Delay = append(c.Delay, delay)
				c.Disposal = append(c.Disposal, g.Disposal[i])
				delay = 0
			}
		}
	} else {
		for i := range g.Image {
			delay += g.Delay[i]
			if opts.GifDropRate > 0 && (i+1)%opts.GifDropRate == 0 {
				continue
			}
			tmp := image.NewNRGBA(firstFrame.Bounds())
			gift.New().DrawAt(tmp, g.Image[i], g.Image[i].Bounds().Min, gift.CopyOperator)
			dst := image.NewPaletted(filter.Bounds(tmp.Bounds()), g.Image[i].Palette)
			filter.Draw(dst, tmp)

			c.Image = append(c.Image, dst)
			c.Delay = append(c.Delay, delay)
			c.Disposal = append(c.Disposal, g.Disposal[i])
			delay = 0
		}
	}
	return c
}

// encodeImage writes img to w with the encoder selected by opts.Encoder.
func encodeImage(w io.Writer, img image.Image, opts *ImageOptions) error {
	switch strings.ToLower(opts.Encoder) {
	case "jpg", "jpeg":
		return imaging.Encode(w, img, imaging.JPEG, imaging.JPEGQuality(opts.JpgQuality))
	case "png":
		return imaging.Encode(w, img, imaging.PNG, imaging.PNGCompressionLevel(png.CompressionLevel(opts.PngCompression)))
	case "gif":
		return imaging.Encode(w, img, imaging.GIF, imaging.GIFNumColors(opts.GifNumColors))
	case "webp":
		return webp.Encode(w, img, &webp.Options{Lossless: opts.WebpLossless, Quality: opts.WebpQuality})
	case "avif":
		return encodeAVIF(w, img, opts)
	case "bmp":
		return imaging.Encode(w, img, imaging.BMP)
	case "tiff", "tif":
		return imaging.Encode(w, img, imaging.TIFF)
	case "heic":
		return heic.Encode(w, img, heic.EncodeOptions{Quality: opts.HeicQuality, Lossless: opts.HeicLossless})
	case "jxl":
		return jxl.Encode(w, img, jxl.EncodeOptions{Quality: opts.JxlQuality, Lossless: opts.JxlLossless})
	case "ico":
		return icov4.NewEncoder(w).WithAlgorithm(icov4.Lanczos3).Encode(squareForIcon(img, 256))
	case "icns":
		return icnsv4.NewEncoder(w).WithAlgorithm(icnsv4.Lanczos3).Encode(squareForIcon(img, 1024))
	default:
		return imaging.Encode(w, img, imaging.PNG)
	}
}

// squareForIcon center-crops a non-square image to a square of its larger
// side, capped at iconSide, the largest entry the target format writes.
// ICO and ICNS store square icons; cropping keeps the aspect instead of
// letting the icon encoder distort the image. The cap bounds the intermediate
// image: a 4032px photo would otherwise square to a ~65MB NRGBA that the
// encoder only shrinks again, and 4-way batch conversion would hold several
// of those at once. Square sources are passed through untouched.
func squareForIcon(img image.Image, iconSide int) image.Image {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w == h {
		return img
	}
	side := min(max(w, h), iconSide)
	return imaging.Fill(img, side, side, imaging.Center, imaging.Lanczos)
}

func gav1dSafeSize(w, h int) bool {
	return w > 0 && h > 0 && w <= 4096 && h <= 4096 && w*h <= 9_000_000
}

func encodeAVIF(w io.Writer, m image.Image, opts *ImageOptions) error {
	useGav1d := false
	switch opts.AvifEncoder {
	case "gav1d":
		useGav1d = true
	case "libavif":
		useGav1d = false
	default: // "auto"
		b := m.Bounds()
		useGav1d = isOpaque(m) && gav1dSafeSize(b.Dx(), b.Dy())
	}
	if useGav1d {
		var buf bytes.Buffer
		if err := gav1davif.Encode(&buf, m, gav1davif.EncodeOptions{
			Quality:      opts.AvifQuality,
			QualityAlpha: opts.AvifQualityAlpha,
			Speed:        opts.AvifSpeed,
		}); err == nil {
			if _, derr := gav1davif.Decode(bytes.NewReader(buf.Bytes())); derr == nil {
				_, werr := w.Write(buf.Bytes())
				return werr
			}
		}
	}
	return avif.Encode(w, m, avif.Options{
		Quality:      opts.AvifQuality,
		QualityAlpha: opts.AvifQualityAlpha,
		Speed:        opts.AvifSpeed,
	})
}

func isOpaque(m image.Image) bool {
	if o, ok := m.(interface{ Opaque() bool }); ok {
		return o.Opaque()
	}
	b := m.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if _, _, _, a := m.At(x, y).RGBA(); a != 0xffff {
				return false
			}
		}
	}
	return true
}
