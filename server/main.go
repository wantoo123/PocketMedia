package main

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"pocketmedia/internal/applock"
	"pocketmedia/internal/config"
	"pocketmedia/internal/library"
	"pocketmedia/internal/logging"
	"pocketmedia/internal/media"
	"pocketmedia/internal/webassets"
)

const (
	appName = "PocketMedia"
	version = "0.1.0"
)

//go:embed all:web/dist
var embeddedWeb embed.FS

//go:embed assets/icon-128.png
var iconPNG []byte

func main() {
	if err := run(); err != nil {
		showFatal(appName, err.Error())
		os.Exit(1)
	}
}

func run() error {
	baseDir, err := resolveBaseDir()
	if err != nil {
		return fmt.Errorf("无法定位程序目录：%w", err)
	}
	dataDir := filepath.Join(baseDir, "data")
	cacheDir := filepath.Join(dataDir, "cache")
	logsDir := filepath.Join(baseDir, "logs")
	tmpDir := filepath.Join(dataDir, "tmp")
	for _, dir := range []string{dataDir, cacheDir, logsDir, tmpDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("无法创建目录 %s：%w", dir, err)
		}
	}

	lock, err := applock.Acquire(filepath.Join(dataDir, "app.lock"))
	if err != nil {
		if errors.Is(err, applock.ErrLocked) {
			return fmt.Errorf("PocketMedia 已在当前目录运行。\n\n请先关闭已运行的窗口，或确认没有残留进程。")
		}
		return fmt.Errorf("无法获取程序锁：%w", err)
	}
	defer lock.Release()

	cfg, cfgLoad, err := config.Load(dataDir)
	if err != nil {
		return fmt.Errorf("加载配置失败：%w", err)
	}
	logger, err := logging.Open(logging.Options{
		Dir:        logsDir,
		Level:      cfg.Logging.Level,
		MaxSizeMB:  cfg.Logging.MaxSizeMB,
		MaxBackups: cfg.Logging.MaxBackups,
	})
	if err != nil {
		return fmt.Errorf("初始化日志失败：%w", err)
	}
	defer logger.Close()
	logger.Info("PocketMedia starting", "version", version, "base", baseDir)
	if cfgLoad.Created {
		logger.Info("default configuration created")
	}
	if cfgLoad.Recovered {
		logger.Warn("configuration recovered; defaults restored", "backup", cfgLoad.BackupPath)
	}

	tools := media.NewTools(baseDir, tmpDir)
	logger.Info("media tools detected", "ffmpeg", tools.Status().FFmpeg, "ffprobe", tools.Status().FFprobe)

	videosDir := resolveLibraryDir(baseDir, cfg.Library.Dir)
	lib, err := library.Open(videosDir)
	libraryErr := ""
	if err != nil {
		libraryErr = "视频库不可用：" + err.Error()
		logger.Error("library unavailable; using empty fallback", "dir", videosDir, "error", err)
		fallback := filepath.Join(dataDir, "empty-library")
		lib, err = library.Open(fallback)
		if err != nil {
			return fmt.Errorf("初始化视频库失败：%w", err)
		}
	}
	defer lib.Close()

	mgr, err := media.NewManager(cacheDir, tmpDir, tools, media.Config{
		Remux:      cfg.Media.Remux,
		Thumbnails: cfg.Media.Thumbnails,
		CacheMaxGB: cfg.Media.CacheMaxGB,
	}, logger.Logger())
	if err != nil {
		return fmt.Errorf("初始化媒体缓存失败：%w", err)
	}
	defer mgr.Close()

	sub, err := fs.Sub(embeddedWeb, "web/dist")
	if err != nil {
		return fmt.Errorf("加载前端资源失败：%w", err)
	}
	assets, err := webassets.New(sub)
	if err != nil {
		return fmt.Errorf("前端资源缺失，请重新构建 web/dist：%w", err)
	}

	removeStaleParts(tmpDir)
	devToken := ""
	if mygo.IsDev() {
		devToken = strings.TrimSpace(os.Getenv("POCKETMEDIA_TOKEN"))
	}
	state := loadWindowState(dataDir)
	rt := newRuntime(runtimeOptions{
		baseDir:      baseDir,
		dataDir:      dataDir,
		logsDir:      logsDir,
		cacheDir:     cacheDir,
		tmpDir:       tmpDir,
		videosDir:    videosDir,
		cfg:          cfg,
		cfgLoad:      cfgLoad,
		logger:       logger,
		tools:        tools,
		lib:          lib,
		media:        mgr,
		assets:       assets,
		libraryErr:   libraryErr,
		initialToken: devToken,
	})

	mygo.App.SetName(appName)
	if mygo.IsDev() {
		mygo.App.SetVersion(version)
	}
	mygo.App.SetPath(mygo.PathUserData, dataDir)
	mygo.App.SetPath(mygo.PathCache, cacheDir)
	mygo.App.SetPath(mygo.PathLogs, logsDir)
	mygo.App.SetPath(mygo.PathTemp, tmpDir)

	var (
		desk     *desktop
		win      *mygo.Window
		stopOnce sync.Once
	)
	shutdown := func() {
		stopOnce.Do(func() {
			logger.Info("PocketMedia stopping")
			if desk != nil {
				desk.saveWindowState()
				desk.closed.Store(true)
			}
			rt.shutdown()
			_ = lib.Close()
			_ = logger.Close()
			_ = lock.Release()
		})
	}
	defer shutdown()
	mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) { shutdown() })
	mygo.App.OnQuit(func() { shutdown() })

	mygo.App.WhenReady(func() {
		mygo.Theme.SetSource(themeSource(cfg.UI.Theme))
		rt.startServer()
		desk = newDesktop(rt, state)
		desk.ensureQR()
		win = mygo.NewWindow(mygo.WindowOptions{
			Title:     appName,
			Width:     state.Width,
			Height:    state.Height,
			X:         state.X,
			Y:         state.Y,
			MinWidth:  880,
			MinHeight: 620,
			Content:   ui.View(desk.view),
		})
		desk.attachWindow(win)
		win.OnClose(func(e *mygo.CloseEvent) { desk.saveWindowState() })
		rt.start()
	})

	return mygo.App.Run()
}

func resolveBaseDir() (string, error) {
	if env := strings.TrimSpace(os.Getenv("POCKETMEDIA_HOME")); env != "" {
		return filepath.Abs(env)
	}
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return filepath.Dir(exe), nil
}

func resolveLibraryDir(base, dir string) string {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		dir = "videos"
	}
	if filepath.IsAbs(dir) {
		return filepath.Clean(dir)
	}
	return filepath.Join(base, filepath.FromSlash(dir))
}
