package domain

import (
	"net"
	"net/netip"
	"strconv"
)

type AddressFamily string

const (
	IPv4 AddressFamily = "ipv4"
	IPv6 AddressFamily = "ipv6"
)

type Endpoint struct {
	Address string        `json:"address"`
	Family  AddressFamily `json:"family"`
}

// Normalize canonicalizes addresses while retaining the socket's address family,
// including IPv4-mapped IPv6 listeners and scoped IPv6 addresses.
func (e Endpoint) Normalize() (Endpoint, error) {
	a, err := netip.ParseAddr(e.Address)
	if err != nil {
		return Endpoint{}, err
	}
	e.Address = a.String()
	e.Family = IPv6
	if a.Is4() {
		e.Family = IPv4
	}
	return e, nil
}

func (e Endpoint) HostPort(p Port) string {
	return net.JoinHostPort(e.Address, strconv.Itoa(int(p)))
}
