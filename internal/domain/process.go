// Package domain describes local processes and listening sockets.
package domain

import "time"

type ProcessID int

type GitInfo struct {
	IsRepository bool   `json:"is_repository"`
	Root         string `json:"root,omitempty"`
	Branch       string `json:"branch,omitempty"`
	Detached     bool   `json:"detached,omitempty"`
}

type ProcessInfo struct {
	PID          ProcessID     `json:"pid"`
	Name         string        `json:"name"`
	Command      string        `json:"command,omitempty"`
	Args         []string      `json:"args,omitempty"`
	Executable   string        `json:"executable,omitempty"`
	CWD          string        `json:"cwd,omitempty"`
	MemoryBytes  uint64        `json:"memory_bytes,omitempty"`
	StartedAt    time.Time     `json:"started_at,omitzero"`
	Uptime       time.Duration `json:"uptime,omitempty"`
	Git          GitInfo       `json:"git"`
	IsAccessible bool          `json:"is_accessible"`
	System       bool          `json:"system,omitempty"`
	Warnings     []string      `json:"warnings,omitempty"`
}

type TerminationMode string

const (
	Graceful TerminationMode = "graceful"
	Force    TerminationMode = "force"
)

func (id ProcessID) Valid() bool { return id > 0 && id <= 1<<31-1 }
