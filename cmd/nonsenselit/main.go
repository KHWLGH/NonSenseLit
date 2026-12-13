// NonSenseLit is a pure-Go, native, Typora-style single-project-folder
// Markdown editor built with MyGo Native UI.
//
//	go run ./cmd/nonsenselit
//	go run ./cmd/nonsenselit path/to/project
//	go run ./cmd/nonsenselit path/to/note.md
package main

import (
	"os"
	"path/filepath"

	"github.com/KHWLGH/NonSenseLit/internal/app"
)

func main() {
	var cfg app.Config
	if home := os.Getenv("NONSENSELIT_HOME"); home != "" {
		cfg = app.Config{ConfigDir: filepath.Clean(home)}
	} else {
		var err error
		cfg, err = app.DefaultConfig()
		if err != nil {
			fatalStartup("", "config", err)
		}
	}
	if !app.AcquireSingleInstance(cfg) {
		return
	}
	_ = installCrashLog(cfg.ConfigDir)
	cfg.StartupGuard = true
	a, err := app.New(cfg)
	if err != nil {
		fatalStartup(cfg.ConfigDir, "startup", err)
	}
	if err := a.Run(); err != nil {
		fatalStartup(cfg.ConfigDir, "run", err)
	}
}
