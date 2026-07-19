package shell

import (
	"os"
	"sort"
	"strings"
)

// matchPat matches s against a shell pattern. The pattern may contain
// backslash escapes (a backslash makes the next character literal),
// *, ?, and [...] character classes.
func matchPat(pat, s string) bool {
	return matchRunes([]rune(pat), []rune(s))
}

func matchRunes(p, s []rune) bool {
	for len(p) > 0 {
		switch p[0] {
		case '*':
			for len(p) > 0 && p[0] == '*' {
				p = p[1:]
			}
			if len(p) == 0 {
				return true
			}
			for k := 0; k <= len(s); k++ {
				if matchRunes(p, s[k:]) {
					return true
				}
			}
			return false
		case '?':
			if len(s) == 0 {
				return false
			}
			p, s = p[1:], s[1:]
		case '[':
			ok, rest, valid := matchClass(p, s)
			if !valid {
				// literal [
				if len(s) == 0 || s[0] != '[' {
					return false
				}
				p, s = p[1:], s[1:]
				continue
			}
			if !ok {
				return false
			}
			p, s = rest, s[1:]
		case '\\':
			if len(p) > 1 {
				if len(s) == 0 || s[0] != p[1] {
					return false
				}
				p, s = p[2:], s[1:]
			} else {
				if len(s) == 0 || s[0] != '\\' {
					return false
				}
				p, s = p[1:], s[1:]
			}
		default:
			if len(s) == 0 || s[0] != p[0] {
				return false
			}
			p, s = p[1:], s[1:]
		}
	}
	return len(s) == 0
}

// matchClass matches s[0] against a [...] class at the start of p.
// Returns (matched, pattern after class, class was well-formed).
func matchClass(p, s []rune) (bool, []rune, bool) {
	i := 1
	neg := false
	if i < len(p) && (p[i] == '!' || p[i] == '^') {
		neg = true
		i++
	}
	// find closing ]; a ] right after [ or [! is literal
	start := i
	end := -1
	for j := i; j < len(p); j++ {
		if p[j] == ']' && j > start {
			end = j
			break
		}
		if p[j] == '\\' {
			j++
		}
	}
	if end < 0 {
		return false, nil, false
	}
	if len(s) == 0 {
		return false, nil, true
	}
	c := s[0]
	matched := false
	for j := start; j < end; {
		r := p[j]
		if r == '\\' && j+1 < end {
			j++
			r = p[j]
		}
		if j+2 < end && p[j+1] == '-' {
			hi := p[j+2]
			if hi == '\\' && j+3 < end {
				j++
				hi = p[j+2]
			}
			if r <= c && c <= hi {
				matched = true
			}
			j += 3
			continue
		}
		if r == c {
			matched = true
		}
		j++
	}
	if neg {
		matched = !matched
	}
	return matched, p[end+1:], true
}

// hasGlobChar reports whether pat has an unescaped glob character.
func hasGlobChar(pat string) bool {
	for i := 0; i < len(pat); i++ {
		switch pat[i] {
		case '\\':
			i++
		case '*', '?', '[':
			return true
		}
	}
	return false
}

// escapeGlob backslash-escapes glob special chars so quoted text is literal
// in a pattern context.
func escapeGlob(s string) string {
	if !strings.ContainsAny(s, `*?[\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '*', '?', '[', '\\':
			b.WriteByte('\\')
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func unescapeGlob(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			i++
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// globPattern expands a pattern (with backslash escapes) against the
// filesystem. Returns nil if nothing matched.
func globPattern(pat string) []string {
	dirOnly := strings.HasSuffix(pat, "/")
	pat = strings.TrimRight(pat, "/")
	if pat == "" {
		if dirOnly {
			return []string{"/"}
		}
		return nil
	}
	var dirs []string
	if strings.HasPrefix(pat, "/") {
		dirs = []string{"/"}
		pat = strings.TrimLeft(pat, "/")
	} else {
		dirs = []string{"."}
	}
	segs := strings.Split(pat, "/")
	for _, seg := range segs {
		if seg == "" {
			continue
		}
		var next []string
		if !hasGlobChar(seg) {
			lit := unescapeGlob(seg)
			for _, d := range dirs {
				cand := joinPath(d, lit)
				if _, err := os.Lstat(cand); err == nil {
					next = append(next, cand)
				}
			}
		} else {
			for _, d := range dirs {
				ents, err := os.ReadDir(d)
				if err != nil {
					continue
				}
				for _, e := range ents {
					name := e.Name()
					if strings.HasPrefix(name, ".") && !strings.HasPrefix(seg, ".") {
						continue
					}
					if matchPat(seg, name) {
						next = append(next, joinPath(d, name))
					}
				}
			}
		}
		dirs = next
		if len(dirs) == 0 {
			return nil
		}
	}
	if dirOnly {
		var out []string
		for _, d := range dirs {
			if fi, err := os.Stat(d); err == nil && fi.IsDir() {
				out = append(out, d+"/")
			}
		}
		dirs = out
	}
	sort.Strings(dirs)
	return dirs
}

func joinPath(dir, name string) string {
	switch dir {
	case ".":
		return name
	case "/":
		return "/" + name
	default:
		return dir + "/" + name
	}
}
