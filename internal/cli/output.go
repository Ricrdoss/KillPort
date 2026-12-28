package cli

import (
	"errors"
	"io/fs"
	"strings"

	"github.com/Ricrdoss/KillPort/internal/domain"
)

func diagnostic(err error) string {
	return domain.SafeText(strings.ReplaceAll(err.Error(), "\n", ". "))
}

func exitCode(err error) int {
	switch {
	case err == nil:
		return 0
	case errors.Is(err, domain.ErrPartial):
		return 6
	case errors.Is(err, domain.ErrInvalid):
		return 2
	case errors.Is(err, domain.ErrNotFound):
		return 3
	case errors.Is(err, domain.ErrPermission), errors.Is(err, fs.ErrPermission):
		return 4
	case errors.Is(err, domain.ErrUnsupported):
		return 5
	case errors.Is(err, domain.ErrTermination), errors.Is(err, domain.ErrUnsafe), errors.Is(err, domain.ErrChanged):
		return 7
	default:
		return 1
	}
}
