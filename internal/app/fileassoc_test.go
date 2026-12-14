package app

import (
	"errors"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

type fakeFileAssocBackend struct {
	supported    bool
	registered   bool
	registerErr  error
	unregErr     error
	openErr      error
	registerCnt  int
	unregCnt     int
	openCnt      int
	refreshCount int
}

func (f *fakeFileAssocBackend) Supported() bool    { return f.supported }
func (f *fakeFileAssocBackend) IsRegistered() bool { return f.registered }
func (f *fakeFileAssocBackend) Refresh()           { f.refreshCount++ }
func (f *fakeFileAssocBackend) Register() error {
	f.registerCnt++
	if f.registerErr != nil {
		return f.registerErr
	}
	f.registered = true
	return nil
}
func (f *fakeFileAssocBackend) Unregister() error {
	f.unregCnt++
	if f.unregErr != nil {
		return f.unregErr
	}
	f.registered = false
	return nil
}
func (f *fakeFileAssocBackend) OpenDefaultApps() error {
	f.openCnt++
	return f.openErr
}

func TestSettingsGeneralFileAssocShortcut(t *testing.T) {
	a, err := New(Config{ConfigDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	a.disableWatch = true
	a.disableNativeDialog = true
	a.prefs.Language = "zh-Hans"
	a.applyLanguage()

	// 1. When unsupported (macOS/Linux), the row is hidden.
	unsupported := &fakeFileAssocBackend{supported: false}
	a.fileAssoc = unsupported
	a.openSettings(settingsTabGeneral)

	tt := ui.NewTester(a.View, 1080, 720)
	defer tt.Close()
	tt.Frame()

	if tt.HasText("设为默认应用") || tt.HasText("文件关联") {
		t.Fatalf("file association shortcut should be hidden when unsupported; texts=%v", tt.Texts())
	}

	// 2. When supported (Windows), clicking "设为默认应用" registers and opens Default Apps.
	fake := &fakeFileAssocBackend{supported: true, registered: false}
	a.fileAssoc = fake
	a.openSettings(settingsTabGeneral)
	tt.Frame()

	if fake.refreshCount == 0 {
		t.Fatalf("openSettings should refresh file association status")
	}
	if !tt.HasText("文件关联") || !tt.HasText("设为默认应用") {
		t.Fatalf("expected file association row in Settings -> General; texts=%v", tt.Texts())
	}
	if tt.HasText("取消注册") {
		t.Fatalf("unregister button should stay hidden before registration")
	}

	if err := tt.Click("设为默认应用"); err != nil {
		t.Fatalf("click 设为默认应用: %v", err)
	}
	if fake.registerCnt != 1 || fake.openCnt != 1 || !fake.registered {
		t.Fatalf("unexpected counts after register: reg=%d open=%d registered=%v", fake.registerCnt, fake.openCnt, fake.registered)
	}
	if !tt.HasText("取消注册") {
		t.Fatalf("expected unregister button after registration; texts=%v", tt.Texts())
	}
	if !strings.Contains(a.toastText, "默认应用") {
		t.Fatalf("expected success toast, got %q", a.toastText)
	}

	// 3. Clicking "取消注册" removes registration cleanly.
	if err := tt.Click("取消注册"); err != nil {
		t.Fatalf("click 取消注册: %v", err)
	}
	if fake.unregCnt != 1 || fake.registered {
		t.Fatalf("expected unregister to run and clear state: unreg=%d registered=%v", fake.unregCnt, fake.registered)
	}
	if tt.HasText("取消注册") {
		t.Fatalf("unregister button should disappear after unregistering")
	}

	// 4. Registration failure surfaces an error toast without opening Default Apps.
	fake.registerErr = errors.New("access denied")
	if err := tt.Click("设为默认应用"); err != nil {
		t.Fatalf("click 设为默认应用 on error path: %v", err)
	}
	if fake.openCnt != 1 {
		t.Fatalf("OpenDefaultApps must not run when Register fails; openCnt=%d", fake.openCnt)
	}
	if a.toastKind != toastError || !strings.Contains(a.toastText, "access denied") {
		t.Fatalf("expected error toast with failure reason, got kind=%v text=%q", a.toastKind, a.toastText)
	}
}
