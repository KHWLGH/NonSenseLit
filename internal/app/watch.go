package app

import (
	"context"
	"io"
	"path/filepath"
	"strings"
	"time"

	"github.com/KHWLGH/NonSenseLit/internal/vault"
	"github.com/egoist/mygo"
)

func (a *App) startWatcher() {
	if a.disableWatch {
		return
	}
	target := a.projectRoot
	recursive := true
	singleFile := ""
	if target == "" {
		if a.doc == nil || a.doc.standalonePath == "" {
			a.stopWatcher()
			return
		}
		target = a.doc.standalonePath
		recursive = false
		singleFile = target
	}

	a.watchMu.Lock()
	if a.watchCancel != nil && a.watchRoot == target && a.watchSingleFile == singleFile {
		a.watchMu.Unlock()
		return
	}
	if a.watchCancel != nil {
		a.watchCancel()
		a.watchCancel = nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.watchCancel = cancel
	a.watchRoot = target
	a.watchSingleFile = singleFile
	a.watchMu.Unlock()

	go a.watchLoop(ctx, target, recursive, singleFile)
}

func (a *App) stopWatcher() {
	a.watchMu.Lock()
	if a.watchCancel != nil {
		a.watchCancel()
		a.watchCancel = nil
	}
	a.watchRoot = ""
	a.watchSingleFile = ""
	a.watchMu.Unlock()
}

func (a *App) watchLoop(ctx context.Context, target string, recursive bool, singleFile string) {
	opts := mygo.FileWatchOptions{
		Recursive: recursive,
		Debounce:  80 * time.Millisecond,
		MaxDelay:  400 * time.Millisecond,
		Ignore: func(rel string, isDir bool) bool {
			if rel == "." || rel == "" {
				return false
			}
			base := filepath.Base(rel)
			if strings.HasPrefix(base, ".") {
				return true
			}
			if isDir && (base == "node_modules" || base == ".git") {
				return true
			}
			return false
		},
	}

	w, err := mygo.WatchFiles(ctx, target, opts)
	if err != nil {
		return
	}
	defer w.Close()

	for {
		events, err := w.Next(ctx)
		if err != nil {
			if err == io.EOF || ctx.Err() != nil {
				return
			}
			return
		}
		if len(events) > 0 {
			a.handleWatchEvents(events, singleFile)
		}
	}
}

func (a *App) handleWatchEvents(events []mygo.FileEvent, singleFile string) {
	a.runOnMain(func() {
		if singleFile != "" {
			if a.doc != nil && a.doc.standalonePath == singleFile {
				a.checkDisk(a.doc)
			}
			return
		}
		if a.projectRoot == "" {
			return
		}
		treeDirty := false
		for _, ev := range events {
			rel := filepath.ToSlash(ev.Path)
			if rel == "." || rel == "" || ev.IsDir || vault.IsMarkdown(rel) || vault.IsMarkdown(ev.OldPath) {
				treeDirty = true
			}
			if isImageExt(filepath.Ext(rel)) {
				if full, err := vault.Resolve(a.projectRoot, rel); err == nil {
					a.invalidateImagePath(full)
				}
			}
		}
		if treeDirty {
			a.refreshProjectDocs()
			a.scheduleSearchRefresh()
		}
		if a.doc != nil {
			a.checkDisk(a.doc)
		}
		a.modelChanged()
	})
}
