package domain

import (
	"fmt"
	"strconv"
)

type Port uint16
type Protocol string

const ProtocolTCP Protocol = "tcp"

type RawListener struct {
	Port     Port
	Protocol Protocol
	PID      ProcessID
	Endpoint Endpoint
	Name     string
}

type Listener struct {
	Port      Port        `json:"port"`
	Protocol  Protocol    `json:"protocol"`
	PID       ProcessID   `json:"pid"`
	Endpoints []Endpoint  `json:"endpoints"`
	Process   ProcessInfo `json:"process"`
	// KnownOwners counts distinct identified PIDs on this port before display
	// filters. Unresolved sockets may belong to additional processes.
	KnownOwners int `json:"-"`
}

func ParsePort(s string) (Port, error) {
	n, err := strconv.ParseUint(s, 10, 16)
	if err != nil || n == 0 {
		return 0, fmt.Errorf("%w: port must be 1–65535", ErrInvalid)
	}
	return Port(n), nil
}

func ParsePID(s string) (ProcessID, error) {
	n, err := strconv.ParseUint(s, 10, 31)
	if err != nil || n == 0 {
		return 0, fmt.Errorf("%w: PID must be 1–2147483647", ErrInvalid)
	}
	return ProcessID(n), nil
}

func (l Listener) URL() string { return fmt.Sprintf("http://localhost:%d", l.Port) }
