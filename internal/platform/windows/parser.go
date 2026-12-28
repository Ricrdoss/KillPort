// Package windows discovers TCP listeners via the Windows IP Helper API.
package windows

import (
	"encoding/binary"
	"errors"
	"fmt"
	"net/netip"
	"strconv"

	"github.com/Ricrdoss/KillPort/internal/domain"
)

// MIB_TCPTABLE_OWNER_PID and MIB_TCP6TABLE_OWNER_PID contain a DWORD
// count followed by fixed-size rows. Ports occupy the first two bytes
// of their DWORD in network byte order; addresses already contain IP bytes.
func parseTable(buf []byte, v6 bool) ([]domain.RawListener, error) {
	size, addr, ipLen, port, state, pid := 24, 4, 4, 8, 0, 20
	family := domain.IPv4
	if v6 {
		size, addr, ipLen, port, state, pid = 56, 0, 16, 20, 48, 52
		family = domain.IPv6
	}
	if len(buf) < 4 {
		return nil, errors.New("missing TCP table count")
	}
	count := uint64(binary.LittleEndian.Uint32(buf))
	if count > uint64((len(buf)-4)/size) {
		return nil, errors.New("truncated TCP table")
	}
	rows := make([]domain.RawListener, 0, min(int(count), 1024))
	var zeroPorts, invalidPIDs int
	for i := 0; i < int(count); i++ {
		row := buf[4+i*size : 4+(i+1)*size]
		if binary.LittleEndian.Uint32(row[state:]) != 2 {
			continue
		} // MIB_TCP_STATE_LISTEN
		p := binary.BigEndian.Uint16(row[port:])
		if p == 0 {
			zeroPorts++
			continue
		}
		ip, ok := netip.AddrFromSlice(row[addr : addr+ipLen])
		if !ok {
			return nil, errors.New("invalid IP address in TCP table")
		}
		if v6 {
			if scope := binary.LittleEndian.Uint32(row[16:]); scope != 0 {
				ip = ip.WithZone(strconv.FormatUint(uint64(scope), 10))
			}
		}
		rawPID := binary.LittleEndian.Uint32(row[pid:])
		owner := domain.ProcessID(rawPID)
		if rawPID != 0 && !owner.Valid() {
			owner = 0
			invalidPIDs++
		}
		rows = append(rows, domain.RawListener{Protocol: domain.ProtocolTCP, PID: owner, Port: domain.Port(p), Endpoint: domain.Endpoint{Address: ip.String(), Family: family}})
	}
	var partial []error
	if zeroPorts > 0 {
		partial = append(partial, fmt.Errorf("skipped %d listening row(s) with port 0", zeroPorts))
	}
	if invalidPIDs > 0 {
		partial = append(partial, fmt.Errorf("cleared %d invalid owner PID(s)", invalidPIDs))
	}
	if len(partial) > 0 {
		return rows, fmt.Errorf("%w: %w", domain.ErrPartial, errors.Join(partial...))
	}
	return rows, nil
}
