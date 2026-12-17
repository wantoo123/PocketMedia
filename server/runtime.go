package main

import (
	"context"
	"sync"
	"time"

	"pocketmedia/internal/config"
	"pocketmedia/internal/library"
	"pocketmedia/internal/logging"
	"pocketmedia/internal/media"
	"pocketmedia/internal/netinfo"
	"pocketmedia/internal/server"
	"pocketmedia/internal/webassets"
)

type runtimeOptions struct {
	baseDir   string
	dataDir   string
	logsDir   string
	cacheDir  string
	tmpDir    string
	videosDir string

	cfg     *config.Config
	cfgLoad config.LoadResult
	logger  *logging.Logger
	tools   *media.Tools
	lib     *library.Library
	media   *media.Manager
	assets  *webassets.Handler

	libraryErr   string
	initialToken string
}

type runtimeState struct {
	baseDir   string
	dataDir   string
	logsDir   string
	cacheDir  string
	tmpDir    string
	videosDir string

	cfg     *config.Config
	cfgLoad config.LoadResult
	logger  *logging.Logger
	tools   *media.Tools
	lib     *library.Library
	media   *media.Manager
	assets  *webassets.Handler

	initialToken string
	libraryErr   string

	server    *server.Server
	serverErr string
	starting  bool
	addrs     []netinfo.Addr

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
	closed bool

	mu            sync.RWMutex
	scanning      bool
	scanScheduled bool
	scanFound     int
	scanErr       string
	cacheUsed     int64
	startedAt     time.Time

	changed chan struct{}
}

func newRuntime(opts runtimeOptions) *runtimeState {
	ctx, cancel := context.WithCancel(context.Background())
	return &runtimeState{
		baseDir:      opts.baseDir,
		dataDir:      opts.dataDir,
		logsDir:      opts.logsDir,
		cacheDir:     opts.cacheDir,
		tmpDir:       opts.tmpDir,
		videosDir:    opts.videosDir,
		cfg:          opts.cfg,
		cfgLoad:      opts.cfgLoad,
		logger:       opts.logger,
		tools:        opts.tools,
		lib:          opts.lib,
		media:        opts.media,
		assets:       opts.assets,
		addrs:        netinfo.List(),
		ctx:          ctx,
		cancel:       cancel,
		startedAt:    time.Now(),
		changed:      make(chan struct{}, 1),
		scanErr:      opts.libraryErr,
		initialToken: opts.initialToken,
		libraryErr:   opts.libraryErr,
	}
}

func (rt *runtimeState) changedSignal() {
	select {
	case rt.changed <- struct{}{}:
	default:
	}
}

func (rt *runtimeState) spawn(fn func()) bool {
	rt.mu.Lock()
	if rt.closed {
		rt.mu.Unlock()
		return false
	}
	rt.wg.Add(1)
	rt.mu.Unlock()
	go func() {
		defer rt.wg.Done()
		fn()
	}()
	return true
}

// start begins the initial scan and the cache usage poller.
func (rt *runtimeState) start() {
	rt.refreshCacheUsage()
	rt.StartScan()
	rt.spawn(func() {
		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				rt.refreshCacheUsage()
			case <-rt.ctx.Done():
				return
			}
		}
	})
}

func (rt *runtimeState) shutdown() {
	rt.mu.Lock()
	if rt.closed {
		rt.mu.Unlock()
		return
	}
	rt.closed = true
	srv := rt.server
	rt.mu.Unlock()

	rt.cancel()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	if srv != nil {
		_ = srv.Shutdown(ctx)
	}
	cancel()
	rt.wg.Wait()
	rt.media.Close()
}

