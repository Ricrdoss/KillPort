// Package linux reads TCP listener and socket ownership data from procfs.
package linux

import (
	"bufio"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net/netip"
	"strconv"
	"strings"

	"github.com/Ricrdoss/KillPort/internal/domain"
)

type socket struct {
	listener domain.RawListener
	inode    uint64
}

func parseTable(ctx context.Context, r io.Reader, v6 bool, order binary.ByteOrder) ([]socket, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var rows []socket
	var malformed int
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		fields := strings.Fields(scanner.Text())
		if len(fields) < 4 || fields[3] != "0A" {
			continue
		}
		row, ok := parseListener(fields, v6, order)
		if !ok {
			malformed++
			continue
		}
		rows = append(rows, row)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := scanner.Err(); err != nil {
		if len(rows) > 0 || malformed > 0 {
			return rows, fmt.Errorf("%w: %w", domain.ErrPartial, err)
		}
		return nil, err
	}
	if malformed > 0 {
		return rows, fmt.Errorf("%w: %d malformed TCP LISTEN record(s)", domain.ErrPartial, malformed)
	}
	return rows, nil
}

func parseListener(fields []string, v6 bool, order binary.ByteOrder) (socket, bool) {
	if len(fields) < 10 {
		return socket{}, false
	}
	addr, portText, ok := strings.Cut(fields[1], ":")
	if !ok || len(portText) != 4 {
		return socket{}, false
	}
	port, err := strconv.ParseUint(portText, 16, 16)
	if err != nil || port == 0 {
		return socket{}, false
	}
	inode, err := strconv.ParseUint(fields[9], 10, 64)
	if err != nil {
		return socket{}, false
	}
	endpoint, ok := decodeAddress(addr, v6, order)
	if !ok {
		return socket{}, false
	}
	return socket{
		listener: domain.RawListener{
			Protocol: domain.ProtocolTCP,
			Port:     domain.Port(port),
			Endpoint: endpoint,
		},
		inode: inode,
	}, true
}

// procfs prints each native-endian 32-bit word separately, including for IPv6.
func decodeAddress(s string, v6 bool, order binary.ByteOrder) (domain.Endpoint, bool) {
	n, family := 4, domain.IPv4
	if v6 {
		n, family = 16, domain.IPv6
	}
	if len(s) != 2*n {
		return domain.Endpoint{}, false
	}
	var buf [16]byte
	for i := 0; i < n; i += 4 {
		v, err := strconv.ParseUint(s[2*i:2*i+8], 16, 32)
		if err != nil {
			return domain.Endpoint{}, false
		}
		order.PutUint32(buf[i:], uint32(v))
	}
	addr, ok := netip.AddrFromSlice(buf[:n])
	if !ok {
		return domain.Endpoint{}, false
	}
	return domain.Endpoint{Address: addr.String(), Family: family}, true
}
