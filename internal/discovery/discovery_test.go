package discovery

import (
	"context"

	"github.com/Ricrdoss/KillPort/internal/domain"
)

type snapshot struct {
	records []domain.RawListener
	err     error
}

func (s snapshot) ListListeners(context.Context) ([]domain.RawListener, error) {
	return s.records, s.err
}

var _ ListenerProvider = snapshot{}

func raw(pid domain.ProcessID, address string) domain.RawListener {
	return domain.RawListener{PID: pid, Port: 3000, Protocol: domain.ProtocolTCP, Endpoint: domain.Endpoint{Address: address}}
}
