package mermaid

import (
	"strings"
	"testing"
)

func TestXYChartVerticalBar(t *testing.T) {
	src := `xychart-beta
    title "核心路径耗时优化降幅（300 条 / 7.34 MiB 图标，%）"
    x-axis ["启动首帧", "全表读取", "启动读库", "列表刷新", "300条铺库"]
    y-axis "耗时降低 (%)" 0 --> 100
    bar [45.2, 85.2, 87.9, 97.3, 99.0]
`
	diag, err := ParseAndLayout(src, nil)
	if err != nil {
		t.Fatalf("ParseAndLayout(xychart-beta) failed: %v", err)
	}
	if diag.Kind != "xychart" {
		t.Fatalf("diag.Kind = %q, want xychart", diag.Kind)
	}
	if diag.W < 300 || diag.H < 200 {
		t.Fatalf("unexpected chart size: %.1fx%.1f", diag.W, diag.H)
	}
	if len(diag.Shapes) != 5 {
		t.Fatalf("expected 5 bar shapes, got %d", len(diag.Shapes))
	}
	// Verify bars are strictly increasing in height (values 45.2 < 85.2 < 87.9 < 97.3 < 99.0).
	for i := 1; i < len(diag.Shapes); i++ {
		if diag.Shapes[i].H <= diag.Shapes[i-1].H {
			t.Fatalf("bar %d height %.1f should exceed bar %d height %.1f", i, diag.Shapes[i].H, i-1, diag.Shapes[i-1].H)
		}
	}
	pal := Palette{
		Text: "#1f2328", Caption: "#656d76", Paper: "#ffffff",
		NodeFill: "#f6f8fa", NodeBorder: "#d0d7de",
		ContainerFill: "#f6f8fa", ContainerBorder: "#d0d7de",
		KeywordFill: "#eaeef2", KeywordBorder: "#d0d7de",
		ActorFill: "#ddf4ff", ActorBorder: "#54aeff",
		NoteFill: "#fff8c5", NoteBorder: "#d4a72c",
		ActivationFill: "#ddf4ff", ActivationBorder: "#0969da",
	}
	svg := ExportSVG(diag, pal, "Performance Chart")
	if !strings.Contains(svg, "<svg") || !strings.Contains(svg, "启动首帧") || !strings.Contains(svg, "99") {
		t.Fatalf("ExportSVG missing expected chart content: %s", svg[:min(400, len(svg))])
	}
}

func TestXYChartLineAndHorizontal(t *testing.T) {
	combo := `xychart-beta
    title "Revenue vs Target"
    x-axis [jan, feb, mar, apr]
    y-axis "USD"
    bar [120, 180, 160, 220]
    line [100, 150, 175, 210]
`
	diag, err := ParseAndLayout(combo, nil)
	if err != nil {
		t.Fatalf("combo xychart failed: %v", err)
	}
	// 4 bars + 4 line point circles = 8 shapes.
	if len(diag.Shapes) != 8 {
		t.Fatalf("expected 8 shapes (4 bars + 4 markers), got %d", len(diag.Shapes))
	}

	horiz := `xychart-beta horizontal
    title "Latency"
    x-axis ["Cold", "Warm", "Hot"]
    y-axis "ms" 0 --> 200
    bar [138.8, 24.5, 4.2]
`
	hdiag, err := ParseAndLayout(horiz, nil)
	if err != nil {
		t.Fatalf("horizontal xychart failed: %v", err)
	}
	if len(hdiag.Shapes) != 3 {
		t.Fatalf("expected 3 horizontal bars, got %d", len(hdiag.Shapes))
	}
	if hdiag.Shapes[0].W <= hdiag.Shapes[2].W {
		t.Fatalf("horizontal bar 0 (138.8) width %.1f should exceed bar 2 (4.2) width %.1f", hdiag.Shapes[0].W, hdiag.Shapes[2].W)
	}
}

func TestFlowchartInvisibleLink(t *testing.T) {
	src := `flowchart TB
    CORE["Core"]
    PLAT["Platform"]
    DB[("SQLite")]
    CORE --> PLAT
    CORE --> DB
    PLAT ~~~ DB
`
	diag, err := ParseAndLayout(src, nil)
	if err != nil {
		t.Fatalf("flowchart with ~~~ failed: %v", err)
	}
	// Only the two visible edges (CORE-->PLAT and CORE-->DB) should emit paths;
	// PLAT ~~~ DB must remain invisible while participating in layout!
	if len(diag.Paths) != 2 {
		t.Fatalf("expected 2 visible paths (~~~ omitted), got %d", len(diag.Paths))
	}
}
