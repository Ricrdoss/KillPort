// Package tui provides KillPort's interactive terminal interface.
package tui

import (
	"context"
	"errors"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/Ricrdoss/KillPort/internal/config"
	"github.com/Ricrdoss/KillPort/internal/domain"
	"github.com/Ricrdoss/KillPort/internal/service"
	"github.com/Ricrdoss/KillPort/internal/tui/components"
)

// Desktop handles local browser and clipboard operations outside the UI.
type Desktop interface {
	Open(context.Context, domain.Port) error
	Copy(context.Context, string) error
}

// Run displays the alternate screen until quit or cancellation. The model's
// child context also cancels commands still running when the user quits.
func Run(ctx context.Context, api service.API, cfg config.Config, desktop Desktop) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	return newModel(ctx, api, cfg, desktop).run()
}

func (m *model) run(opts ...tea.ProgramOption) error {
	opts = append(opts, tea.WithContext(m.ctx), tea.WithAltScreen())
	p := tea.NewProgram(m, opts...)
	_, err := p.Run()
	// SIGINT may reach Bubble Tea's signal handler before the application
	// context is cancelled. Treat it like a Ctrl+C keystroke.
	if errors.Is(err, tea.ErrInterrupted) {
		return nil
	}
	// Bubble Tea handles normal exit, cancellation and panics. An input
	// reader startup error after Init can return before its event loop.
	if err != nil && m.started && !errors.Is(err, tea.ErrProgramKilled) {
		return errors.Join(err, p.ReleaseTerminal())
	}
	return err
}

type screen int

const (
	list screen = iota
	inspect
	help
)

type model struct {
	ctx           context.Context
	api           service.API
	cfg           config.Config
	desktop       Desktop
	styles        components.Styles
	width, height int

	rows          []domain.Listener
	visible       []int // indexes into the unfiltered service snapshot
	ports         int
	selected, top int
	filter        textinput.Model
	screen        screen
	scroll        int
	confirm       *confirmation

	started, loading, queued bool
	updated                  time.Time
	warning                  string
	busy                     string
	stopping                 bool
	notice                   string
	noticeID                 uint64
}

func newModel(ctx context.Context, api service.API, cfg config.Config, desktop Desktop) *model {
	return &model{
		ctx: ctx, api: api, cfg: cfg, desktop: desktop,
		styles: newStyles(cfg.Theme), filter: newFilter(),
	}
}

func (m *model) Init() tea.Cmd {
	m.started = true
	return tea.Batch(m.refresh(false), m.tick())
}

func (m *model) current() (domain.Listener, bool) {
	if len(m.visible) == 0 {
		return domain.Listener{}, false
	}
	return m.rows[m.visible[m.selected]], true
}
