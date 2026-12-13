package i18n

import (
	"strings"
	"testing"
)

func TestLanguagePickAndTranslate(t *testing.T) {
	defer SetLanguage("zh-Hans")

	if got := Pick([]string{"en-US", "zh-CN"}); got != "en" {
		t.Fatalf("Pick(en-US) = %q, want en", got)
	}
	if got := Pick([]string{"zh-Hant-TW"}); got != "zh-Hant" {
		t.Fatalf("Pick(zh-Hant-TW) = %q, want zh-Hant", got)
	}
	if got := Pick([]string{"zh-Hans-HK"}); got != "zh-Hans" {
		t.Fatalf("Pick(zh-Hans-HK) = %q, want zh-Hans", got)
	}
	if got := Pick([]string{"ja-JP"}); got != "en" {
		t.Fatalf("Pick(ja-JP) = %q, want en", got)
	}

	SetLanguage("en")
	if got := T("关于 NonSenseLit"); got != "About NonSenseLit" {
		t.Fatalf("T(en) = %q, want About NonSenseLit", got)
	}
	SetLanguage("zh-Hant")
	if got := T("关于 NonSenseLit"); got != "關於 NonSenseLit" {
		t.Fatalf("T(zh-Hant) = %q, want 關於 NonSenseLit", got)
	}
	SetLanguage("zh-Hans")
	if got := T("关于 NonSenseLit"); got != "关于 NonSenseLit" {
		t.Fatalf("T(zh-Hans) = %q, want 关于 NonSenseLit", got)
	}
}

func TestNoArcMDBrandingInTables(t *testing.T) {
	for name, table := range map[string]map[string]string{"en": en, "zhHant": zhHant} {
		for k, v := range table {
			if strings.Contains(k, "ArcMD") || strings.Contains(v, "ArcMD") {
				t.Errorf("%s table still mentions ArcMD: %q -> %q", name, k, v)
				break
			}
		}
	}
}
