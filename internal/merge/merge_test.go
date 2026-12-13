package merge

import (
	"fmt"
	"strings"
	"testing"
)

func TestThreeWayNonOverlappingAutoMerge(t *testing.T) {
	base := "# Doc\n\nParagraph A.\n\nParagraph B.\n\nParagraph C.\n"
	ours := "# Doc\n\nParagraph A (edited by human).\n\nParagraph B.\n\nParagraph C.\n"
	theirs := "# Doc\n\nParagraph A.\n\nParagraph B.\n\nParagraph C (edited by AI).\n\n## AI Appendix\n\nNew section.\n"

	res := ThreeWay(base, ours, theirs)
	if res.HasConflicts || res.ConflictCount != 0 {
		t.Fatalf("expected clean auto-merge, got conflicts=%d chunks=%+v", res.ConflictCount, res.Chunks)
	}
	got, ok := res.MergedText()
	if !ok {
		t.Fatalf("MergedText reported unresolved conflict")
	}
	want := "# Doc\n\nParagraph A (edited by human).\n\nParagraph B.\n\nParagraph C (edited by AI).\n\n## AI Appendix\n\nNew section.\n"
	if got != want {
		t.Fatalf("merged mismatch:\ngot:\n%q\nwant:\n%q", got, want)
	}
}

func TestThreeWayOverlappingConflictAndResolutions(t *testing.T) {
	base := "# Doc\n\nShared line.\n\nTail.\n"
	ours := "# Doc\n\nHuman rewrite.\n\nTail.\n"
	theirs := "# Doc\n\nAI rewrite.\n\nTail.\n"

	res := ThreeWay(base, ours, theirs)
	if !res.HasConflicts || res.ConflictCount != 1 {
		t.Fatalf("expected 1 conflict, got has=%v count=%d", res.HasConflicts, res.ConflictCount)
	}
	if _, ok := res.MergedText(); ok {
		t.Fatalf("expected MergedText to return false while unresolved")
	}

	idx := -1
	for i, ch := range res.Chunks {
		if ch.Kind == ChunkConflict {
			idx = i
		}
	}
	if idx < 0 {
		t.Fatalf("missing conflict chunk")
	}

	res.Resolve(idx, ChoiceOurs)
	if got, ok := res.MergedText(); !ok || got != ours {
		t.Fatalf("ChoiceOurs = (%q, %v), want (%q, true)", got, ok, ours)
	}

	res.Resolve(idx, ChoiceTheirs)
	if got, ok := res.MergedText(); !ok || got != theirs {
		t.Fatalf("ChoiceTheirs = (%q, %v), want (%q, true)", got, ok, theirs)
	}

	res.Resolve(idx, ChoiceBothOursFirst)
	wantBoth := "# Doc\n\nHuman rewrite.\nAI rewrite.\n\nTail.\n"
	if got, ok := res.MergedText(); !ok || got != wantBoth {
		t.Fatalf("ChoiceBothOursFirst = (%q, %v), want (%q, true)", got, ok, wantBoth)
	}

	res.Resolve(idx, ChoiceBothTheirsFirst)
	wantBothRev := "# Doc\n\nAI rewrite.\nHuman rewrite.\n\nTail.\n"
	if got, ok := res.MergedText(); !ok || got != wantBothRev {
		t.Fatalf("ChoiceBothTheirsFirst = (%q, %v), want (%q, true)", got, ok, wantBothRev)
	}
}

func TestThreeWayIdenticalEditDeduplicated(t *testing.T) {
	base := "a\nb\nc\n"
	ours := "a\nB\nc\n"
	theirs := "a\nB\nc\n"

	res := ThreeWay(base, ours, theirs)
	if res.HasConflicts {
		t.Fatalf("identical edits should not conflict")
	}
	got, ok := res.MergedText()
	if !ok || got != ours {
		t.Fatalf("got (%q, %v), want (%q, true)", got, ok, ours)
	}
}

func TestThreeWayIdenticalLocalEditWithSeparateRemoteEdit(t *testing.T) {
	base := "a\n\nb\n\nc\n\nd\n"
	ours := "A\n\nb\n\nc\n\nd\n"
	theirs := "A\n\nb\n\nc\n\nD\n"

	res := ThreeWay(base, ours, theirs)
	if res.HasConflicts {
		t.Fatalf("identical overlap + disjoint edit should auto-merge cleanly; chunks=%+v", res.Chunks)
	}
	got, ok := res.MergedText()
	if !ok || got != "A\n\nb\n\nc\n\nD\n" {
		t.Fatalf("got (%q, %v)", got, ok)
	}
}

func TestThreeWayCRLFNormalizationNoFalseConflict(t *testing.T) {
	base := "# Title\r\n\r\nPara 1\r\n\r\nPara 2\r\n"
	ours := "# Title\r\n\r\nPara 1 edited\r\n\r\nPara 2\r\n"
	theirs := "# Title\n\nPara 1\n\nPara 2 by AI\n"

	res := ThreeWay(base, ours, theirs)
	if res.HasConflicts {
		t.Fatalf("CRLF vs LF should not trigger false conflict: %+v", res.Chunks)
	}
	got, ok := res.MergedText()
	want := "# Title\n\nPara 1 edited\n\nPara 2 by AI\n"
	if !ok || got != want {
		t.Fatalf("got (%q, %v), want (%q, true)", got, ok, want)
	}
}

func TestThreeWayAdjacentTouchingEditsConflictSafely(t *testing.T) {
	base := "line 1\nline 2\nline 3\n"
	ours := "LINE 1\nline 2\nline 3\n"
	theirs := "line 1\nLINE 2\nline 3\n"

	res := ThreeWay(base, ours, theirs)
	if !res.HasConflicts || res.ConflictCount != 1 {
		t.Fatalf("touching line edits should conflict safely rather than risk semantic corruption: %+v", res.Chunks)
	}
}

func TestThreeWayLargeDocumentFastAndAccurate(t *testing.T) {
	var b strings.Builder
	for i := 1; i <= 1200; i++ {
		fmt.Fprintf(&b, "Line %04d content.\n", i)
	}
	base := b.String()
	ours := strings.Replace(base, "Line 0020 content.", "Line 0020 HUMAN.", 1)
	theirs := strings.Replace(base, "Line 1180 content.", "Line 1180 AGENT.", 1)

	res := ThreeWay(base, ours, theirs)
	if res.HasConflicts {
		t.Fatalf("expected clean merge on large document")
	}
	got, ok := res.MergedText()
	if !ok || !strings.Contains(got, "Line 0020 HUMAN.") || !strings.Contains(got, "Line 1180 AGENT.") {
		t.Fatalf("large document merge lost edits")
	}
}

func TestThreeWayNoTrailingNewlineBothResolution(t *testing.T) {
	base := "hello"
	ours := "hello human"
	theirs := "hello ai"

	res := ThreeWay(base, ours, theirs)
	if !res.HasConflicts || res.ConflictCount != 1 {
		t.Fatalf("expected 1 conflict")
	}
	res.ResolveAll(ChoiceBothOursFirst)
	got, ok := res.MergedText()
	if !ok || got != "hello human\nhello ai" {
		t.Fatalf("got (%q, %v), want %q", got, ok, "hello human\nhello ai")
	}
}
