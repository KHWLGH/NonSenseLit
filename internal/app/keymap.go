package app

import (
	"strings"

	"github.com/KHWLGH/NonSenseLit/internal/editor"
	"github.com/KHWLGH/NonSenseLit/internal/i18n"
	"github.com/egoist/mygo/ui"
)

// binding defines one command whose keyboard shortcut can be customized in prefs.json.
type binding struct {
	id, label string
	defaults  []editor.Combo
	editor    bool
}

func combo(mods ui.Modifiers, key ui.Key) editor.Combo { return editor.Combo{Mods: mods, Key: key} }

func zoomInDefaults() []editor.Combo {
	if ui.Cmd == ui.Super {
		return []editor.Combo{combo(ui.Cmd, ui.KeyEqual), combo(ui.Cmd|ui.Shift, ui.KeyEqual)}
	}
	return []editor.Combo{combo(ui.Cmd, ui.KeyEqual)}
}

// bindings lists all rebindable commands with Typora-first defaults.
var bindings = []binding{
	{id: "sidebar", label: "收起/展开大纲侧边栏", defaults: []editor.Combo{combo(ui.Cmd|ui.Shift, ui.KeyL), combo(ui.Cmd, ui.KeyBackslash)}},
	{id: "source", label: "切换源码模式", defaults: []editor.Combo{combo(ui.Cmd, ui.KeySlash)}},
	{id: "source-split", label: "切换分屏实时预览", defaults: []editor.Combo{combo(ui.Cmd|ui.Alt, ui.KeySlash), combo(ui.Cmd|ui.Shift, ui.KeyBackslash)}},
	{id: "palette", label: "快速切换文档 / 命令面板", defaults: []editor.Combo{combo(ui.Cmd, ui.KeyP), combo(ui.Cmd, ui.KeyK)}},
	{id: "project-search", label: "同目录搜索和替换", defaults: []editor.Combo{combo(ui.Cmd|ui.Shift, ui.KeyF)}},
	{id: "new-doc", label: "新建文档", defaults: []editor.Combo{combo(ui.Cmd, ui.KeyN)}},
	{id: "new-window", label: "新建窗口", defaults: []editor.Combo{combo(ui.Cmd|ui.Shift, ui.KeyN)}},
	{id: "close-window", label: "关闭窗口", defaults: []editor.Combo{combo(ui.Cmd, ui.KeyW)}},
	{id: "open-file", label: "打开文档…", defaults: []editor.Combo{combo(ui.Cmd, ui.KeyO)}},
	{id: "save", label: "保存", defaults: []editor.Combo{combo(ui.Cmd, ui.KeyS)}},
	{id: "save-as", label: "另存为…", defaults: []editor.Combo{combo(ui.Cmd|ui.Shift, ui.KeyS)}},
	{id: "back", label: "后退", defaults: []editor.Combo{combo(ui.Alt, ui.KeyLeft), combo(ui.Cmd, ui.KeyBracketLeft)}},
	{id: "forward", label: "前进", defaults: []editor.Combo{combo(ui.Alt, ui.KeyRight), combo(ui.Cmd, ui.KeyBracketRight)}},
	{id: "reload", label: "从磁盘重新载入", defaults: []editor.Combo{combo(ui.Cmd, ui.KeyR)}},
	{id: "focus", label: "专注模式", defaults: []editor.Combo{combo(0, ui.KeyF8), combo(ui.Cmd|ui.Shift, ui.KeyEnter)}},
	{id: "typewriter", label: "打字机模式", defaults: []editor.Combo{combo(0, ui.KeyF9)}},
	{id: "status-bar", label: "显示/隐藏状态栏", defaults: []editor.Combo{combo(ui.Cmd|ui.Alt, ui.KeyB)}},
	{id: "full-width", label: "切换全宽显示", defaults: []editor.Combo{combo(ui.Cmd|ui.Alt, ui.KeyP)}},
	{id: "zoom-in", label: "放大页面", defaults: zoomInDefaults()},
	{id: "zoom-out", label: "缩小页面", defaults: []editor.Combo{combo(ui.Cmd, ui.KeyMinus)}},
	{id: "zoom-reset", label: "重置页面缩放", defaults: []editor.Combo{combo(ui.Cmd, ui.Key0)}},
	{id: "export-pdf", label: "导出 PDF", defaults: []editor.Combo{combo(ui.Cmd|ui.Shift, ui.KeyE)}},
	{id: "settings", label: "设置", defaults: []editor.Combo{combo(ui.Cmd, ui.KeyComma)}},

	// Editor formatting & navigation commands (Typora Ctrl+1..6 headings by default).
	{id: "bold", label: "粗体", editor: true},
	{id: "italic", label: "斜体", editor: true},
	{id: "underline", label: "下划线", editor: true},
	{id: "strike", label: "删除线", editor: true},
	{id: "code", label: "行内代码", editor: true},
	{id: "clear-format", label: "清除样式", editor: true},
	{id: "copy-plain", label: "复制为纯文本", editor: true},
	{id: "heading-0", label: "正文", defaults: []editor.Combo{combo(ui.Cmd|ui.Alt, ui.Key0)}, editor: true},
	{id: "heading-1", label: "标题 1", defaults: []editor.Combo{combo(ui.Cmd, ui.Key1)}, editor: true},
	{id: "heading-2", label: "标题 2", defaults: []editor.Combo{combo(ui.Cmd, ui.Key2)}, editor: true},
	{id: "heading-3", label: "标题 3", defaults: []editor.Combo{combo(ui.Cmd, ui.Key3)}, editor: true},
	{id: "heading-4", label: "标题 4", defaults: []editor.Combo{combo(ui.Cmd, ui.Key4)}, editor: true},
	{id: "heading-5", label: "标题 5", defaults: []editor.Combo{combo(ui.Cmd, ui.Key5)}, editor: true},
	{id: "heading-6", label: "标题 6", defaults: []editor.Combo{combo(ui.Cmd, ui.Key6)}, editor: true},
	{id: "find", label: "查找", editor: true},
	{id: "replace", label: "查找和替换", editor: true},
	{id: "newline", label: "在下方新建段落", editor: true},
	{id: "move-line-up", label: "上移行", editor: true},
	{id: "move-line-down", label: "下移行", editor: true},
}

