// Package config loads optional, strictly validated per-user preferences.
package config

import "time"

type Config struct {
	RefreshInterval     time.Duration `yaml:"refresh_interval"`
	TerminationTimeout  time.Duration `yaml:"termination_timeout"`
	ShowIPv6            bool          `yaml:"show_ipv6"`
	ShowSystemProcesses bool          `yaml:"show_system_processes"`
	GitDetection        bool          `yaml:"git_detection"`
	MemoryDisplay       bool          `yaml:"memory_display"`
	DefaultSort         string        `yaml:"default_sort"`
	ConfirmForceKill    bool          `yaml:"confirm_force_kill"`
	Theme               string        `yaml:"theme"`
}

func Defaults() Config {
	return Config{RefreshInterval: 2 * time.Second, TerminationTimeout: 3 * time.Second, ShowIPv6: true, GitDetection: true, MemoryDisplay: true, DefaultSort: "port", ConfirmForceKill: true, Theme: "auto"}
}
