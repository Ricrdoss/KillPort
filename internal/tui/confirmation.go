package tui

import (
	"fmt"
	"slices"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/Ricrdoss/KillPort/internal/domain"
	"github.com/Ricrdoss/KillPort/internal/tui/components"
)

type confirmation struct {
	target domain.Listener
	mode   domain.TerminationMode
	owners int
	scroll int
}

func (m *model) ask(row domain.Listener, mode domain.TerminationMode) tea.Cmd {
	if m.busy != "" || m.warning != "" {
		return nil
	}
	if !row.PID.Valid() || row.Port == 0 {
		return m.notify("Cannot identify the listener owner", true)
	}
	if err := m.api.CheckStop(row, mode); err != nil {
		return m.notify(domain.SafeText(err.Error()), true)
	}
	// Freeze everything shown to the user, including process identity.
	// An automatic refresh can replace or reorder the underlying rows.
	row.Endpoints = slices.Clone(row.Endpoints)
	row.Process.Args = slices.Clone(row.Process.Args)
	row.Process.Warnings = slices.Clone(row.Process.Warnings)
	m.confirm = &confirmation{target: row, mode: mode, owners: row.KnownOwners}
	return nil
}

func (m *model) stop() tea.Cmd {
	c := m.confirm
	m.confirm = nil
	if m.warning != "" || m.busy != "" {
		return nil
	}
	m.stopping = true
	m.busy = fmt.Sprintf("Stopping PID %d…", c.target.PID)
	ctx, api := m.ctx, m.api
	return func() tea.Msg {
		err := api.Stop(ctx, c.target, c.mode)
		return resultMsg{
			success: fmt.Sprintf("Stopped PID %d", c.target.PID),
			failure: fmt.Sprintf("Stop failed for PID %d", c.target.PID),
			err:     err,
		}
	}
}

func (m *model) confirmationPanel() panel {
	c, s, w := m.confirm, m.styles, m.contentWidth()
	framed := w >= 56 && m.height >= 15
	if framed {
		w = min(82, w-6)
	}
	title, risk := "Stop process gracefully?", "Stopping may cause data loss."
	style := s.Warning
	if c.mode == domain.Force {
		title, risk = "Force kill process?", "Force kill risks data loss."
		style = s.Error
	}
	owner := "1 owner found · selected PID only"
	if c.owners > 1 {
		owner = fmt.Sprintf("%d owners found · selected PID only", c.owners)
	}
	if w < 40 {
		owner = fmt.Sprintf("Owners %d · this PID only", max(1, c.owners))
	}
	identity := fmt.Sprintf("PID %d   Port %d", c.target.PID, c.target.Port)
	p := panel{
		fixed: []string{style.Render(title), s.Rule(w), identity, owner, style.Render(risk)},
		body: s.Fields(w, true, []components.Field{
			{Label: "Process", Value: c.target.Process.Name},
			{Label: "Executable", Value: c.target.Process.Executable},
			{Label: "Command", Value: c.target.Process.Command},
		}),
		footer: s.Footer(w, "y Confirm  n/Esc Cancel  ↑↓ Scroll", "y Confirm  Esc Cancel  ↑↓"),
		offset: c.scroll,
	}
	if framed {
		p.dialog, p.width = true, w
		p.footer = s.Footer(w, "y Confirm  n/Esc Cancel")
		p.fixed = []string{
			style.Render("!  " + title), style.Render(risk),
			"", s.Title.Render(identity), s.Muted.Render(owner), "",
		}
		p.body = append(p.body, "")
	}
	return p
}
