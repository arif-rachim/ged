package app

import (
	tea "charm.land/bubbletea/v2"

	"github.com/arif-rachim/ged/internal/lsp"
)

type symbolState struct{}

const (
	tabAll = iota
	tabFiles
	tabClasses
	tabSymbols
	tabActions
)

func (m *Model) initSymbols()                   {}
func (m *Model) startProjectWatch()             {}
func (m *Model) startIndexer()                  {}
func (m *Model) stopIndexer()                   {}
func (m *Model) indexFile(string)               {}
func (m *Model) indexStatus() string            { return "" }
func (m *Model) openEverywhere(int, string)     {}
func (m *Model) fileStructure()                 {}
func (m *Model) toggleLibraries()               {}
func (m *Model) handleSymbolMsg(tea.Msg)        {}
func (m *Model) onServerReady(*lsp.Client)      {}
func (m *Model) fallbackDefinition(string) bool { return false }
