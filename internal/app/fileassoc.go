package app

import (
	"fmt"
	"strings"
)

const (
	fileAssocAppName      = "NonSenseLit"
	fileAssocProgIDPrefix = "io.github.khwlgh.nonsenselit"
	fileAssocTypeName     = "Markdown Document"
	fileAssocAppDesc      = "Pure-Go native Markdown editor"
	fileAssocSettingsURI  = "ms-settings:defaultapps"
)

var fileAssocExtensions = []string{"md", "markdown", "mdx"}

type fileAssocBackend interface {
	Supported() bool
	IsRegistered() bool
	Refresh()
	Register() error
	Unregister() error
	OpenDefaultApps() error
}

func (a *App) fileAssocBackend() fileAssocBackend {
	if a.fileAssoc == nil {
		a.fileAssoc = newPlatformFileAssocBackend()
	}
	return a.fileAssoc
}

func (a *App) refreshFileAssocStatus() {
	if fa := a.fileAssocBackend(); fa != nil && fa.Supported() {
		fa.Refresh()
	}
}

func (a *App) registerAndOpenDefaultApps() {
	fa := a.fileAssocBackend()
	if fa == nil || !fa.Supported() {
		return
	}
	if err := fa.Register(); err != nil {
		a.showToast(fmt.Sprintf(
			tr("注册文件关联失败：%s", "Failed to register file associations: %s"),
			strings.TrimSpace(err.Error()),
		), toastError, nil)
		return
	}
	fa.Refresh()
	a.notifyFileAssocChanged()

	if err := fa.OpenDefaultApps(); err != nil {
		a.showToast(tr(
			"已注册 .md / .markdown / .mdx 文件关联，请前往系统「默认应用」选择 NonSenseLit",
			"Registered .md / .markdown / .mdx associations; choose NonSenseLit in System Default Apps",
		), toastInfo, nil)
		return
	}
	a.showToast(tr(
		"已注册文件关联并打开默认应用设置，请在列表中选择 NonSenseLit",
		"File associations registered; select NonSenseLit in Default Apps",
	), toastInfo, nil)
}

func (a *App) unregisterFileAssociations() {
	fa := a.fileAssocBackend()
	if fa == nil || !fa.Supported() {
		return
	}
	if err := fa.Unregister(); err != nil {
		a.showToast(fmt.Sprintf(
			tr("取消注册文件关联失败：%s", "Failed to unregister file associations: %s"),
			strings.TrimSpace(err.Error()),
		), toastError, nil)
		return
	}
	fa.Refresh()
	a.notifyFileAssocChanged()
	a.showToast(tr(
		"已取消当前用户的 NonSenseLit 文件关联注册",
		"Removed user-level NonSenseLit file association registration",
	), toastInfo, nil)
}

func (a *App) notifyFileAssocChanged() {
	if a.host != nil {
		a.host.notifyAllWindowsChanged()
		return
	}
	a.modelChanged()
}
