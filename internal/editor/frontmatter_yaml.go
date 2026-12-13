package editor

import (
	"slices"
	"strconv"
	"strings"
)

type fmEntry struct {
	key      string
	rawLines []string
	boolVal  bool
	isBool   bool
	opaque   bool
}

type frontmatterDoc struct {
	entries      []fmEntry
	hasFM        bool
	closeFenceLE string
	endSep       string
	dirty        bool
}

func (f *frontmatterDoc) isEmpty() bool {
	if f == nil {
		return true
	}
	for _, e := range f.entries {
		if e.key != "" {
			return false
		}
		for _, line := range e.rawLines {
			if strings.TrimSpace(line) != "" {
				return false
			}
		}
	}
	return true
}

func (f *frontmatterDoc) Bool(key string) (bool, bool) {
	if f == nil {
		return false, false
	}
	for _, e := range f.entries {
		if e.key == key && !e.opaque {
			return e.boolVal, e.isBool
		}
	}
	return false, false
}

func (f *frontmatterDoc) SetBool(key string, v bool) {
	if f == nil || strings.TrimSpace(key) == "" {
		return
	}
	line := key + ": false"
	if v {
		line = key + ": true"
	}
	lines := []string{line}
	for i := range f.entries {
		if f.entries[i].key == key {
			if slices.Equal(f.entries[i].rawLines, lines) && !f.entries[i].opaque {
				return
			}
			f.entries[i].rawLines = lines
			f.entries[i].boolVal = v
			f.entries[i].isBool = true
			f.entries[i].opaque = false
			f.dirty = true
			return
		}
	}
	f.entries = append(f.entries, fmEntry{
		key:      key,
		rawLines: lines,
		boolVal:  v,
		isBool:   true,
	})
	f.dirty = true
}

func (f *frontmatterDoc) DeleteKeepingComments(key string) {
	if f == nil || key == "" {
		return
	}
	kept := f.entries[:0]
	for _, entry := range f.entries {
		if entry.key != key {
			kept = append(kept, entry)
			continue
		}
		f.dirty = true
		_, value, _ := strings.Cut(entry.rawLines[0], ":")
		if _, comment := splitYAMLComment(value); comment != "" {
			kept = append(kept, fmEntry{rawLines: []string{comment}, opaque: true})
		}
	}
	clear(f.entries[len(kept):])
	f.entries = kept
}

func (f *frontmatterDoc) Format() string {
	return f.formatWith("\n")
}

func (f *frontmatterDoc) formatWith(le string) string {
	if f == nil || len(f.entries) == 0 {
		return ""
	}
	var lines []string
	for _, e := range f.entries {
		lines = append(lines, e.rawLines...)
	}
	return strings.TrimRight(strings.Join(lines, le), "\r\n")
}

func splitFrontmatterDoc(source string) (fm *frontmatterDoc, body string, hasFM bool, lineEnding string) {
	lineEnding = "\n"
	if strings.HasPrefix(source, "---\r\n") || (!strings.HasPrefix(source, "---\n") && strings.Contains(source, "\r\n")) {
		lineEnding = "\r\n"
	}
	if !strings.HasPrefix(source, "---\n") && !strings.HasPrefix(source, "---\r\n") {
		return &frontmatterDoc{}, source, false, lineEnding
	}

	lines := strings.SplitAfter(source, "\n")
	end := len(lines[0])
	closed := false
	closeFenceLE := ""
	var fmLines []string
	for _, line := range lines[1:] {
		end += len(line)
		trimmed := strings.TrimSpace(line)
		if trimmed == "---" || trimmed == "..." {
			closed = true
			if strings.HasSuffix(line, "\r\n") {
				closeFenceLE = "\r\n"
			} else if strings.HasSuffix(line, "\n") {
				closeFenceLE = "\n"
			}
			break
		}
		fmLines = append(fmLines, strings.TrimRight(line, "\r\n"))
	}
	if !closed {
		return &frontmatterDoc{}, source, false, lineEnding
	}

	rest := source[end:]
	endSep := ""
	if strings.HasPrefix(rest, "\r\n") {
		endSep = "\r\n"
		body = rest[2:]
	} else if strings.HasPrefix(rest, "\n") {
		endSep = "\n"
		body = rest[1:]
	} else {
		body = rest
	}

	doc := &frontmatterDoc{
		entries:      parseFrontmatterLines(fmLines),
		hasFM:        true,
		closeFenceLE: closeFenceLE,
		endSep:       endSep,
	}
	return doc, body, true, lineEnding
}

