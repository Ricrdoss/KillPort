package domain

import (
	"fmt"
	"math"
	"path"
	"strings"
	"time"
	"unicode"
)

// SafeText makes control characters inert before writing untrusted fields to a terminal.
func SafeText(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || r == '\u2028' || r == '\u2029' {
			return '�'
		}
		return r
	}, s)
}

func (p ProcessInfo) Project() string {
	dir := p.CWD
	if p.Git.Root != "" {
		dir = p.Git.Root
	}
	if dir == "" {
		return "—"
	}
	name := path.Base(strings.ReplaceAll(dir, "\\", "/"))
	if p.Git.Detached {
		if p.Git.Branch == "" {
			return name + " (detached)"
		}
		return name + " (detached: " + p.Git.Branch + ")"
	}
	if p.Git.Branch != "" {
		return name + " (" + p.Git.Branch + ")"
	}
	return name
}

func FormatMemory(b uint64) string {
	const (
		kb = 1 << 10
		mb = 1 << 20
		gb = 1 << 30
		tb = 1 << 40
	)
	switch {
	case b == 0:
		return "—"
	case b < kb:
		return fmt.Sprintf("%d B", b)
	case b < mb:
		if v := math.RoundToEven(float64(b) / kb); v < 1024 {
			return fmt.Sprintf("%.0f KB", v)
		}
		return "1 MB"
	case b < gb:
		if v := math.RoundToEven(float64(b) / mb); v < 1024 {
			return fmt.Sprintf("%.0f MB", v)
		}
		return "1.0 GB"
	case b < tb:
		if math.RoundToEven(float64(b)/gb*10) < 10240 {
			return fmt.Sprintf("%.1f GB", float64(b)/gb)
		}
		return "1.0 TB"
	default:
		return fmt.Sprintf("%.1f TB", float64(b)/tb)
	}
}

func FormatUptime(d time.Duration) string {
	switch {
	case d <= 0:
		return "—"
	case d < time.Minute:
		return fmt.Sprintf("%ds", d/time.Second)
	case d < time.Hour:
		return fmt.Sprintf("%dm", d/time.Minute)
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh", d/time.Hour)
	default:
		return fmt.Sprintf("%dd", d/(24*time.Hour))
	}
}
