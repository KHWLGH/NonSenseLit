// NonSenseLit is a pure-Go, native, Typora-style multi-window Markdown editor
// built with MyGo Native UI.
//
//	go run ./cmd/nonsenselit
//	go run ./cmd/nonsenselit path/to/note.md
//	go run ./cmd/nonsenselit note1.md note2.md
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
	if err := app.Run(cfg); err != nil {
		fatalStartup(cfg.ConfigDir, "run", err)
	}
}
