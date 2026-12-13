package vault

import (
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// AssetsDirRel returns the project-relative slash path of the attachment folder
// for docRel under one of NonSenseLit's three asset-folder styles:
//   - "filename.assets": sibling "<stem>.assets" folder (e.g. "notes/Plan.assets")
//   - "root-assets": shared "assets" folder at the project root ("assets")
//   - "assets" or "": sibling "assets" folder beside docRel (e.g. "notes/assets")
func AssetsDirRel(docRel, style string) string {
	switch style {
	case "filename.assets":
		if strings.TrimSpace(docRel) == "" {
			return "assets"
		}
		return DocAssetsRel(docRel)
	case "root-assets":
		return "assets"
	default:
		clean := cleanOptionalDirOfDoc(docRel)
		if clean == "" {
			return "assets"
		}
		return path.Join(clean, "assets")
	}
}

func cleanOptionalDirOfDoc(docRel string) string {
	s := strings.TrimSpace(filepath.ToSlash(docRel))
	if s == "" || s == "." {
		return ""
	}
	clean := path.Clean(s)
	if clean == "." || clean == "/" || strings.HasPrefix(clean, "..") {
		return ""
	}
	dir := path.Dir(clean)
	if dir == "." || dir == "/" {
		return ""
	}
	return dir
}

// cleanProjectRel normalizes a project-relative path (slash-separated).
// When allowRoot is true, "" and "." normalize to "".
func cleanProjectRel(rel string, allowRoot bool) (string, error) {
	rel = filepath.ToSlash(strings.TrimSpace(rel))
	if rel == "" || rel == "." {
		if allowRoot {
			return "", nil
		}
		return "", ErrOutside
	}
	if path.IsAbs(rel) || filepath.IsAbs(rel) || filepath.VolumeName(rel) != "" {
		return "", ErrOutside
	}
	clean := path.Clean(rel)
	if clean == "." {
		if allowRoot {
			return "", nil
		}
		return "", ErrOutside
	}
	if clean == ".." || strings.HasPrefix(clean, "../") || strings.HasPrefix(clean, "/") {
		return "", ErrOutside
	}
	return clean, nil
}

// RelFromDir computes the slash-separated relative path from project-relative
// directory fromDirRel ("" or "." for project root) to project-relative targetRel.
func RelFromDir(fromDirRel, targetRel string) (string, error) {
	fromDir, err := cleanProjectRel(fromDirRel, true)
	if err != nil {
		return "", err
	}
	target, err := cleanProjectRel(targetRel, true)
	if err != nil {
		return "", err
	}
	return relSlash(fromDir, target), nil
}

// RelFromDoc computes the slash-separated relative path from the directory
// containing fromDocRel to targetRel (both project-relative).
// For example, RelFromDoc("notes/sub/a.md", "images/pic.png") returns "../../images/pic.png".
func RelFromDoc(fromDocRel, targetRel string) (string, error) {
	fromDoc, err := cleanProjectRel(fromDocRel, false)
	if err != nil {
		return "", err
	}
	target, err := cleanProjectRel(targetRel, false)
	if err != nil {
		return "", err
	}
	fromDir := path.Dir(fromDoc)
	if fromDir == "." {
		fromDir = ""
	}
	return relSlash(fromDir, target), nil
}

// RelativePath computes the slash-separated relative path from the directory
// containing fromDocRel to targetRel (both project-relative). It is an alias
// for RelFromDoc.
func RelativePath(fromDocRel, targetRel string) (string, error) {
	return RelFromDoc(fromDocRel, targetRel)
}

// RelLink computes the slash-separated relative link from project-relative
// directory fromDir ("" or "." for project root) to project-relative toRel.
// It returns "" if either path escapes the project root or is invalid.
func RelLink(fromDir, toRel string) string {
	rel, err := RelFromDir(fromDir, toRel)
	if err != nil {
		return ""
	}
	return rel
}

func relSlash(fromDir, target string) string {
	var fromParts, targetParts []string
	if fromDir != "" {
		fromParts = strings.Split(fromDir, "/")
	}
	if target != "" {
		targetParts = strings.Split(target, "/")
	}
	common := 0
	for common < len(fromParts) && common < len(targetParts) && fromParts[common] == targetParts[common] {
		common++
	}
	ups := len(fromParts) - common
	out := make([]string, 0, ups+len(targetParts)-common)
	for range ups {
		out = append(out, "..")
	}
	out = append(out, targetParts[common:]...)
	if len(out) == 0 {
		return "."
	}
	return strings.Join(out, "/")
}

// RelWithin resolves diskPath safely and reports whether it lies inside the
// project folder root. When inside is true, rel is its clean slash-separated
// project-relative path ("" when diskPath is root itself). When diskPath lies
// outside root, RelWithin returns ("", false, nil).
func RelWithin(root, diskPath string) (rel string, inside bool, err error) {
	if strings.TrimSpace(root) == "" || strings.TrimSpace(diskPath) == "" {
		return "", false, nil
	}
	base, err := ExistingPath(root)
	if err != nil {
		return "", false, err
	}
	target, err := ExistingPath(diskPath)
	if err != nil {
		return "", false, err
	}
	r, err := filepath.Rel(base, target)
	if err == nil && filepath.IsLocal(r) {
		if r == "." {
			return "", true, nil
		}
		return filepath.ToSlash(r), true, nil
	}
	if fallback, ok := relViaSameFile(base, target); ok {
		if fallback == "." {
			return "", true, nil
		}
		return fallback, true, nil
	}
	return "", false, nil
}

func relViaSameFile(base, target string) (string, bool) {
	baseInfo, err := os.Stat(base)
	if err != nil || !baseInfo.IsDir() {
		return "", false
	}
	var parts []string
	cur := target
	for {
		if info, err := os.Stat(cur); err == nil && os.SameFile(baseInfo, info) {
			if len(parts) == 0 {
				return ".", true
			}
			slices.Reverse(parts)
			return strings.Join(parts, "/"), true
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return "", false
		}
		parts = append(parts, filepath.Base(cur))
		cur = parent
	}
}

// ResolveRelative resolves a Markdown link or image path linkPath relative to
// fromDocRel (or relative to root when linkPath starts with a single "/"),
// enforcing the project folder boundary. Any #fragment or ?query suffix is
// stripped before resolution. Returns the normalized project-relative slash
// path and safe absolute disk path.
func ResolveRelative(root, fromDocRel, linkPath string) (rel string, full string, err error) {
	pathPart, _ := splitLinkSuffix(strings.TrimSpace(linkPath))
	if pathPart == "" || hasURLScheme(pathPart) || strings.HasPrefix(pathPart, "//") {
		return "", "", ErrOutside
	}
	slash := filepath.ToSlash(pathPart)
	if filepath.VolumeName(pathPart) != "" || strings.HasPrefix(slash, "//") {
		return "", "", ErrOutside
	}

	var cand string
	if strings.HasPrefix(slash, "/") {
		cand = strings.TrimPrefix(slash, "/")
	} else {
		var baseDir string
		if strings.TrimSpace(fromDocRel) != "" && strings.TrimSpace(fromDocRel) != "." {
			cleanDoc, docErr := cleanProjectRel(fromDocRel, false)
			if docErr != nil {
				return "", "", docErr
			}
			if d := path.Dir(cleanDoc); d != "." {
				baseDir = d
			}
		}
		cand = path.Join(baseDir, slash)
	}
	cleanCand, err := cleanProjectRel(cand, false)
	if err != nil {
		return "", "", err
	}
	full, err = Resolve(root, cleanCand)
	if err != nil {
		return "", "", err
	}
	return cleanCand, full, nil
}

// RebaseRelative recomputes a relative Markdown link or in-place image path
// when the referencing document moves from oldDocRel to newDocRel while the
// target file remains at its existing location inside the project.
// External URLs, fragment-only links (#heading), root-anchored paths (/assets/...),
// and links that resolve outside the project root are left unchanged.
func RebaseRelative(oldDocRel, newDocRel, linkPath string) (rebased string, changed bool) {
	pathPart, suffix := splitLinkSuffix(linkPath)
	if pathPart == "" || hasURLScheme(pathPart) || strings.HasPrefix(pathPart, "/") {
		return linkPath, false
	}
	slash := filepath.ToSlash(pathPart)
	if filepath.VolumeName(pathPart) != "" || strings.HasPrefix(slash, "/") {
		return linkPath, false
	}
	cleanOld, err := cleanProjectRel(oldDocRel, false)
	if err != nil {
		return linkPath, false
	}
	cleanNew, err := cleanProjectRel(newDocRel, false)
	if err != nil {
		return linkPath, false
	}
	oldDir := path.Dir(cleanOld)
	if oldDir == "." {
		oldDir = ""
	}
	newDir := path.Dir(cleanNew)
	if newDir == "." {
		newDir = ""
	}
	if oldDir == newDir {
		return linkPath, false
	}
	targetRel, err := cleanProjectRel(path.Join(oldDir, slash), false)
	if err != nil {
		return linkPath, false
	}
	nextPath := relSlash(newDir, targetRel)
	if strings.HasPrefix(slash, "./") && !strings.HasPrefix(nextPath, "../") && nextPath != "." {
		nextPath = "./" + nextPath
	}
	out := nextPath + suffix
	return out, out != linkPath
}

// RebaseTargetMove updates linkPath inside docRel when a project document or
// folder moves/renames from oldTargetRel to newTargetRel. Both exact file moves
// and directory prefix moves are handled; optional #fragment and ?query suffixes
// as well as leading "/" or "./" style are preserved.
func RebaseTargetMove(docRel, oldTargetRel, newTargetRel, linkPath string) (rebased string, changed bool) {
	pathPart, suffix := splitLinkSuffix(linkPath)
	if pathPart == "" || hasURLScheme(pathPart) || strings.HasPrefix(pathPart, "//") {
		return linkPath, false
	}
	slash := filepath.ToSlash(pathPart)
	if filepath.VolumeName(pathPart) != "" || strings.HasPrefix(slash, "//") {
		return linkPath, false
	}
	cleanDoc, err := cleanProjectRel(docRel, false)
	if err != nil {
		return linkPath, false
	}
	cleanOldTarget, err := cleanProjectRel(oldTargetRel, false)
	if err != nil {
		return linkPath, false
	}
	cleanNewTarget, err := cleanProjectRel(newTargetRel, false)
	if err != nil {
		return linkPath, false
	}
	if cleanOldTarget == cleanNewTarget {
		return linkPath, false
	}

	docDir := path.Dir(cleanDoc)
	if docDir == "." {
		docDir = ""
	}
	rootAnchored := strings.HasPrefix(slash, "/")
	var resolved string
	if rootAnchored {
		resolved, err = cleanProjectRel(strings.TrimPrefix(slash, "/"), false)
	} else {
		resolved, err = cleanProjectRel(path.Join(docDir, slash), false)
	}
	if err != nil {
		return linkPath, false
	}

	var updatedTarget string
	switch {
	case resolved == cleanOldTarget:
		updatedTarget = cleanNewTarget
	case strings.HasPrefix(resolved, cleanOldTarget+"/"):
		updatedTarget = cleanNewTarget + resolved[len(cleanOldTarget):]
	default:
		return linkPath, false
	}

	var nextPath string
	if rootAnchored {
		nextPath = "/" + updatedTarget
	} else {
		nextPath = relSlash(docDir, updatedTarget)
		if strings.HasPrefix(slash, "./") && !strings.HasPrefix(nextPath, "../") && nextPath != "." {
			nextPath = "./" + nextPath
		}
	}
	out := nextPath + suffix
	return out, out != linkPath
}

func splitLinkSuffix(raw string) (pathPart, suffix string) {
	idx := strings.IndexAny(raw, "#?")
	if idx < 0 {
		return raw, ""
	}
	return raw[:idx], raw[idx:]
}

func hasURLScheme(s string) bool {
	colon := strings.IndexByte(s, ':')
	if colon <= 0 {
		return false
	}
	for i := 0; i < colon; i++ {
		c := s[i]
		isLetter := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
		isDigit := c >= '0' && c <= '9'
		if i == 0 && !isLetter {
			return false
		}
		if !isLetter && !isDigit && c != '+' && c != '-' && c != '.' {
			return false
		}
	}
	return true
}
