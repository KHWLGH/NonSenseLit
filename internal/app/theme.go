package app

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"time"

	"github.com/KHWLGH/NonSenseLit/internal/editor"
	"github.com/KHWLGH/NonSenseLit/internal/prefs"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// NonSenseLit editorial aesthetic tokens: crisp monochrome paper-and-ink
// surfaces punctuated by cobalt-blue accents, paired with dry ash-newsprint
// and pure-monochrome matte graphite dark mode.

var (
	white = style.RGB(255, 255, 255)
	black = style.RGB(0, 0, 0)
)

const styleConfigPollInterval = 1500 * time.Millisecond

// zinePalette holds surface, border, and ink colors for the flat Typora shell.
type zinePalette struct {
	id   string
	dark bool

	paper         style.Color
	sidebarBg     style.Color
	topBarBg      style.Color
	statusBarBg   style.Color
	surface       style.Color
	surfaceHover  style.Color
	surfaceActive style.Color
	border        style.Color
	hairline      style.Color
	text          style.Color
	textMuted     style.Color
	textSubtle    style.Color
	accent        style.Color
	accentSoft    style.Color
	accentText    style.Color
	danger        style.Color
	dangerSoft    style.Color
	dangerFill    style.Color
	dangerText    style.Color
	success       style.Color
	warning       style.Color
	selection     style.Color
	modalBg       style.Color
	modalShellBg  style.Color
	modalScrim    style.Color
	shadow        style.Color
	kbdBg         style.Color
	kbdBorder     style.Color
	switchOffBg   style.Color
}

type themeSpec struct {
	id     string
	label  string
	descZH string
	descEN string
	pal    zinePalette
}

