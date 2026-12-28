package enrichment

import (
	"slices"
	"strings"

	"github.com/Ricrdoss/KillPort/internal/domain"
)

// OmitMemory removes RSS and its field-specific warnings from a caller-owned
// snapshot. Apply it after sorting so an explicit memory sort still works.
func OmitMemory(rows []domain.Listener) {
	for i := range rows {
		p := &rows[i].Process
		p.MemoryBytes = 0
		p.Warnings = slices.DeleteFunc(p.Warnings, func(w string) bool {
			return strings.HasPrefix(w, "memory: ")
		})
	}
}
