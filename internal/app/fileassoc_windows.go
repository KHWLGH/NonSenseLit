//go:build windows

package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/egoist/mygo"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	winRegAppRoot          = `Software\NonSenseLit`
	winRegCapabilities     = `Software\NonSenseLit\Capabilities`
	winRegCapabilitiesFile = `Software\NonSenseLit\Capabilities\FileAssociations`
	winRegRegisteredApps   = `Software\RegisteredApplications`
)

var (
	shell32DLL         = windows.NewLazySystemDLL("shell32.dll")
	procSHChangeNotify = shell32DLL.NewProc("SHChangeNotify")
)

type windowsFileAssocBackend struct {
	mu           sync.Mutex
	cached       bool
	registered   bool
	exePathFn    func() (string, error)
	openExternal func(string) error
}

func newPlatformFileAssocBackend() fileAssocBackend {
	return &windowsFileAssocBackend{
		exePathFn:    os.Executable,
		openExternal: mygo.Shell.OpenExternal,
	}
}

func (*windowsFileAssocBackend) Supported() bool { return true }

func (b *windowsFileAssocBackend) IsRegistered() bool {
	b.mu.Lock()
	if b.cached {
		v := b.registered
		b.mu.Unlock()
		return v
	}
	b.mu.Unlock()

	reg := b.probeRegistered()
	b.mu.Lock()
	b.cached = true
	b.registered = reg
	b.mu.Unlock()
	return reg
}

func (b *windowsFileAssocBackend) Refresh() {
	reg := b.probeRegistered()
	b.mu.Lock()
	b.cached = true
	b.registered = reg
	b.mu.Unlock()
}

func (b *windowsFileAssocBackend) currentExe() (string, error) {
	fn := b.exePathFn
	if fn == nil {
		fn = os.Executable
	}
	exe, err := fn()
	if err != nil {
		return "", err
	}
	exe = filepath.Clean(strings.TrimSpace(exe))
	if exe == "" {
		return "", errors.New("empty executable path")
	}
	return exe, nil
}

func windowsOpenCommand(exe string) string {
	return fmt.Sprintf(`"%s" "%%1"`, filepath.Clean(exe))
}

