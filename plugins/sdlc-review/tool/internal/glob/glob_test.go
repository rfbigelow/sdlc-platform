package glob

import "testing"

func TestMatch(t *testing.T) {
	cases := []struct {
		pattern, name string
		want          bool
	}{
		// Scenarios from the fact-collectors spec.
		{"**/secrets/**", "deploy/prod/secrets/db.env", true},
		{"config/*.yaml", "config/env/prod.yaml", false},

		{"config/*.yaml", "config/prod.yaml", true},
		{".github/workflows/**", ".github/workflows/ci.yml", true},
		{".github/workflows/**", ".github/workflows/sub/ci.yml", true},
		{".github/workflows/**", ".github/CODEOWNERS", false},
		{"**/*_test.go", "core/engine_test.go", true},
		{"**/*_test.go", "main_test.go", true},
		{"**/*_test.go", "core/engine.go", false},
		{"**/.env*", ".env.local", true},
		{"**/.env*", "svc/.env", true},
		{"*.pem", "key.pem", true},
		{"*.pem", "certs/key.pem", false},
		{"a/**/z", "a/z", true},
		{"a/**/z", "a/b/c/z", true},
		{"a/**/z", "a/b/c/y", false},
		{"file?.txt", "file1.txt", true},
		{"file?.txt", "file12.txt", false},
		{"secrets/", "secrets/a/b", true},
		{"/Makefile", "Makefile", true},
		{"**", "anything/at/all", true},
		{"", "x", false},
		// Brackets and backslashes are literal, never a character class.
		{"[", "[", true},
		{"app/[id]/**", "app/[id]/page.tsx", true},
		{"app/[id]/**", "app/i/page.tsx", false},
		{"bad/[x/**", "bad/[x/f", true},
		{`a\b/*`, `a\b/c`, true},
		{"[a-c].txt", "b.txt", false},
		{"[a-c].txt", "[a-c].txt", true},
	}
	for _, c := range cases {
		if got := Match(c.pattern, c.name); got != c.want {
			t.Errorf("Match(%q, %q) = %v, want %v", c.pattern, c.name, got, c.want)
		}
	}
}

func TestFirst(t *testing.T) {
	p, ok := First([]string{"docs/**", "**/*.pem"}, "certs/key.pem")
	if !ok || p != "**/*.pem" {
		t.Errorf("First = %q, %v", p, ok)
	}
	if _, ok := First(nil, "x"); ok {
		t.Error("First with no patterns matched")
	}
}
