package app

import tea "charm.land/bubbletea/v2"

// handleServiceMsg routes messages from background work.
func (m *Model) handleServiceMsg(msg tea.Msg) {
	if m.handleGitMsg(msg) {
		return
	}
	switch msg := msg.(type) {
	case hoverRestMsg:
		m.onHoverRest(msg)
	case useTickMsg:
		m.onUseTick(msg)
	case useCountMsg:
		m.onUseCount(msg)
	case insightTickMsg:
		m.onInsightTick(msg)
	case insightMsg:
		m.onInsight(msg)
	case occurTickMsg:
		m.onOccurTick(msg)
	case occurMsg:
		m.onOccurrences(msg)
	case fileRenamedMsg:
		m.onFileRenamed(msg)
	case projectDiagsMsg:
		m.onProjectDiags(msg)
	case hintTickMsg:
		m.onHintTick(msg)
	case checkTickMsg:
		if msg.key == m.checked {
			m.runCheck(msg.key.doc)
		}
	case runLinesMsg:
		m.onRunLines(msg)
	case runExitMsg:
		m.onRunExit(msg)
	case todosMsg:
		m.onTodos(msg)
	case liveSearchMsg:
		m.onLiveSearch(msg)
	case usagesMsg:
		m.onUsages(msg)
	case projectResultsMsg:
		m.onProjectResults(msg)
	default:
		m.handleLSPMsg(msg)
	}
}