func applyFrontmatterDoc(source string, mutate func(fm *frontmatterDoc)) string {
	fm, body, hasFM, le := splitFrontmatterDoc(source)
	if mutate != nil {
		mutate(fm)
	}
	if !fm.dirty {
		return source
	}
	if fm.isEmpty() {
		if !hasFM {
			return source
		}
		return body
	}
	inner := fm.formatWith(le)
	if !hasFM {
		if body == "" {
			return "---" + le + inner + le + "---" + le
		}
		sep := le
		if !strings.HasPrefix(body, "\n") && !strings.HasPrefix(body, "\r\n") {
			sep = le + le
		}
		return "---" + le + inner + le + "---" + sep + body
	}
	closeLE := fm.closeFenceLE
	if closeLE == "" && (fm.endSep != "" || body != "") {
		closeLE = le
	}
	return "---" + le + inner + le + "---" + closeLE + fm.endSep + body
}

func parseFrontmatterLines(lines []string) []fmEntry {
	var out []fmEntry
	for i := 0; i < len(lines); {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			out = append(out, fmEntry{rawLines: []string{line}, opaque: true})
			i++
			continue
		}
		if line[0] == ' ' || line[0] == '\t' {
			j := i + 1
			for j < len(lines) && (len(lines[j]) == 0 || lines[j][0] == ' ' || lines[j][0] == '\t') {
				j++
			}
			out = append(out, fmEntry{rawLines: slices.Clone(lines[i:j]), opaque: true})
			i = j
			continue
		}

		rawKey, afterColon, hasColon := strings.Cut(line, ":")
		key := unquoteFrontmatterKey(rawKey)
		if !hasColon || key == "" || (afterColon != "" && afterColon[0] != ' ' && afterColon[0] != '\t') {
			out = append(out, fmEntry{rawLines: []string{line}, opaque: true})
			i++
			continue
		}

		valPart, _ := splitYAMLComment(strings.TrimSpace(afterColon))
		valPart = strings.TrimSpace(valPart)

		j := i + 1
		if valPart == "" {
			for j < len(lines) {
				next := lines[j]
				nt := strings.TrimSpace(next)
				if nt == "" {
					k := j + 1
					for k < len(lines) && strings.TrimSpace(lines[k]) == "" {
						k++
					}
					if k < len(lines) && (lines[k][0] == ' ' || lines[k][0] == '\t' || strings.HasPrefix(lines[k], "- ") || lines[k] == "-") {
						j++
						continue
					}
					break
				}
				if next[0] == ' ' || next[0] == '\t' || strings.HasPrefix(next, "- ") || next == "-" {
					j++
					continue
				}
				break
			}
		} else {
			for j < len(lines) && len(lines[j]) > 0 && (lines[j][0] == ' ' || lines[j][0] == '\t') {
				j++
			}
		}

		raw := slices.Clone(lines[i:j])
		if valPart == "" || j > i+1 || isYAMLBlockScalarHeader(valPart) {
			out = append(out, fmEntry{key: key, rawLines: raw, opaque: true})
			i = j
			continue
		}

		scalar := unquoteYAMLScalar(valPart)
		bv, isBool := parseYAMLBoolScalar(scalar)
		out = append(out, fmEntry{
			key:      key,
			rawLines: raw,
			boolVal:  bv,
			isBool:   isBool,
		})
		i = j
	}
	return out
}

func isYAMLBlockScalarHeader(s string) bool {
	if s == "" || (s[0] != '|' && s[0] != '>') {
		return false
	}
	for _, r := range s[1:] {
		if r != '+' && r != '-' && (r < '1' || r > '9') {
			return false
		}
	}
	return true
}

func parseYAMLBoolScalar(s string) (bool, bool) {
	if strings.EqualFold(s, "true") {
		return true, true
	}
	if strings.EqualFold(s, "false") {
		return false, true
	}
	return false, false
}

func unquoteFrontmatterKey(raw string) string {
	s := strings.TrimSpace(raw)
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		if u, err := strconv.Unquote(s); err == nil {
			return u
		}
		return s[1 : len(s)-1]
	}
	if len(s) >= 2 && s[0] == '\'' && s[len(s)-1] == '\'' {
		return strings.ReplaceAll(s[1:len(s)-1], "''", "'")
	}
	return s
}

func splitYAMLComment(s string) (val, comment string) {
	var quote byte
	escaped := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if quote == '"' {
				if escaped {
					escaped = false
				} else if c == '\\' {
					escaped = true
				} else if c == '"' {
					quote = 0
				}
			} else if c == '\'' {
				if i+1 < len(s) && s[i+1] == '\'' {
					i++
				} else {
					quote = 0
				}
			}
			continue
		}
		if c == '"' || c == '\'' {
			quote = c
			continue
		}
		if c == '#' && (i == 0 || s[i-1] == ' ' || s[i-1] == '\t') {
			return strings.TrimRight(s[:i], " \t"), s[i:]
		}
	}
	return s, ""
}