func (b *windowsFileAssocBackend) probeRegistered() bool {
	exe, err := b.currentExe()
	if err != nil {
		return false
	}
	wantCmd := windowsOpenCommand(exe)

	regKey, err := registry.OpenKey(registry.CURRENT_USER, winRegRegisteredApps, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	capPath, _, err := regKey.GetStringValue(fileAssocAppName)
	_ = regKey.Close()
	if err != nil || !strings.EqualFold(strings.TrimSpace(capPath), winRegCapabilities) {
		return false
	}

	cmdKey, err := registry.OpenKey(registry.CURRENT_USER, `Software\Classes\`+fileAssocProgIDPrefix+`.md\shell\open\command`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	gotCmd, _, err := cmdKey.GetStringValue("")
	_ = cmdKey.Close()
	if err != nil {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(gotCmd), wantCmd)
}

func (b *windowsFileAssocBackend) Register() error {
	exe, err := b.currentExe()
	if err != nil {
		return err
	}
	openCmd := windowsOpenCommand(exe)
	iconRef := exe + ",0"
	exeName := filepath.Base(exe)

	// 1. Register ProgIDs (matching MyGo NSIS conventions) and OpenWithProgids.
	for _, ext := range fileAssocExtensions {
		progID := fileAssocProgIDPrefix + "." + ext
		classPath := `Software\Classes\` + progID

		if err := setRegDefaultString(classPath, fileAssocTypeName); err != nil {
			return err
		}
		if err := setRegDefaultString(classPath+`\DefaultIcon`, iconRef); err != nil {
			return err
		}
		if err := setRegDefaultString(classPath+`\shell\open\command`, openCmd); err != nil {
			return err
		}
		if err := setRegStringValue(`Software\Classes\.`+ext+`\OpenWithProgids`, progID, ""); err != nil {
			return err
		}
	}

	// 2. Register Applications\<exe> so Explorer's Open With menu works cleanly for portable builds too.
	if exeName != "" {
		appClass := `Software\Classes\Applications\` + exeName
		if err := setRegStringValue(appClass, "FriendlyAppName", fileAssocAppName); err != nil {
			return err
		}
		if err := setRegDefaultString(appClass+`\DefaultIcon`, iconRef); err != nil {
			return err
		}
		if err := setRegDefaultString(appClass+`\shell\open\command`, openCmd); err != nil {
			return err
		}
	}

	// 3. Register Capabilities & RegisteredApplications so NonSenseLit appears in Windows Default Apps.
	if err := setRegStringValue(winRegCapabilities, "ApplicationName", fileAssocAppName); err != nil {
		return err
	}
	if err := setRegStringValue(winRegCapabilities, "ApplicationDescription", fileAssocAppDesc); err != nil {
		return err
	}
	for _, ext := range fileAssocExtensions {
		progID := fileAssocProgIDPrefix + "." + ext
		if err := setRegStringValue(winRegCapabilitiesFile, "."+ext, progID); err != nil {
			return err
		}
	}
	if err := setRegStringValue(winRegRegisteredApps, fileAssocAppName, winRegCapabilities); err != nil {
		return err
	}

	notifyShellAssocChanged()
	b.mu.Lock()
	b.cached = true
	b.registered = true
	b.mu.Unlock()
	return nil
}

func (b *windowsFileAssocBackend) Unregister() error {
	deleteRegValueIgnoreMissing(winRegRegisteredApps, fileAssocAppName)
	deleteRegKeyIgnoreMissing(winRegCapabilitiesFile)
	deleteRegKeyIgnoreMissing(winRegCapabilities)
	deleteRegKeyIgnoreMissing(winRegAppRoot)

	for _, ext := range fileAssocExtensions {
		progID := fileAssocProgIDPrefix + "." + ext
		classPath := `Software\Classes\` + progID
		deleteRegValueIgnoreMissing(`Software\Classes\.`+ext+`\OpenWithProgids`, progID)
		deleteRegKeyIgnoreMissing(classPath + `\shell\open\command`)
		deleteRegKeyIgnoreMissing(classPath + `\shell\open`)
		deleteRegKeyIgnoreMissing(classPath + `\shell`)
		deleteRegKeyIgnoreMissing(classPath + `\DefaultIcon`)
		deleteRegKeyIgnoreMissing(classPath)
	}

	if exe, err := b.currentExe(); err == nil {
		if exeName := filepath.Base(exe); exeName != "" {
			appClass := `Software\Classes\Applications\` + exeName
			deleteRegKeyIgnoreMissing(appClass + `\shell\open\command`)
			deleteRegKeyIgnoreMissing(appClass + `\shell\open`)
			deleteRegKeyIgnoreMissing(appClass + `\shell`)
			deleteRegKeyIgnoreMissing(appClass + `\DefaultIcon`)
			deleteRegKeyIgnoreMissing(appClass)
		}
	}

	notifyShellAssocChanged()
	b.mu.Lock()
	b.cached = true
	b.registered = false
	b.mu.Unlock()
	return nil
}

func (b *windowsFileAssocBackend) OpenDefaultApps() error {
	openFn := b.openExternal
	if openFn == nil {
		openFn = mygo.Shell.OpenExternal
	}
	return openFn(fileAssocSettingsURI)
}

func setRegDefaultString(path, val string) error {
	return setRegStringValue(path, "", val)
}

func setRegStringValue(path, name, val string) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, path, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	return k.SetStringValue(name, val)
}

func deleteRegValueIgnoreMissing(path, name string) {
	k, err := registry.OpenKey(registry.CURRENT_USER, path, registry.SET_VALUE)
	if err != nil {
		return
	}
	defer k.Close()
	_ = k.DeleteValue(name)
}

func deleteRegKeyIgnoreMissing(path string) {
	_ = registry.DeleteKey(registry.CURRENT_USER, path)
}

func notifyShellAssocChanged() {
	if procSHChangeNotify.Find() != nil {
		return
	}
	// SHCNE_ASSOCCHANGED = 0x08000000, SHCNF_IDLIST = 0x0000.
	_, _, _ = procSHChangeNotify.Call(0x08000000, 0, 0, 0)
}
