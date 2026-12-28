// Package darwin discovers macOS TCP listeners using lsof machine fields.
package darwin

import (
	"bytes"
	"fmt"
	"net"
	"strings"

	"github.com/Ricrdoss/KillPort/internal/domain"
)

// Parse NUL-terminated fields, not whitespace columns. Process names may
// contain spaces and newlines, and cannot create extra PID or file records.
// Usable rows are retained, and any corrupt, lost, or truncated record causes
// a domain.ErrPartial-wrapped error so callers never treat partial tables as complete.
func parseFields(data []byte) ([]domain.RawListener, error) {
	if len(data) == 0 {
		return nil, nil
	}
	var rows []domain.RawListener
	var dropped int
	var sawField bool

	var hasProc, procValid, procHasName, procHasFile bool
	var pid domain.ProcessID
	var name string

	var inFile, fileCorrupt, hasKind, hasAddr bool
	var kind, address string

	flushFile := func() {
		if !inFile {
			return
		}
		defer func() {
			inFile, fileCorrupt, hasKind, hasAddr = false, false, false, false
			kind, address = "", ""
		}()
		if fileCorrupt || !procValid || !hasKind || !hasAddr {
			dropped++
			return
		}
		endpoint, port, ok := parseEndpoint(kind, address)
		if !ok {
			dropped++
			return
		}
		rows = append(rows, domain.RawListener{
			PID:      pid,
			Name:     name,
			Protocol: domain.ProtocolTCP,
			Port:     port,
			Endpoint: endpoint,
		})
	}

	flushProc := func() {
		flushFile()
		if hasProc && !procHasFile {
			dropped++
		}
		hasProc, procValid, procHasName, procHasFile = false, false, false, false
		pid, name = 0, ""
	}

	for len(data) > 0 {
		field, rest, found := bytes.Cut(data, []byte{0})
		if !found {
			if !sawField || (!bytes.Equal(data, []byte{'\n'}) && !bytes.Equal(data, []byte("\r\n"))) {
				dropped++
			}
			break
		}
		data = rest
		newLine := false
		if sawField {
			if bytes.HasPrefix(field, []byte("\r\n")) {
				field = field[2:]
				newLine = true
			} else if bytes.HasPrefix(field, []byte{'\n'}) {
				field = field[1:]
				newLine = true
			}
		}
		sawField = true
		if len(field) == 0 {
			dropped++
			continue
		}
		value := string(field[1:])
		switch field[0] {
		case 'p':
			flushProc()
			hasProc = true
			parsed, err := domain.ParsePID(value)
			if err == nil {
				pid = parsed
				procValid = true
			}
		case 'c':
			if !hasProc {
				dropped++
				continue
			}
			if inFile {
				if !newLine {
					fileCorrupt = true
				}
				flushFile()
				procValid = false
				dropped++
				continue
			}
			if procHasName || procHasFile {
				procValid = false
				dropped++
				continue
			}
			procHasName = true
			name = domain.SafeText(value)
		case 'f':
			flushFile()
			if !hasProc {
				dropped++
				continue
			}
			procHasFile = true
			inFile = true
			if value == "" {
				fileCorrupt = true
			}
		case 't':
			if !inFile {
				dropped++
				continue
			}
			if hasKind {
				fileCorrupt = true
				continue
			}
			hasKind = true
			kind = value
		case 'n':
			if !inFile {
				dropped++
				continue
			}
			if hasAddr {
				fileCorrupt = true
				continue
			}
			hasAddr = true
			address = value
		default:
			if inFile {
				fileCorrupt = true
			} else {
				dropped++
			}
		}
	}
	flushProc()
	if dropped > 0 {
		return rows, fmt.Errorf("%w: lsof output contained %d malformed or truncated record(s)", domain.ErrPartial, dropped)
	}
	return rows, nil
}

func parseEndpoint(kind, address string) (domain.Endpoint, domain.Port, bool) {
	var wantFamily domain.AddressFamily
	switch kind {
	case "IPv4":
		wantFamily = domain.IPv4
	case "IPv6":
		wantFamily = domain.IPv6
	default:
		return domain.Endpoint{}, 0, false
	}
	host, p, err := net.SplitHostPort(address)
	if err != nil {
		return domain.Endpoint{}, 0, false
	}
	port, err := domain.ParsePort(p)
	if err != nil {
		return domain.Endpoint{}, 0, false
	}
	if host == "*" {
		if !strings.HasPrefix(address, "*:") {
			return domain.Endpoint{}, 0, false
		}
		host = "0.0.0.0"
		if wantFamily == domain.IPv6 {
			host = "::"
		}
	}
	e, err := (domain.Endpoint{Address: host}).Normalize()
	if err != nil || e.Family != wantFamily {
		return domain.Endpoint{}, 0, false
	}
	return e, port, true
}
