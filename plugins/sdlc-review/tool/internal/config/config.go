// Package config loads a project's .sdlc/config.json.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// RelPath is the config file's location inside a project.
const RelPath = ".sdlc/config.json"

// SchemaVersion is the only config version this tool reads.
const SchemaVersion = 1

// DefaultCheckTimeoutSeconds applies when the config sets no timeout.
const DefaultCheckTimeoutSeconds = 600

// ErrNotFound means the project has no config file.
var ErrNotFound = errors.New("no " + RelPath + " in project")

// Checks holds the project's check commands. An empty string means the
// check is not configured.
type Checks struct {
	Build string `json:"build"`
	Test  string `json:"test"`
	Lint  string `json:"lint"`
}

// Config is the per-project configuration.
type Config struct {
	SchemaVersion       int      `json:"schemaVersion"`
	ProtectedPaths      []string `json:"protectedPaths"`
	TestPatterns        []string `json:"testPatterns"`
	Checks              Checks   `json:"checks"`
	CheckTimeoutSeconds int      `json:"checkTimeoutSeconds"`
}

// Load reads and validates the config of the project at repo. It returns
// ErrNotFound when the file does not exist.
func Load(repo string) (*Config, error) {
	data, err := os.ReadFile(filepath.Join(repo, RelPath))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return Parse(data)
}

// Parse decodes and validates config file contents.
func Parse(data []byte) (*Config, error) {
	var c Config
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, fmt.Errorf("%s: %w", RelPath, err)
	}
	if c.SchemaVersion != SchemaVersion {
		return nil, fmt.Errorf("%s: unsupported schemaVersion %d (this tool reads %d)", RelPath, c.SchemaVersion, SchemaVersion)
	}
	for field, patterns := range map[string][]string{"protectedPaths": c.ProtectedPaths, "testPatterns": c.TestPatterns} {
		for i, p := range patterns {
			if strings.TrimSpace(p) == "" {
				return nil, fmt.Errorf("%s: %s[%d] is empty", RelPath, field, i)
			}
		}
	}
	if c.CheckTimeoutSeconds < 0 {
		return nil, fmt.Errorf("%s: checkTimeoutSeconds must not be negative", RelPath)
	}
	if c.CheckTimeoutSeconds == 0 {
		c.CheckTimeoutSeconds = DefaultCheckTimeoutSeconds
	}
	return &c, nil
}
