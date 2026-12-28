package domain

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
)

func ValidSort(by string) bool {
	switch by {
	case "port", "pid", "process", "memory", "uptime", "project":
		return true
	}
	return false
}

// Matches searches displayed and detailed fields without modifying the listener.
func (l Listener) Matches(query string) bool {
	if query == "" {
		return true
	}
	q := strings.ToLower(query)
	p := l.Process
	for _, s := range []string{strconv.Itoa(int(l.Port)), strconv.Itoa(int(l.PID)), p.Name, p.Command, p.CWD, p.Git.Root, p.Git.Branch} {
		if strings.Contains(strings.ToLower(s), q) {
			return true
		}
	}
	return false
}

// Sort orders a caller-owned slice with port and PID as deterministic tie breakers.
func Sort(rows []Listener, by string) {
	slices.SortStableFunc(rows, func(a, b Listener) int {
		var n int
		switch by {
		case "pid":
			n = cmp.Compare(a.PID, b.PID)
		case "process":
			n = cmp.Compare(strings.ToLower(a.Process.Name), strings.ToLower(b.Process.Name))
		case "memory":
			n = cmp.Compare(b.Process.MemoryBytes, a.Process.MemoryBytes)
		case "uptime":
			n = cmp.Compare(b.Process.Uptime, a.Process.Uptime)
		case "project":
			n = cmp.Compare(strings.ToLower(a.Process.Project()), strings.ToLower(b.Process.Project()))
		}
		return cmp.Or(n, cmp.Compare(a.Port, b.Port), cmp.Compare(a.PID, b.PID), cmp.Compare(a.Protocol, b.Protocol))
	})
}
