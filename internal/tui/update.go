package tui

import (
	"context"
	"errors"
	"fmt"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/Ricrdoss/KillPort/internal/domain"
	"github.com/Ricrdoss/KillPort/internal/service"
)

type tickMsg struct{}
type expireMsg uint64

type listMsg struct {
	rows []domain.Listener
	err  error
	at   time.Time
}

type resultMsg struct {
	success, failure string
	err              error
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = max(0, msg.Width), max(0, msg.Height)
	case tea.KeyMsg:
		cmd = m.key(msg)
	case tickMsg:
		cmd = tea.Batch(m.refresh(false), m.tick())
	case listMsg:
		m.loading = false
		m.receive(msg)
		if m.queued {
			cmd = m.refresh(true)
		}
	case resultMsg:
		m.busy = ""
		if msg.err != nil {
			cmd = m.notify(msg.failure+" · "+domain.SafeText(msg.err.Error()), true)
		} else {
			cmd = m.notify(msg.success, false)
		}
		if m.stopping {
			m.stopping = false
			cmd = tea.Batch(cmd, m.refresh(true))
		}
	case expireMsg:
		if uint64(msg) == m.noticeID {
			m.notice = ""
		}
	}
	m.keepVisible()
	return m, cmd
}

// Only the update loop writes model state. Commands capture their inputs
// before dispatch so navigation and rendering can continue during a scan.
func (m *model) refresh(manual bool) tea.Cmd {
	if m.loading || m.stopping {
		m.queued = m.queued || manual
		return nil
	}
	m.loading, m.queued = true, false
	ctx, api := m.ctx, m.api
	opts := service.ListOptions{Sort: m.cfg.DefaultSort, Refresh: manual}
	return func() tea.Msg {
		rows, err := api.List(ctx, opts)
		return listMsg{rows, err, time.Now()}
	}
}

func (m *model) receive(msg listMsg) {
	m.warning = ""
	if msg.err != nil {
		m.confirm = nil
		reason := domain.SafeText(msg.err.Error())
		if !errors.Is(msg.err, domain.ErrPartial) {
			m.warning = "Refresh failed · stops disabled · " + reason
			return // Keep the last snapshot, explicitly marked as stale.
		}
		m.warning = "Partial results · stops disabled · " + reason
	}
	m.updated = msg.at
	ports := make(map[domain.Port]struct{})
	for _, row := range msg.rows {
		ports[row.Port] = struct{}{}
	}
	m.ports = len(ports)
	m.rebuild(msg.rows)
}

func (m *model) tick() tea.Cmd {
	return after(m.ctx, m.cfg.RefreshInterval, tickMsg{})
}

func after(ctx context.Context, d time.Duration, msg tea.Msg) tea.Cmd {
	return func() tea.Msg {
		timer := time.NewTimer(d)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return nil
		case <-timer.C:
			return msg
		}
	}
}

func (m *model) notify(text string, failed bool) tea.Cmd {
	m.noticeID++
	style, delay := m.styles.Success, 3*time.Second
	if failed {
		style, delay = m.styles.Error, 6*time.Second
	}
	m.notice = style.Render(text)
	return after(m.ctx, delay, expireMsg(m.noticeID))
}

func (m *model) desktopAction(key string, row domain.Listener) tea.Cmd {
	if m.busy != "" {
		return nil
	}
	ctx, desktop := m.ctx, m.desktop
	if key == "o" {
		m.busy = "Opening " + row.URL()
		return func() tea.Msg {
			return resultMsg{"Opened " + row.URL(), "Open failed", desktop.Open(ctx, row.Port)}
		}
	}
	value := row.URL()
	if key == "C" {
		if !row.PID.Valid() {
			return m.notify("PID unavailable", true)
		}
		value = fmt.Sprint(row.PID)
	}
	m.busy = "Copying " + value
	return func() tea.Msg {
		return resultMsg{"Copied " + value, "Copy failed", desktop.Copy(ctx, value)}
	}
}
