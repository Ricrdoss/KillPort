// Package output renders CLI data without writing any diagnostics.
package output

import (
	"encoding/json"
	"io"

	"github.com/Ricrdoss/KillPort/internal/domain"
)

// Operation describes a single confirmed set of processes. A failure before
// any attempt (for example a declined prompt) leaves Results empty.
type Operation struct {
	Mode    domain.TerminationMode `json:"mode"`
	Port    domain.Port            `json:"port,omitempty"`
	PID     domain.ProcessID       `json:"pid,omitempty"`
	Results []Result               `json:"results"`
	Error   string                 `json:"error,omitempty"`
}

type Result struct {
	PID     domain.ProcessID `json:"pid"`
	Success bool             `json:"success"`
	Error   string           `json:"error,omitempty"`
}

func ListJSON(w io.Writer, rows []domain.Listener) error {
	if rows == nil {
		rows = []domain.Listener{}
	} else {
		var copied []domain.Listener
		for i, row := range rows {
			if row.Endpoints == nil {
				if copied == nil {
					copied = make([]domain.Listener, len(rows))
					copy(copied, rows)
				}
				copied[i].Endpoints = []domain.Endpoint{}
			}
		}
		if copied != nil {
			rows = copied
		}
	}
	return json.NewEncoder(w).Encode(rows)
}

func (op Operation) WriteJSON(w io.Writer) error {
	if op.Results == nil {
		op.Results = []Result{}
	}
	return json.NewEncoder(w).Encode(op)
}