func themePalette(id string) zinePalette {
	switch prefs.NormalizeTheme(id) {
	case prefs.ThemeMidnight:
		// Deep ink-black dark mode with electric cobalt accents (WCAG AA >= 4.5:1 with white text).
		acc := style.Hex("#426AEF")
		return zinePalette{
			id:            prefs.ThemeMidnight,
			dark:          true,
			paper:         style.Hex("#0D0E11"),
			sidebarBg:     style.Hex("#08090C"),
			topBarBg:      style.Hex("#0D0E11"),
			statusBarBg:   style.Hex("#0D0E11"),
			surface:       style.Hex("#16181E"),
			surfaceHover:  white.Alpha(0.068),
			surfaceActive: white.Alpha(0.115),
			border:        style.Hex("#262933"),
			hairline:      white.Alpha(0.10),
			text:          style.Hex("#EFEFF3"),
			textMuted:     style.Hex("#9397A5"),
			textSubtle:    style.Hex("#636877"),
			accent:        acc,
			accentSoft:    acc.Alpha(0.17),
			accentText:    white,
			danger:        style.Hex("#F26868"),
			dangerSoft:    style.Hex("#EF4444").Alpha(0.16),
			dangerFill:    style.Hex("#C42B1C"),
			dangerText:    white,
			success:       style.Hex("#4AD388"),
			warning:       style.Hex("#F4BC41"),
			selection:     acc.Alpha(0.28),
			modalBg:       style.Hex("#121419"),
			modalShellBg:  style.Hex("#0A0B0E"),
			modalScrim:    black.Alpha(0.64),
			shadow:        black.Alpha(0.58),
			kbdBg:         white.Alpha(0.08),
			kbdBorder:     white.Alpha(0.15),
			switchOffBg:   style.Hex("#2A2E3A"),
		}
	case prefs.ThemeNewsprint:
		// Dry ash-newsprint low-glare paper with charcoal ink and proofreader's red pencil.
		acc := style.Hex("#B83428")
		return zinePalette{
			id:            prefs.ThemeNewsprint,
			dark:          false,
			paper:         style.Hex("#EFECE3"),
			sidebarBg:     style.Hex("#E5E1D6"),
			topBarBg:      style.Hex("#EFECE3"),
			statusBarBg:   style.Hex("#EFECE3"),
			surface:       style.Hex("#E2DDD1"),
			surfaceHover:  style.RGBA(30, 29, 26, 0.055),
			surfaceActive: style.RGBA(30, 29, 26, 0.095),
			border:        style.Hex("#CECAC0"),
			hairline:      style.RGBA(30, 29, 26, 0.12),
			text:          style.Hex("#1E1D1A"),
			textMuted:     style.Hex("#666259"),
			textSubtle:    style.Hex("#8D887D"),
			accent:        acc,
			accentSoft:    acc.Alpha(0.11),
			accentText:    white,
			danger:        style.Hex("#C53030"),
			dangerSoft:    style.Hex("#DC2626").Alpha(0.10),
			dangerFill:    style.Hex("#C53030"),
			dangerText:    white,
			success:       style.Hex("#2A7B52"),
			warning:       style.Hex("#B27218"),
			selection:     acc.Alpha(0.20),
			modalBg:       style.Hex("#F5F2EA"),
			modalShellBg:  style.Hex("#EAE6DB"),
			modalScrim:    style.RGBA(24, 22, 18, 0.34),
			shadow:        style.RGBA(24, 22, 18, 0.18),
			kbdBg:         style.Hex("#E6E1D4"),
			kbdBorder:     style.Hex("#CBC5B6"),
			switchOffBg:   style.Hex("#C9C3B6"),
		}
	case prefs.ThemeGraphite:
		// Matte pencil-graphite dark monochrome (achromatic silver inversion, zero hue).
		acc := style.Hex("#E6E8EE")
		return zinePalette{
			id:            prefs.ThemeGraphite,
			dark:          true,
			paper:         style.Hex("#1D1E22"),
			sidebarBg:     style.Hex("#16171B"),
			topBarBg:      style.Hex("#1D1E22"),
			statusBarBg:   style.Hex("#1D1E22"),
			surface:       style.Hex("#26282E"),
			surfaceHover:  white.Alpha(0.065),
			surfaceActive: white.Alpha(0.115),
			border:        style.Hex("#343740"),
			hairline:      white.Alpha(0.105),
			text:          style.Hex("#E2E4E9"),
			textMuted:     style.Hex("#969AA5"),
			textSubtle:    style.Hex("#6C707C"),
			accent:        acc,
			accentSoft:    acc.Alpha(0.13),
			accentText:    style.Hex("#111215"),
			danger:        style.Hex("#EC7070"),
			dangerSoft:    style.Hex("#EF4444").Alpha(0.15),
			dangerFill:    style.Hex("#C42B1C"),
			dangerText:    white,
			success:       style.Hex("#63CF95"),
			warning:       style.Hex("#EBC058"),
			selection:     acc.Alpha(0.22),
			modalBg:       style.Hex("#222429"),
			modalShellBg:  style.Hex("#18191D"),
			modalScrim:    black.Alpha(0.56),
			shadow:        black.Alpha(0.48),
			kbdBg:         white.Alpha(0.08),
			kbdBorder:     white.Alpha(0.16),
			switchOffBg:   style.Hex("#393C46"),
		}
	default:
		// Bungaku (default): crisp cool-white paper + carbon ink + cobalt-blue accent.
		acc := style.Hex("#264BD9")
		return zinePalette{
			id:            prefs.ThemeBungaku,
			dark:          false,
			paper:         style.Hex("#FAFBFC"),
			sidebarBg:     style.Hex("#F2F3F6"),
			topBarBg:      style.Hex("#FAFBFC"),
			statusBarBg:   style.Hex("#FAFBFC"),
			surface:       style.Hex("#EAECEF"),
			surfaceHover:  style.RGBA(16, 17, 20, 0.055),
			surfaceActive: style.RGBA(16, 17, 20, 0.095),
			border:        style.Hex("#D8DCE4"),
			hairline:      style.RGBA(16, 17, 20, 0.115),
			text:          style.Hex("#101114"),
			textMuted:     style.Hex("#5C606B"),
			textSubtle:    style.Hex("#8B909E"),
			accent:        acc,
			accentSoft:    acc.Alpha(0.10),
			accentText:    white,
			danger:        style.Hex("#C82829"),
			dangerSoft:    style.Hex("#DC2626").Alpha(0.10),
			dangerFill:    style.Hex("#C82829"),
			dangerText:    white,
			success:       style.Hex("#1A7F4B"),
			warning:       style.Hex("#B86B00"),
			selection:     acc.Alpha(0.17),
			modalBg:       white,
			modalShellBg:  style.Hex("#F3F4F7"),
			modalScrim:    style.RGBA(11, 12, 16, 0.34),
			shadow:        style.RGBA(11, 12, 16, 0.18),
			kbdBg:         style.Hex("#ECEEF2"),
			kbdBorder:     style.Hex("#CFD4DD"),
			switchOffBg:   style.Hex("#CDD1DB"),
		}
	}
}

var themeSpecs = []themeSpec{
	{id: prefs.ThemeBungaku, label: "Bungaku", descZH: "冷白纸墨 · 钴蓝点缀", descEN: "Cool White · Cobalt Ink", pal: themePalette(prefs.ThemeBungaku)},
	{id: prefs.ThemeMidnight, label: "Midnight", descZH: "反色暗幕 · 电光蓝", descEN: "Ink Black · Electric Blue", pal: themePalette(prefs.ThemeMidnight)},
	{id: prefs.ThemeNewsprint, label: "Newsprint", descZH: "旧刊新闻纸 · 校对红", descEN: "Ash Newsprint · Crimson", pal: themePalette(prefs.ThemeNewsprint)},
	{id: prefs.ThemeGraphite, label: "Graphite", descZH: "石墨铅灰 · 纯粹黑白", descEN: "Matte Graphite · Monochrome", pal: themePalette(prefs.ThemeGraphite)},
}