func (rt *runtimeState) startServer() {
	rt.mu.Lock()
	if rt.starting {
		rt.mu.Unlock()
		return
	}
	rt.starting = true
	cfg := rt.cfg.Clone()
	srv := rt.server
	rt.mu.Unlock()
	defer func() {
		rt.mu.Lock()
		rt.starting = false
		rt.mu.Unlock()
		rt.changedSignal()
	}()

	if srv == nil {
		created, err := server.New(server.Options{
			Version:          version,
			Logger:           rt.logger.Logger(),
			Library:          rt.lib,
			Media:            rt.media,
			Cache:            rt.media.Cache(),
			Assets:           rt.assets,
			SessionTTL:       time.Duration(cfg.Access.SessionHours) * time.Hour,
			AllowOnlyPrivate: cfg.Access.AllowOnlyPrivate,
			MaxStreams:       cfg.Server.MaxConcurrentStreams,
			RequestRescan:    rt.RequestScan,
			InitialToken:     rt.initialToken,
		})
		if err != nil {
			rt.mu.Lock()
			rt.serverErr = err.Error()
			rt.mu.Unlock()
			rt.logger.Error("create http server", "error", err)
			return
		}
		srv = created
		rt.mu.Lock()
		rt.server = srv
		rt.mu.Unlock()
	}

	port, err := srv.Start(cfg.Server.Port, cfg.Server.PortFallback)
	rt.mu.Lock()
	if err != nil {
		rt.serverErr = err.Error()
		rt.logger.Error("start http server", "error", err)
	} else {
		rt.serverErr = ""
		rt.logger.Info("http server listening", "port", port)
	}
	rt.mu.Unlock()
	rt.changedSignal()
}

// StartScan starts a background scan if one is not already running.
func (rt *runtimeState) StartScan() {
	rt.spawn(rt.runScan)
}

// RequestScan debounces the rescan triggered by a missing file.
func (rt *runtimeState) RequestScan() {
	rt.mu.Lock()
	if rt.scanScheduled || rt.scanning || rt.closed {
		rt.mu.Unlock()
		return
	}
	rt.scanScheduled = true
	rt.mu.Unlock()

	rt.spawn(func() {
		select {
		case <-time.After(750 * time.Millisecond):
		case <-rt.ctx.Done():
			rt.mu.Lock()
			rt.scanScheduled = false
			rt.mu.Unlock()
			return
		}
		rt.mu.Lock()
		rt.scanScheduled = false
		rt.mu.Unlock()
		rt.runScan()
	})
}

func (rt *runtimeState) runScan() {
	rt.mu.Lock()
	if rt.scanning {
		rt.mu.Unlock()
		return
	}
	rt.scanning = true
	rt.scanFound = 0
	rt.scanErr = ""
	cfg := rt.cfg.Clone()
	rt.mu.Unlock()
	rt.changedSignal()
	rt.logger.Info("library scan started", "dir", rt.videosDir)

	idx, err := rt.lib.Scan(rt.ctx, library.ScanOptions{
		Extensions:  cfg.Library.Extensions,
		ExcludeDirs: []string{rt.dataDir, rt.logsDir},
		Progress: func(found int) {
			rt.mu.Lock()
			rt.scanFound = found
			rt.mu.Unlock()
			rt.changedSignal()
		},
	})

	rt.mu.Lock()
	rt.scanning = false
	if err != nil {
		if rt.ctx.Err() == nil {
			rt.scanErr = err.Error()
		}
	} else {
		rt.scanFound = idx.Count
	}
	rt.mu.Unlock()
	if err != nil {
		rt.logger.Warn("library scan failed", "error", err)
	} else {
		rt.logger.Info("library scan finished", "count", idx.Count, "bytes", idx.TotalBytes, "scan", idx.ScanID)
		if rt.libraryErr == "" {
			rt.media.PruneCaches(idx.Items)
		}
		rt.refreshCacheUsage()
	}
	rt.changedSignal()
}

func (rt *runtimeState) refreshCacheUsage() {
	used, err := rt.media.Cache().Usage()
	if err != nil {
		rt.logger.Warn("cache usage failed", "error", err)
		return
	}
	rt.mu.Lock()
	changed := used != rt.cacheUsed
	rt.cacheUsed = used
	rt.mu.Unlock()
	if changed {
		rt.changedSignal()
	}
}

