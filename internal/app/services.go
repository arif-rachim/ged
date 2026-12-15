package app

import tea "charm.land/bubbletea/v2"

// handleServiceMsg routes messages from background work.
func (m *Model) handleServiceMsg(msg tea.Msg) {
	switch msg := msg.(type) {
	case projectResultsMsg:
		m.onProjectResults(msg)
	default:
		m.handleLSPMsg(msg)
	}
}