func init() {
	defaults := editor.DefaultBindings()
	for i, b := range bindings {
		if b.editor && len(b.defaults) == 0 {
			if c, ok := defaults[b.id]; ok {
				bindings[i].defaults = []editor.Combo{c}
			}
		}
	}
}

const unboundKey = "none"

func bindingOf(id string) (binding, bool) {
	for _, b := range bindings {
		if b.id == id {
			return b, true
		}
	}
	return binding{}, false
}

func (a *App) combos(id string) []editor.Combo {
	if a.prefs != nil {
		if raw, ok := a.prefs.Keys[id]; ok {
			if c, ok := editor.ParseCombo(raw); ok {
				return []editor.Combo{c}
			}
			return nil
		}
	}
	b, _ := bindingOf(id)
	return b.defaults
}

func (a *App) shortcutGeneration() uint64 {
	if a.shortcutRevision == nil {
		a.shortcutRevision = ui.NewSignal(a.keyGen)
	}
	return a.shortcutRevision.Get()
}

func (a *App) bindingsChanged() {
	a.keyGen++
	a.keysCacheValid = false
	if a.shortcutRevision != nil {
		a.shortcutRevision.Set(a.keyGen)
	}
	a.optionsRevision++
	a.modelChanged()
}

func (a *App) commandShortcut(id string, run func()) {
	for _, k := range a.combos(id) {
		ui.Shortcut(k.Mods, k.Key, func() {
			if a.recording == "" {
				run()
				a.modelChanged()
			}
		})
	}
}

func (a *App) keyLabel(id string) string {
	var parts []string
	for _, k := range a.combos(id) {
		parts = append(parts, k.Label())
	}
	return strings.Join(parts, " / ")
}

func (a *App) withKey(tip, id string) string {
	if k := a.keyLabel(id); k != "" {
		first, _, _ := strings.Cut(k, " / ")
		return i18n.T(tip) + " (" + first + ")"
	}
	return i18n.T(tip)
}

func (a *App) menuKey(item *editor.PopupItem, id string) *editor.PopupItem {
	if ks := a.combos(id); len(ks) > 0 {
		item.Shortcut(ks[0].Mods, ks[0].Key)
	}
	return item
}

func (a *App) ensureKeyCache() {
	n := 0
	if a.prefs != nil {
		n = len(a.prefs.Keys)
	}
	if a.keysCacheValid && a.keysCachePrefs == a.prefs && a.keysCacheGen == a.keyGen && a.keysCacheLen == n {
		return
	}
	eb := make(map[string]editor.Combo, 16)
	for _, b := range bindings {
		if !b.editor {
			continue
		}
		ks := a.combos(b.id)
		if a.prefs != nil {
			if _, ok := a.prefs.Keys[b.id]; ok {
				if len(ks) == 0 {
					eb[b.id] = editor.Combo{}
				} else {
					eb[b.id] = ks[0]
				}
				continue
			}
		}
		if len(ks) > 0 {
			eb[b.id] = ks[0]
		}
	}
	var reserved []editor.Combo
	for _, b := range bindings {
		if b.editor {
			continue
		}
		reserved = append(reserved, a.combos(b.id)...)
	}
	a.cachedEditorBindings = eb
	a.cachedReserved = reserved
	a.keysCachePrefs = a.prefs
	a.keysCacheGen = a.keyGen
	a.keysCacheLen = n
	a.keysCacheValid = true
}

func (a *App) editorBindings() map[string]editor.Combo {
	a.ensureKeyCache()
	return a.cachedEditorBindings
}

func (a *App) reservedKeys() []editor.Combo {
	a.ensureKeyCache()
	return a.cachedReserved
}

func (a *App) setKeyBinding(id string, c editor.Combo) {
	if a.prefs == nil {
		return
	}
	if a.prefs.Keys == nil {
		a.prefs.Keys = make(map[string]string)
	}
	if c.Key == 0 {
		a.prefs.Keys[id] = unboundKey
	} else {
		a.prefs.Keys[id] = c.String()
	}
	a.bindingsChanged()
	a.saveKeyPrefs()
}

func (a *App) resetKeyBinding(id string) {
	if a.prefs == nil {
		return
	}
	if id == "" {
		a.prefs.Keys = nil
	} else {
		delete(a.prefs.Keys, id)
	}
	a.bindingsChanged()
	a.saveKeyPrefs()
}
