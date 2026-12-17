// Package library scans the read-only video directory into an in-memory index
// and reopens indexed files through os.Root, so no request can escape it.
package library

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Playback modes of an item.
const (
	Direct      = "direct"
	Remux       = "remux"
	Unsupported = "unsupported"
)

// Item is one video in the index. RelPath is never sent to clients.
type Item struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Folder   string    `json:"folder"`
	Size     int64     `json:"size"`
	MTime    time.Time `json:"mtime"`
	Ext      string    `json:"ext"`
	Playable string    `json:"playable"`

	RelPath string `json:"-"`
}

// Folder is one directory that directly contains videos.
type Folder struct {
	Path  string `json:"path"`
	Count int    `json:"count"`
}

// Index is an immutable scan result.
type Index struct {
	ScanID     int64     `json:"scanId"`
	ScannedAt  time.Time `json:"scannedAt"`
	RootName   string    `json:"rootName"`
	Count      int       `json:"count"`
	TotalBytes int64     `json:"totalBytes"`
	Folders    []Folder  `json:"folders"`
	Items      []Item    `json:"items"`

	byID map[string]int
}

// Find returns the item with the given ID.
func (idx *Index) Find(id string) (*Item, bool) {
	if idx == nil || idx.byID == nil {
		return nil, false
	}
	i, ok := idx.byID[id]
	if !ok || i < 0 || i >= len(idx.Items) {
		return nil, false
	}
	return &idx.Items[i], true
}

// Empty returns an index that has not been scanned yet.
func Empty(rootName string) *Index {
	return &Index{RootName: rootName, Items: []Item{}, Folders: []Folder{}, byID: map[string]int{}}
}

// Library owns the video os.Root and the current index.
type Library struct {
	rootDir  string
	rootName string
	root     *os.Root

	index  atomic.Pointer[Index]
	scanID atomic.Int64
	scanMu sync.Mutex
	closed atomic.Bool
}

// Open creates the directory if needed and opens it as an os.Root. The root
// confines every later file open to the directory.
func Open(dir string) (*Library, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("resolve library dir: %w", err)
	}
	if err := os.MkdirAll(abs, 0o755); err != nil {
		return nil, fmt.Errorf("create library dir: %w", err)
	}
	root, err := os.OpenRoot(abs)
	if err != nil {
		return nil, fmt.Errorf("open library root: %w", err)
	}
	name := filepath.Base(abs)
	if name == "." || name == string(filepath.Separator) || name == "" {
		name = abs
	}
	l := &Library{rootDir: abs, rootName: name, root: root}
	l.index.Store(Empty(name))
	return l, nil
}

// Close releases the root. Later OpenFile calls fail.
func (l *Library) Close() error {
	if l == nil {
		return nil
	}
	if l.closed.Swap(true) {
		return nil
	}
	return l.root.Close()
}

// RootDir is the absolute video directory.
func (l *Library) RootDir() string { return l.rootDir }

// RootName is the directory's display name.
func (l *Library) RootName() string { return l.rootName }

// Index returns the current index. It must not be mutated.
func (l *Library) Index() *Index { return l.index.Load() }

// SetIndex publishes a completed scan.
func (l *Library) SetIndex(idx *Index) { l.index.Store(idx) }

// OpenFile opens an indexed relative path through the confined root.
func (l *Library) OpenFile(rel string) (*os.File, error) {
	if l == nil || l.closed.Load() {
		return nil, os.ErrClosed
	}
	if !safeRel(rel) {
		return nil, fmt.Errorf("unsafe relative path")
	}
	return l.root.Open(filepath.FromSlash(rel))
}

func safeRel(rel string) bool {
	if rel == "" || strings.HasPrefix(rel, "/") || strings.HasPrefix(rel, "\\") {
		return false
	}
	if filepath.IsAbs(rel) || filepath.VolumeName(rel) != "" {
		return false
	}
	if strings.Contains(rel, ":") {
		// Reject Windows drive and alternate data stream syntax.
		return false
	}
	for _, part := range strings.FieldsFunc(rel, func(r rune) bool { return r == '/' || r == '\\' }) {
		if part == ".." || part == "." || part == "" {
			return false
		}
	}
	return true
}

// ScanOptions configures a scan.
type ScanOptions struct {
	Extensions []string
	// Progress is called every 100 files and once at the end.
	Progress func(found int)
	// ExcludeDirs holds absolute directories to skip, such as the app's own
	// data and logs directories when the library is the program directory.
	ExcludeDirs []string
}

