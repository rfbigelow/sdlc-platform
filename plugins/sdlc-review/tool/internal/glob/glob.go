// Package glob matches repository-relative paths against patterns.
//
// Within one path segment, * matches any run of characters and ? matches one
// character. A segment that is exactly ** matches any number of segments,
// including none. A pattern ending in / matches everything beneath it.
// Every other character, including [ ] and \, matches itself, so paths
// such as app/[id]/page.tsx can be written as they are.
package glob

import (
	"path"
	"strings"
)

// Match reports whether name matches pattern. An empty pattern matches nothing.
func Match(pattern, name string) bool {
	pattern = strings.TrimPrefix(pattern, "/")
	if strings.HasSuffix(pattern, "/") {
		pattern += "**"
	}
	if pattern == "" || name == "" {
		return false
	}
	return match(strings.Split(pattern, "/"), strings.Split(name, "/"))
}

// literal escapes the characters path.Match would otherwise treat as a
// character class or an escape.
var literal = strings.NewReplacer(`\`, `\\`, `[`, `\[`)

func match(pat, segs []string) bool {
	for len(pat) > 0 {
		if pat[0] == "**" {
			rest := pat[1:]
			if len(rest) == 0 {
				return true
			}
			for i := 0; i <= len(segs); i++ {
				if match(rest, segs[i:]) {
					return true
				}
			}
			return false
		}
		if len(segs) == 0 {
			return false
		}
		if ok, err := path.Match(literal.Replace(pat[0]), segs[0]); err != nil || !ok {
			return false
		}
		pat, segs = pat[1:], segs[1:]
	}
	return len(segs) == 0
}

// First returns the first pattern that matches name.
func First(patterns []string, name string) (string, bool) {
	for _, p := range patterns {
		if Match(p, name) {
			return p, true
		}
	}
	return "", false
}
