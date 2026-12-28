package discovery

import (
	"cmp"
	"slices"

	"github.com/Ricrdoss/KillPort/internal/domain"
)

type listenerKey struct {
	pid      domain.ProcessID
	protocol domain.Protocol
	port     domain.Port
}

// group keeps each distinct owner of a shared port. PID zero denotes unresolved
// ownership and is never usable as a termination target.
func group(raw []domain.RawListener) ([]domain.Listener, bool) {
	groups := make(map[listenerKey]int)
	owners := make(map[domain.Port]int)
	rows := make([]domain.Listener, 0, len(raw))
	invalid := false
	for _, r := range raw {
		e, err := r.Endpoint.Normalize()
		if err != nil || r.Port == 0 || r.Protocol != domain.ProtocolTCP || (r.PID != 0 && !r.PID.Valid()) {
			invalid = true
			continue
		}
		key := listenerKey{r.PID, r.Protocol, r.Port}
		i, ok := groups[key]
		if !ok {
			i = len(rows)
			groups[key] = i
			p := domain.ProcessInfo{PID: r.PID, Name: r.Name, System: r.PID == 1}
			if p.Name == "" {
				p.Name = "<unknown>"
			}
			if r.PID == 0 {
				p.Warnings = []string{"Owner unavailable. Permission may be required."}
			} else {
				owners[r.Port]++
			}
			rows = append(rows, domain.Listener{PID: r.PID, Port: r.Port, Protocol: r.Protocol, Process: p})
		}
		rows[i].Endpoints = append(rows[i].Endpoints, e)
	}
	for i := range rows {
		rows[i].KnownOwners = owners[rows[i].Port]
		endpoints := rows[i].Endpoints
		slices.SortFunc(endpoints, func(a, b domain.Endpoint) int {
			return cmp.Or(cmp.Compare(a.Family, b.Family), cmp.Compare(a.Address, b.Address))
		})
		rows[i].Endpoints = slices.Compact(endpoints)
	}
	domain.Sort(rows, "port")
	return rows, invalid
}
