package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/Ricrdoss/KillPort/internal/domain"
)

const (
	maxConfigBytes        = 64 << 10
	minRefreshInterval    = 250 * time.Millisecond
	maxRefreshInterval    = time.Hour
	minTerminationTimeout = 100 * time.Millisecond
	maxTerminationTimeout = time.Minute
)

func Path() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "killport", "config.yaml"), nil
}

func Load(path string) (Config, error) {
	defaults := Defaults()
	f, err := openConfigFile(path)
	if errors.Is(err, os.ErrNotExist) {
		if info, lerr := os.Lstat(path); lerr == nil && info.Mode()&os.ModeSymlink != 0 {
			return defaults, fmt.Errorf("%s: broken symbolic link", path)
		}
		return defaults, nil
	}
	if err != nil {
		return defaults, err
	}
	defer func() { _ = f.Close() }()

	info, err := f.Stat()
	if err != nil {
		return defaults, err
	}
	if !info.Mode().IsRegular() {
		return defaults, fmt.Errorf("%s: expected a regular configuration file", path)
	}
	if info.Size() > maxConfigBytes {
		return defaults, fmt.Errorf("%s: configuration exceeds 64 KiB", path)
	}

	data, err := io.ReadAll(io.LimitReader(f, maxConfigBytes+1))
	if err != nil {
		return defaults, err
	}
	if len(data) > maxConfigBytes {
		return defaults, fmt.Errorf("%s: configuration exceeds 64 KiB", path)
	}

	c := defaults
	if err := decode(data, &c); err != nil {
		return defaults, fmt.Errorf("%s: %w", path, err)
	}
	return c, nil
}

func decode(data []byte, c *Config) error {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	var doc yaml.Node
	err := dec.Decode(&doc)
	if errors.Is(err, io.EOF) {
		// Empty, whitespace-only, and comment-only files use defaults.
		return nil
	}
	if err != nil {
		return err
	}
	var extra yaml.Node
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return errors.New("expected a single YAML document")
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) != 1 {
		return errors.New("configuration must be a YAML mapping")
	}

	root := doc.Content[0]
	if root.Kind == yaml.ScalarNode && root.ShortTag() == "!!null" {
		return errors.New("configuration cannot be null")
	}
	if root.Kind != yaml.MappingNode || root.ShortTag() != "!!map" {
		return errors.New("configuration must be a YAML mapping")
	}

	seen := make(map[string]struct{}, len(root.Content)/2)
	for i := 0; i+1 < len(root.Content); i += 2 {
		key := root.Content[i]
		val := root.Content[i+1]

		if key.Kind != yaml.ScalarNode || key.ShortTag() != "!!str" {
			if key.ShortTag() == "!!merge" {
				return fmt.Errorf("line %d: merge keys are not supported", key.Line)
			}
			return fmt.Errorf("line %d: configuration key must be a string", key.Line)
		}
		name := key.Value
		if _, dup := seen[name]; dup {
			return fmt.Errorf("line %d: duplicate configuration key %q", key.Line, name)
		}
		seen[name] = struct{}{}
		if !isKnownKey(name) {
			return fmt.Errorf("line %d: unknown configuration key %q", key.Line, name)
		}

		if val.Kind == yaml.AliasNode {
			if val.Alias == nil {
				return fmt.Errorf("line %d: invalid alias for %s", val.Line, name)
			}
			val = val.Alias
		}
		if val.Kind != yaml.ScalarNode {
			return fmt.Errorf("line %d: %s must be a scalar value", val.Line, name)
		}
		if val.ShortTag() == "!!null" {
			return fmt.Errorf("line %d: %s cannot be null", val.Line, name)
		}

		switch name {
		case "refresh_interval":
			d, err := decodeDuration(name, val)
			if err != nil {
				return err
			}
			c.RefreshInterval = d
		case "termination_timeout":
			d, err := decodeDuration(name, val)
			if err != nil {
				return err
			}
			c.TerminationTimeout = d
		case "show_ipv6":
			b, err := decodeBool(name, val)
			if err != nil {
				return err
			}
			c.ShowIPv6 = b
		case "show_system_processes":
			b, err := decodeBool(name, val)
			if err != nil {
				return err
			}
			c.ShowSystemProcesses = b
		case "git_detection":
			b, err := decodeBool(name, val)
			if err != nil {
				return err
			}
			c.GitDetection = b
		case "memory_display":
			b, err := decodeBool(name, val)
			if err != nil {
				return err
			}
			c.MemoryDisplay = b
		case "default_sort":
			s, err := decodeString(name, val)
			if err != nil {
				return err
			}
			c.DefaultSort = s
		case "confirm_force_kill":
			b, err := decodeBool(name, val)
			if err != nil {
				return err
			}
			c.ConfirmForceKill = b
		case "theme":
			s, err := decodeString(name, val)
			if err != nil {
				return err
			}
			c.Theme = s
		}
	}

	return validate(*c)
}

func isKnownKey(name string) bool {
	switch name {
	case "refresh_interval",
		"termination_timeout",
		"show_ipv6",
		"show_system_processes",
		"git_detection",
		"memory_display",
		"default_sort",
		"confirm_force_kill",
		"theme":
		return true
	}
	return false
}

func validate(c Config) error {
	switch {
	case c.RefreshInterval < minRefreshInterval || c.RefreshInterval > maxRefreshInterval:
		return errors.New("refresh_interval must be between 250ms and 1h")
	case c.TerminationTimeout < minTerminationTimeout || c.TerminationTimeout > maxTerminationTimeout:
		return errors.New("termination_timeout must be between 100ms and 1m")
	case !domain.ValidSort(c.DefaultSort):
		return errors.New("invalid default_sort")
	case !c.ConfirmForceKill:
		return errors.New("confirm_force_kill must be true")
	case c.Theme != "auto" && c.Theme != "plain":
		return errors.New("theme must be auto or plain")
	}
	return nil
}

func decodeDuration(key string, val *yaml.Node) (time.Duration, error) {
	if val.ShortTag() != "!!str" {
		return 0, fmt.Errorf("line %d: %s must be a duration string", val.Line, key)
	}
	d, err := time.ParseDuration(val.Value)
	if err != nil {
		return 0, fmt.Errorf("line %d: invalid %s: %w", val.Line, key, err)
	}
	return d, nil
}

func decodeBool(key string, val *yaml.Node) (bool, error) {
	if val.ShortTag() != "!!bool" {
		return false, fmt.Errorf("line %d: %s must be a boolean", val.Line, key)
	}
	var b bool
	if err := val.Decode(&b); err != nil {
		return false, fmt.Errorf("line %d: invalid %s: %w", val.Line, key, err)
	}
	return b, nil
}

func decodeString(key string, val *yaml.Node) (string, error) {
	if val.ShortTag() != "!!str" {
		return "", fmt.Errorf("line %d: %s must be a string", val.Line, key)
	}
	var s string
	if err := val.Decode(&s); err != nil {
		return "", fmt.Errorf("line %d: invalid %s: %w", val.Line, key, err)
	}
	return s, nil
}