// ApplyConfig validates, saves and applies settings that can change live.
func (rt *runtimeState) ApplyConfig(next *config.Config) error {
	next.Normalize()
	if err := next.Save(rt.dataDir); err != nil {
		return err
	}
	rt.mu.Lock()
	rt.cfg = next.Clone()
	srv := rt.server
	rt.mu.Unlock()

	rt.media.SetConfig(mediaConfig(next))
	rt.logger.SetLevel(next.Logging.Level)
	if srv != nil {
		srv.SetMaxStreams(next.Server.MaxConcurrentStreams)
	}
	if err := rt.media.Cache().EvictFor(0); err != nil {
		rt.logger.Warn("cache eviction after settings change failed", "error", err)
	}
	rt.refreshCacheUsage()
	rt.changedSignal()
	rt.logger.Info("settings saved")
	return nil
}

func (rt *runtimeState) config() *config.Config {
	rt.mu.RLock()
	defer rt.mu.RUnlock()
	return rt.cfg.Clone()
}

func (rt *runtimeState) resetToken() (string, error) {
	rt.mu.RLock()
	srv := rt.server
	rt.mu.RUnlock()
	if srv == nil {
		return "", errServerNotReady
	}
	token, err := srv.ResetToken()
	if err != nil {
		return "", err
	}
	rt.changedSignal()
	rt.logger.Info("access token regenerated")
	return token, nil
}

func (rt *runtimeState) redetectTools() media.ToolsStatus {
	status := rt.tools.Detect()
	rt.media.SetTools(status)
	rt.logger.Info("media tools detected", "ffmpeg", status.FFmpeg, "ffprobe", status.FFprobe)
	rt.changedSignal()
	return status
}

func (rt *runtimeState) accessURL(ip string) string {
	rt.mu.RLock()
	srv := rt.server
	rt.mu.RUnlock()
	if srv == nil || srv.Port() == 0 {
		return ""
	}
	return srv.AccessURL(ip)
}

type runtimeSnapshot struct {
	Running   bool
	Starting  bool
	Port      int
	ServerErr string

	Addrs []netinfo.Addr

	LibraryDir string
	RootName   string
	Count      int
	TotalBytes int64
	ScannedAt  time.Time
	ScanID     int64
	Scanning   bool
	ScanFound  int
	ScanErr    string

	Tools      media.ToolsStatus
	CacheUsed  int64
	CacheLimit int64
	LibraryErr string

	Config  *config.Config
	CfgLoad config.LoadResult
	DataDir string
	LogsDir string
}

func (rt *runtimeState) snapshot() runtimeSnapshot {
	rt.mu.RLock()
	addrs := append([]netinfo.Addr(nil), rt.addrs...)
	cfg := rt.cfg.Clone()
	snap := runtimeSnapshot{
		Starting:   rt.starting,
		ServerErr:  rt.serverErr,
		Addrs:      addrs,
		LibraryDir: rt.videosDir,
		Scanning:   rt.scanning,
		ScanFound:  rt.scanFound,
		ScanErr:    rt.scanErr,
		CacheUsed:  rt.cacheUsed,
		LibraryErr: rt.libraryErr,
		Config:     cfg,
		CfgLoad:    rt.cfgLoad,
		DataDir:    rt.dataDir,
		LogsDir:    rt.logsDir,
	}
	srv := rt.server
	rt.mu.RUnlock()

	if srv != nil {
		snap.Port = srv.Port()
		snap.Running = snap.Port > 0
	}
	snap.Tools = rt.tools.Status()
	snap.CacheLimit = rt.media.Cache().Limit()
	if idx := rt.lib.Index(); idx != nil {
		snap.RootName = idx.RootName
		snap.Count = idx.Count
		snap.TotalBytes = idx.TotalBytes
		snap.ScannedAt = idx.ScannedAt
		snap.ScanID = idx.ScanID
	}
	return snap
}

func mediaConfig(c *config.Config) media.Config {
	return media.Config{
		Remux:      c.Media.Remux,
		Thumbnails: c.Media.Thumbnails,
		CacheMaxGB: c.Media.CacheMaxGB,
	}
}