// Scan builds a new index and publishes it atomically. The old index keeps
// serving until the new one is complete. On error the old index is kept.
func (l *Library) Scan(ctx context.Context, opts ScanOptions) (*Index, error) {
	l.scanMu.Lock()
	defer l.scanMu.Unlock()

	exts := make(map[string]bool, len(opts.Extensions))
	for _, ext := range opts.Extensions {
		exts[strings.ToLower(ext)] = true
	}
	excluded := make(map[string]bool, len(opts.ExcludeDirs))
	for _, dir := range opts.ExcludeDirs {
		dir = strings.TrimSpace(dir)
		if dir == "" {
			continue
		}
		if abs, err := filepath.Abs(dir); err == nil {
			excluded[strings.ToLower(filepath.Clean(abs))] = true
		}
	}

	nextID := l.scanID.Add(1)
	items := make([]Item, 0, 128)
	folders := make(map[string]int)
	var totalBytes int64
	lastProgress := 0

	err := fs.WalkDir(l.root.FS(), ".", func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			// An unreadable subdirectory is skipped; the rest of the
			// library stays usable.
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if p == "." {
			return nil
		}
		name := d.Name()
		if skipName(name) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.Type()&fs.ModeSymlink != 0 {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			if len(excluded) > 0 {
				abs := filepath.Join(l.rootDir, filepath.FromSlash(p))
				if excluded[strings.ToLower(filepath.Clean(abs))] {
					return fs.SkipDir
				}
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		ext := strings.ToLower(strings.TrimPrefix(path.Ext(name), "."))
		if ext == "" || !exts[ext] {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		folder := path.Dir(p)
		if folder == "." {
			folder = ""
		}
		item := Item{
			ID:       itemID(p),
			Name:     name,
			Folder:   folder,
			Size:     info.Size(),
			MTime:    info.ModTime(),
			Ext:      ext,
			Playable: ClassifyExt(ext),
			RelPath:  p,
		}
		items = append(items, item)
		totalBytes += item.Size
		if folder != "" {
			folders[folder]++
		}
		if opts.Progress != nil && len(items)-lastProgress >= 100 {
			lastProgress = len(items)
			opts.Progress(len(items))
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("scan library: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Name != items[j].Name {
			return NaturalLess(items[i].Name, items[j].Name)
		}
		if items[i].Folder != items[j].Folder {
			return NaturalLess(items[i].Folder, items[j].Folder)
		}
		return items[i].ID < items[j].ID
	})

	folderList := make([]Folder, 0, len(folders))
	for p, n := range folders {
		folderList = append(folderList, Folder{Path: p, Count: n})
	}
	sort.Slice(folderList, func(i, j int) bool { return NaturalLess(folderList[i].Path, folderList[j].Path) })

	byID := make(map[string]int, len(items))
	for i := range items {
		byID[items[i].ID] = i
	}
	idx := &Index{
		ScanID:     nextID,
		ScannedAt:  time.Now(),
		RootName:   l.rootName,
		Count:      len(items),
		TotalBytes: totalBytes,
		Folders:    folderList,
		Items:      items,
		byID:       byID,
	}
	l.index.Store(idx)
	if opts.Progress != nil {
		opts.Progress(len(items))
	}
	return idx, nil
}

// ClassifyExt maps a container to its base playback mode. Server-side
// capability checks may turn remux into unsupported.
func ClassifyExt(ext string) string {
	switch strings.ToLower(ext) {
	case "mp4", "m4v", "mov", "webm":
		return Direct
	case "mkv", "ts", "m2ts":
		return Remux
	default:
		return Unsupported
	}
}

func itemID(rel string) string {
	sum := sha256.Sum256([]byte(rel))
	return hex.EncodeToString(sum[:16])
}

var systemDirs = map[string]bool{
	"$recycle.bin":              true,
	"system volume information": true,
	".trash":                    true,
	"@eadir":                    true,
	"#recycle":                  true,
}

func skipName(name string) bool {
	if strings.HasPrefix(name, ".") {
		return true
	}
	return systemDirs[strings.ToLower(name)]
}

// AbsPath resolves an indexed relative path to an absolute OS path for
// ffmpeg. It returns false for anything that could escape the library root.
func (l *Library) AbsPath(rel string) (string, bool) {
	if l == nil || !safeRel(rel) {
		return "", false
	}
	p := filepath.Join(l.rootDir, filepath.FromSlash(rel))
	back, err := filepath.Rel(l.rootDir, p)
	if err != nil || back == ".." || strings.HasPrefix(back, ".."+string(filepath.Separator)) {
		return "", false
	}
	return p, true
}