// separator is used by windowframe_linux.go and throughout chrome hairlines.
func separator(t *ui.Theme) style.Color {
	if t != nil && t.Dark {
		return white.Alpha(0.11)
	}
	return black.Alpha(0.10)
}

func hoverFill(t *ui.Theme) style.Color {
	if t != nil && t.Dark {
		return white.Alpha(0.075)
	}
	return black.Alpha(0.05)
}

// relativeLuminance returns the WCAG 2.1 sRGB relative luminance (0..1) of c.
func relativeLuminance(c style.Color) float64 {
	lin := func(ch uint8) float64 {
		v := float64(ch) / 255.0
		if v <= 0.04045 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(c.R) + 0.7152*lin(c.G) + 0.0722*lin(c.B)
}

// contrastOn picks crisp dark ink or pure white to guarantee legible contrast on bg.
func contrastOn(bg style.Color) style.Color {
	if relativeLuminance(bg) > 0.42 {
		return style.Hex("#111215")
	}
	return white
}

func primaryHoverBg(pal zinePalette) style.Color {
	return pal.accent.Mix(black, 0.12)
}

func captionCloseColors(t *ui.Theme, pressed bool) (bg, fg style.Color) {
	fill := style.Hex("#C82829")
	if t != nil && t.Dark {
		fill = style.Hex("#C42B1C")
	}
	if pressed {
		return fill.Mix(black, 0.14), white
	}
	return fill, white
}

func styleColor(raw string) (style.Color, bool) {
	c, ok := prefs.ParseColor(raw)
	if !ok {
		return style.Color{}, false
	}
	return style.RGBA(c.R, c.G, c.B, float32(c.A)/255), true
}

func buildUITheme(themeID string, cfg *prefs.StyleConfig) *ui.Theme {
	pal := themePalette(themeID)
	var t ui.Theme
	if pal.dark {
		t = *ui.DarkTheme()
	} else {
		t = *ui.LightTheme()
	}
	t.Dark = pal.dark
	t.Font = "system-ui"
	t.Radius = 6
	t.Background = pal.paper
	t.Surface = pal.surface
	t.SurfaceHover = pal.surfaceHover
	t.SurfacePressed = pal.surfaceActive
	t.Border = pal.border
	t.Text = pal.text
	t.TextMuted = pal.textMuted
	t.Accent = pal.accent
	t.AccentHover = primaryHoverBg(pal)
	t.AccentPressed = pal.accent.Mix(black, 0.18)
	t.AccentText = pal.accentText
	t.Danger = pal.danger
	t.Warning = pal.warning
	t.Success = pal.success
	t.Selection = pal.selection
	t.Focus = pal.accent.Alpha(0.55)

	if cfg != nil {
		sc := cfg.Light
		selAlpha := float32(0.18)
		if pal.dark {
			sc = cfg.Dark
			selAlpha = 0.28
		}
		if col, ok := styleColor(sc.Paper); ok {
			t.Background = col
		}
		if col, ok := styleColor(sc.Text); ok {
			t.Text = col
		}
		if col, ok := styleColor(sc.Muted); ok {
			t.TextMuted = col
		}
		if col, ok := styleColor(sc.Accent); ok {
			t.Accent = col
			t.AccentHover = col.Mix(black, 0.12)
			t.AccentPressed = col.Mix(black, 0.18)
			t.AccentText = contrastOn(col)
			t.Focus = col.Alpha(0.55)
			t.Selection = col.Alpha(selAlpha)
		}
		if col, ok := styleColor(sc.TableLine); ok {
			t.Border = col
		}
	}
	return &t
}

func buildPageStyle(themeID string, cfg *prefs.StyleConfig) editor.Page {
	pal := themePalette(themeID)
	var p editor.Page
	if pal.dark {
		p = darkPageStyle(pal)
	} else {
		p = lightPageStyle(pal)
	}
	p.MenuAccent = pal.accent
	if cfg == nil {
		return p
	}
	if cfg.BoldWeight > 0 {
		p.BoldWeight = cfg.BoldWeight
	}
	if cfg.HeadingWeight > 0 {
		p.HeadingWeight = cfg.HeadingWeight
	}
	if cfg.TableAlign != "" {
		p.TableAlign = cfg.TableAlign
	}
	if cfg.TableHeaderAlign != "" {
		p.TableHeaderAlign = cfg.TableHeaderAlign
	}
	if cfg.TableHeaderWeight > 0 {
		p.TableHeaderWeight = cfg.TableHeaderWeight
	}
	sc := cfg.Light
	if pal.dark {
		sc = cfg.Dark
	}
	if col, ok := styleColor(sc.Paper); ok && col.A == 255 {
		p.Popover = col
	}
	if col, ok := styleColor(sc.Muted); ok {
		p.Caption = col
	}
	if col, ok := styleColor(sc.HeadingText); ok {
		p.HeadingText = col
	}
	if col, ok := styleColor(sc.BoldText); ok {
		p.BoldText = col
	}
	if col, ok := styleColor(sc.Accent); ok {
		p.Marker = col
		p.CodeHover = col
		p.MenuAccent = col
		pillAlpha := float32(0.14)
		if pal.dark {
			pillAlpha = 0.22
		}
		p.CodeCard.ActivePillFill = col.Alpha(pillAlpha)
		p.CodeCard.ActivePillInk = col
	}
	if col, ok := styleColor(sc.TableHeader); ok {
		p.TableHeader = col
	}
	if col, ok := styleColor(sc.TableHeaderText); ok {
		p.TableHeaderText = col
	}
	if col, ok := styleColor(sc.TableLine); ok {
		p.TableLine = col
	}
	if col, ok := styleColor(sc.TableStripe); ok {
		p.TableStripe = col
	}
	if col, ok := styleColor(sc.Highlight); ok {
		p.HighlightDefault = col
	}
	for k, v := range sc.Highlights {
		if col, ok := styleColor(v); ok {
			p.Highlights[k] = col
		}
	}
	for k, v := range sc.TextColors {
		if col, ok := styleColor(v); ok {
			p.TextColors[k] = col
		}
	}
	for k, v := range sc.CellFills {
		if col, ok := styleColor(v); ok {
			p.CellFills[k] = col
		}
	}
	codeOverridden := false
	if col, ok := styleColor(sc.CodeFill); ok {
		p.CodeFill = col
		codeOverridden = true
	}
	if col, ok := styleColor(sc.CodeBorder); ok {
		p.CodeBorder = col
		codeOverridden = true
	}
	if col, ok := styleColor(sc.CodeText); ok {
		p.CodeText = col
		codeOverridden = true
	}
	if codeOverridden {
		if pal.dark {
			p.CodeCard.HeaderFill = p.CodeFill.Mix(white, 0.035)
			p.CodeCard.HeaderDivider = p.CodeBorder
			p.CodeCard.BorderHover = p.CodeBorder.Mix(white, 0.18)
			p.CodeCard.HeaderInk = p.CodeText.Alpha(0.84)
			p.CodeCard.HeaderMuted = p.CodeText.Alpha(0.58)
			p.CodeCard.LineNumber = p.CodeText.Alpha(0.38)
			p.CodeCard.DotRest = p.CodeBorder.Mix(white, 0.12)
		} else {
			p.CodeCard.HeaderFill = p.CodeFill.Mix(black, 0.032)
			p.CodeCard.HeaderDivider = p.CodeBorder
			p.CodeCard.BorderHover = p.CodeBorder.Mix(p.CodeText, 0.22)
			p.CodeCard.HeaderInk = p.CodeText.Alpha(0.78)
			p.CodeCard.HeaderMuted = p.CodeText.Alpha(0.55)
			p.CodeCard.LineNumber = p.CodeText.Alpha(0.42)
			p.CodeCard.DotRest = p.CodeBorder.Mix(p.CodeText, 0.14)
		}
	}
	if col, ok := styleColor(sc.InlineCodeFill); ok {
		p.InlineFill = col
	}
	if col, ok := styleColor(sc.InlineCodeText); ok {
		p.InlineText = col
	}
	if col, ok := styleColor(sc.InlineTexFill); ok {
		p.InlineTexFill = col
	}
	if col, ok := styleColor(sc.TexBlockFill); ok {
		p.TexBlockFill = col
	}
	if col, ok := styleColor(sc.QuoteBar); ok {
		p.QuoteBar = col
	}
	return p
}

func lightPageStyle(pal zinePalette) editor.Page {
	codeBg := pal.paper.Mix(black, 0.028)
	codeHdr := pal.paper.Mix(black, 0.048)
	codeBdr := pal.border
	return editor.Page{
		VellumMenu:  true,
		ImageShadow: style.Hex("#00000014"),
		MathBorder:  pal.border,
		MathShadow:  style.Hex("#0000001A"),
		Marker:      pal.accent,
		Caption:     pal.textMuted,
		Placeholder: pal.textSubtle,
		TaskBorder:  pal.text.Alpha(0.32),
		TaskDone:    pal.textMuted.Alpha(0.75),
		QuoteBar:    pal.accent.Alpha(0.68),
		Rule:        pal.border,
		CodeFill:    codeBg,
		CodeBorder:  codeBdr,
		CodeText:    pal.text,
		CodeHover:   pal.accent,
		CodeCard: editor.CodeCardStyle{
			HideWindowDots: true,
			Shadow:         style.Hex("#0F172A05"),
			InnerRim:       white.Alpha(0.65),
			BorderHover:    pal.text.Alpha(0.22),
			HeaderFill:     codeHdr,
			HeaderDivider:  pal.hairline,
			HeaderInk:      pal.text.Alpha(0.76),
			HeaderMuted:    pal.textMuted,
			PillFill:       pal.text.Alpha(0.045),
			PillHover:      pal.text.Alpha(0.085),
			ActivePillFill: pal.accent.Alpha(0.12),
			ActivePillInk:  pal.accent,
			BadgeFill:      pal.text.Alpha(0.06),
			CopiedFill:     style.Hex("#16A34A18"),
			CopiedInk:      style.Hex("#15803D"),
			DotRest:        pal.text.Alpha(0.18),
			DotClose:       style.Hex("#FF5F56"),
			DotMinimize:    style.Hex("#FFBD2E"),
			DotExpand:      style.Hex("#27C93F"),
			DotRim:         black.Alpha(0.08),
			LineNumber:     pal.textSubtle,
			PreviewHover:   pal.text.Alpha(0.045),
		},
		InlineFill:   pal.surface,
		InlineText:   pal.text,
		TableLine:    pal.border,
		TableHeader:  pal.surface,
		Hover:        pal.surfaceHover,
		TurnActive:   pal.accentSoft,
		BarFill:      pal.surface,
		BarHover:     pal.border,
		BarSelected:  pal.accent.Alpha(0.24),
		CellSelected: pal.accent.Alpha(0.10),
		Danger:       pal.danger,
		DangerCell:   style.Hex("#FEF0F0"),
		OnMarker:     white,
		CellFills: map[string]style.Color{
			"light-gray": style.Hex("#F5F6F7E6"), "light-red": style.Hex("#FEF1F1"), "light-orange": style.Hex("#FFF5EB"),
			"light-yellow": style.Hex("#FEFFF0"), "light-green": style.Hex("#F0FBEF"), "light-blue": style.Hex("#F0F4FF"),
			"light-purple": style.Hex("#F6F1FE"), "medium-gray": style.Hex("#F2F3F5"), "gray": style.Hex("#EFF0F1"),
			"red": style.Hex("#FDE2E2"), "orange": style.Hex("#FEEAD2"), "yellow": style.Hex("#FFFFCC"), "green": style.Hex("#D9F5D6"),
			"blue": style.Hex("#E1EAFF"), "purple": style.Hex("#ECE2FE"),
		},
		FindMatch:   style.Hex("#FFE866B8"),
		FindCurrent: style.Hex("#F59E0B"),
		TextColors: map[string]style.Color{
			"gray": style.Hex("#7E8390"), "red": style.Hex("#C22F28"), "orange": style.Hex("#D46B08"), "yellow": style.Hex("#B8860B"),
			"green": style.Hex("#1A7F4B"), "blue": style.Hex("#264BD9"), "purple": style.Hex("#6333D6"),
		},
		Highlights: map[string]style.Color{
			"light-gray": style.Hex("#ECEBE7"), "light-red": style.Hex("#FBBFBC"), "light-orange": style.Hex("#FED4A4CC"),
			"light-yellow": style.Hex("#FFF37ACC"), "light-green": style.Hex("#B7EDB1CC"), "light-blue": style.Hex("#BACEFDB3"),
			"light-purple": style.Hex("#CDB2FAB3"), "medium-gray": style.Hex("#DEE0E3CC"), "gray": style.Hex("#BBBFC4"),
			"red": style.Hex("#F76964"), "orange": style.Hex("#FFA53D"), "yellow": style.Hex("#FFE928"), "green": style.Hex("#62D256"),
			"blue": style.Hex("#4B7BFF52"), "purple": style.Hex("#935AF658"),
		},
		Popover: pal.modalBg,
		Tints: map[string]style.Color{
			"blue": style.Hex("#2563EB"), "indigo": style.Hex("#4F46E5"), "green": style.Hex("#16A34A"),
			"orange": style.Hex("#EA580C"), "teal": style.Hex("#0D9488"), "yellow": style.Hex("#CA8A04"), "wathet": style.Hex("#0284C7"),
		},
		Tokens: editor.CodeTokens{
			Comment:   style.Hex("#7E8591"),
			Keyword:   pal.accent,
			String:    style.Hex("#196E47"),
			Number:    style.Hex("#6333D6"),
			Type:      style.Hex("#1D3F73"),
			Function:  style.Hex("#5B34B8"),
			Constant:  style.Hex("#A8590C"),
			Decorator: style.Hex("#B2235D"),
			Operator:  style.Hex("#525866"),
		},
		Callouts: map[string]editor.Callout{
			"":       {Fill: style.Hex("#F0F4FF"), Border: style.Hex("#BACEFD"), Icon: style.Hex("#1D4ED8")},
			"green":  {Fill: style.Hex("#F0FBEF"), Border: style.Hex("#B7EDB1"), Icon: style.Hex("#1D7A46")},
			"purple": {Fill: style.Hex("#F6F1FE"), Border: style.Hex("#CDB2FA"), Icon: style.Hex("#6D28D9")},
			"yellow": {Fill: style.Hex("#FFF7EB"), Border: style.Hex("#FED4A4"), Icon: style.Hex("#D97706")},
			"red":    {Fill: style.Hex("#FEF2F2"), Border: style.Hex("#FECACA"), Icon: style.Hex("#C93B2B")},
		},
	}
}

func darkPageStyle(pal zinePalette) editor.Page {
	codeFill := pal.paper.Mix(black, 0.24)
	codeHdr := pal.paper.Mix(white, 0.032)
	codeBdr := pal.border
	tokens := editor.CodeTokens{
		Comment:   style.Hex("#6E7484"),
		Keyword:   style.Hex("#799BFF"),
		String:    style.Hex("#6EE0A8"),
		Number:    style.Hex("#C9A6FF"),
		Type:      style.Hex("#8CC2FF"),
		Function:  style.Hex("#B69CFF"),
		Constant:  style.Hex("#F5B06B"),
		Decorator: style.Hex("#F27DB4"),
		Operator:  style.Hex("#9EA4B4"),
	}
	if pal.id == prefs.ThemeGraphite {
		tokens = editor.CodeTokens{
			Comment:   style.Hex("#747885"),
			Keyword:   style.Hex("#ECEEF4"),
			String:    style.Hex("#93C9A8"),
			Number:    style.Hex("#C2B8E0"),
			Type:      style.Hex("#A8BEE0"),
			Function:  style.Hex("#D4D7E2"),
			Constant:  style.Hex("#DFBA8A"),
			Decorator: style.Hex("#D69FB8"),
			Operator:  style.Hex("#9FA3B0"),
		}
	}
	return editor.Page{
		VellumMenu:  true,
		ImageShadow: style.Hex("#00000033"),
		MathBorder:  pal.border,
		MathShadow:  style.Hex("#00000059"),
		Marker:      pal.accent,
		Caption:     pal.textMuted,
		Placeholder: pal.textSubtle,
		TaskBorder:  white.Alpha(0.32),
		TaskDone:    pal.textMuted,
		QuoteBar:    pal.accent.Alpha(0.72),
		Rule:        white.Alpha(0.14),
		CodeFill:    codeFill,
		CodeBorder:  codeBdr,
		CodeText:    pal.text,
		CodeHover:   pal.accent,
		CodeCard: editor.CodeCardStyle{
			HideWindowDots: true,
			Shadow:         style.Hex("#00000036"),
			InnerRim:       white.Alpha(0.06),
			BorderHover:    codeBdr.Mix(white, 0.16),
			HeaderFill:     codeHdr,
			HeaderDivider:  pal.hairline,
			HeaderInk:      pal.text.Alpha(0.84),
			HeaderMuted:    pal.textMuted,
			PillFill:       white.Alpha(0.05),
			PillHover:      white.Alpha(0.10),
			ActivePillFill: pal.accent.Alpha(0.20),
			ActivePillInk:  pal.accent,
			BadgeFill:      white.Alpha(0.08),
			CopiedFill:     style.Hex("#22C55E24"),
			CopiedInk:      style.Hex("#4ADE80"),
			DotRest:        codeBdr.Mix(white, 0.12),
			DotClose:       style.Hex("#FF5F56"),
			DotMinimize:    style.Hex("#FFBD2E"),
			DotExpand:      style.Hex("#27C93F"),
			DotRim:         white.Alpha(0.10),
			LineNumber:     pal.textSubtle,
			PreviewHover:   white.Alpha(0.05),
		},
		InlineFill:   pal.surface,
		InlineText:   pal.text,
		TableLine:    pal.border,
		TableHeader:  pal.surface,
		Hover:        pal.surfaceHover,
		TurnActive:   pal.accentSoft,
		BarFill:      pal.surface,
		BarHover:     pal.border,
		BarSelected:  pal.accent.Alpha(0.36),
		CellSelected: pal.accent.Alpha(0.18),
		Danger:       pal.danger,
		DangerCell:   style.Hex("#4A2627"),
		OnMarker:     pal.accentText,
		CellFills: map[string]style.Color{
			"light-gray": white.Alpha(0.05), "light-red": style.Hex("#3B2527"), "light-orange": style.Hex("#3B2D21"),
			"light-yellow": style.Hex("#37341F"), "light-green": style.Hex("#22342A"), "light-blue": style.Hex("#222D44"),
			"light-purple": style.Hex("#2E2640"), "medium-gray": white.Alpha(0.08), "gray": white.Alpha(0.12),
			"red": style.Hex("#572B2C"), "orange": style.Hex("#573D22"), "yellow": style.Hex("#545023"), "green": style.Hex("#264D2D"),
			"blue": style.Hex("#253D6B"), "purple": style.Hex("#3D2E63"),
		},
		FindMatch:   style.Hex("#FFE92859"),
		FindCurrent: style.Hex("#D97706"),
		TextColors: map[string]style.Color{
			"gray": style.Hex("#9A9CA8"), "red": style.Hex("#F87171"), "orange": style.Hex("#FB923C"), "yellow": style.Hex("#FACC15"),
			"green": style.Hex("#4ADE80"), "blue": style.Hex("#6B91FF"), "purple": style.Hex("#C084FC"),
		},
		Highlights: map[string]style.Color{
			"light-gray": white.Alpha(0.10), "light-red": style.Hex("#F7696440"), "light-orange": style.Hex("#FFA53D40"),
			"light-yellow": style.Hex("#FFE92840"), "light-green": style.Hex("#62D25640"), "light-blue": style.Hex("#4E83FD47"),
			"light-purple": style.Hex("#935AF647"), "medium-gray": white.Alpha(0.18), "gray": white.Alpha(0.28),
			"red": style.Hex("#F7696480"), "orange": style.Hex("#FFA53D80"), "yellow": style.Hex("#FFE92873"), "green": style.Hex("#62D25680"),
			"blue": style.Hex("#4E83FD80"), "purple": style.Hex("#935AF680"),
		},
		Popover: pal.modalBg,
		Tints: map[string]style.Color{
			"blue": style.Hex("#6B91FF"), "indigo": style.Hex("#818CF8"), "green": style.Hex("#4ADE80"),
			"orange": style.Hex("#FB923C"), "teal": style.Hex("#2DD4BF"), "yellow": style.Hex("#FACC15"), "wathet": style.Hex("#38BDF8"),
		},
		Tokens: tokens,
		Callouts: map[string]editor.Callout{
			"":       {Fill: style.Hex("#1A2338"), Border: style.Hex("#2D4270"), Icon: style.Hex("#6B91FF")},
			"green":  {Fill: style.Hex("#1C2F24"), Border: style.Hex("#2B5438"), Icon: style.Hex("#4ADE80")},
			"purple": {Fill: style.Hex("#282138"), Border: style.Hex("#46366B"), Icon: style.Hex("#C084FC")},
			"yellow": {Fill: style.Hex("#32261A"), Border: style.Hex("#5F4222"), Icon: style.Hex("#FB923C")},
			"red":    {Fill: style.Hex("#361F22"), Border: style.Hex("#633034"), Icon: style.Hex("#F87171")},
		},
	}
}

// styleConfigState polls optional style.json inside UserConfigDir/NonSenseLit.
type styleConfigState struct {
	loaded      bool
	lastCheck   time.Time
	cancelPoll  func()
	loadedPath  string
	modNano     int64
	size        int64
	exists      bool
	errModNano  int64
	errSize     int64
	active      *prefs.StyleConfig
	cachedID    string
	cachedFile  *prefs.StyleConfig
	cachedTheme *ui.Theme
	cachedPage  editor.Page
}

func (a *App) styleConfigPath() string {
	if a.cfg.ConfigDir == "" {
		return ""
	}
	return filepath.Join(a.cfg.ConfigDir, prefs.StyleFileName)
}

func (a *App) ensureStyleConfigLoaded() {
	if a.styleCfg.loaded {
		return
	}
	a.styleCfg.loaded = true
	a.checkStyleConfig(false)
}

func (a *App) checkStyleConfig(force bool) bool {
	p := a.styleConfigPath()
	if p == "" {
		return false
	}
	info, err := os.Lstat(p)
	if errors.Is(err, os.ErrNotExist) || (err == nil && !info.Mode().IsRegular()) {
		if !a.styleCfg.exists && a.styleCfg.active == nil {
			return false
		}
		a.styleCfg.active = nil
		a.styleCfg.exists = false
		a.styleCfg.loadedPath = ""
		a.styleCfg.modNano, a.styleCfg.size = 0, 0
		a.styleCfg.errModNano, a.styleCfg.errSize = 0, 0
		a.styleCfg.cachedTheme = nil
		return true
	}
	if err != nil {
		return false
	}
	modNano, size := info.ModTime().UnixNano(), info.Size()
	if !force && a.styleCfg.exists && a.styleCfg.loadedPath == p && modNano == a.styleCfg.modNano && size == a.styleCfg.size {
		return false
	}
	a.styleCfg.exists = true
	a.styleCfg.loadedPath = p
	a.styleCfg.modNano, a.styleCfg.size = modNano, size
	cfg, loadErr := prefs.LoadStyleFile(p)
	if loadErr != nil {
		if force || a.styleCfg.errModNano != modNano || a.styleCfg.errSize != size {
			a.styleCfg.errModNano, a.styleCfg.errSize = modNano, size
			a.notify("样式配置文件 style.json 有误：%v", loadErr)
		}
		return false
	}
	a.styleCfg.active = cfg
	a.styleCfg.errModNano, a.styleCfg.errSize = 0, 0
	a.styleCfg.cachedTheme = nil
	return true
}

func (a *App) stopStyleConfigPoll() {
	if a.styleCfg.cancelPoll != nil {
		a.styleCfg.cancelPoll()
		a.styleCfg.cancelPoll = nil
	}
}

func (a *App) styleConfigTick() {
	c := a.uiCtx
	if c == nil || a.styleConfigPath() == "" {
		return
	}
	if !a.styleCfg.loaded {
		a.styleCfg.loaded = true
		a.styleCfg.lastCheck = c.Now()
		a.checkStyleConfig(false)
	}
	if !windowAwake(c) {
		a.stopStyleConfigPoll()
		return
	}
	if a.styleCfg.cancelPoll != nil {
		return
	}
	a.styleCfg.cancelPoll = c.After(styleConfigPollInterval, func() {
		a.styleCfg.cancelPoll = nil
		if !windowAwake(c) {
			return
		}
		a.styleCfg.lastCheck = c.Now()
		if a.checkStyleConfig(false) {
			a.optionsRevision++
			if a.host != nil {
				a.host.broadcastStyleReloaded(a)
			}
			a.modelChanged()
		}
	})
}

func windowAwake(c *ui.Context) bool {
	return c != nil && c.WindowActive().Peek() && !c.WindowHidden().Peek()
}

func (a *App) activeThemeID() string {
	if a.prefs == nil {
		return prefs.ThemeBungaku
	}
	return a.prefs.EffectiveTheme()
}

func (a *App) palette() zinePalette {
	return themePalette(a.activeThemeID())
}

func (a *App) currentUITheme() *ui.Theme {
	a.ensureStyleConfigLoaded()
	id := a.activeThemeID()
	if a.styleCfg.cachedTheme != nil && a.styleCfg.cachedID == id && a.styleCfg.cachedFile == a.styleCfg.active {
		return a.styleCfg.cachedTheme
	}
	th := buildUITheme(id, a.styleCfg.active)
	pg := buildPageStyle(id, a.styleCfg.active)
	a.styleCfg.cachedID = id
	a.styleCfg.cachedFile = a.styleCfg.active
	a.styleCfg.cachedTheme = th
	a.styleCfg.cachedPage = pg
	return th
}

func (a *App) currentPageStyle() editor.Page {
	a.currentUITheme()
	return a.styleCfg.cachedPage
}

func (a *App) setTheme(id string) {
	norm := prefs.NormalizeTheme(id)
	if norm == "" || a.prefs == nil {
		return
	}
	if prefs.IsDarkTheme(norm) {
		a.prefs.LastDarkTheme = norm
	} else {
		a.prefs.LastLightTheme = norm
	}
	if a.prefs.EffectiveTheme() == norm && a.prefs.Theme == norm {
		return
	}
	a.prefs.Theme = norm
	a.styleCfg.cachedTheme = nil
	a.savePrefs()
}

// toggleLightDark switches cleanly between the user's preferred dark theme
// (Midnight or Graphite) and light theme (Bungaku or Newsprint).
func (a *App) toggleLightDark() {
	if a.prefs == nil {
		return
	}
	cur := a.activeThemeID()
	if prefs.IsDarkTheme(cur) {
		a.prefs.LastDarkTheme = cur
		a.setTheme(a.prefs.EffectiveLightTheme())
		return
	}
	a.prefs.LastLightTheme = cur
	a.setTheme(a.prefs.EffectiveDarkTheme())
}

func searchMarkColor(pal zinePalette) style.Color {
	if pal.dark {
		return pal.warning.Alpha(0.30)
	}
	return style.Hex("#FFE866B8")
}
