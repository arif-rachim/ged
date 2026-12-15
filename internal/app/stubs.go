package app

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/arif-rachim/ged/internal/buffer"
	"github.com/arif-rachim/ged/internal/view"
)

type resultSet struct{}
type projectState struct{}
type lspState struct{}
type symbolState struct{}

const (
	tabAll = iota
	tabFiles
	tabClasses
	tabSymbols
	tabActions
)

func (m *Model) initProject()                                {}
func (m *Model) initLSP()                                    {}
func (m *Model) initSymbols()                                {}
func (m *Model) startProjectWatch()                          {}
func (m *Model) startLSP()                                   {}
func (m *Model) startIndexer()                               {}
func (m *Model) stopLSP()                                    {}
func (m *Model) stopIndexer()                                {}
func (m *Model) lspDidOpen(*Document)                        {}
func (m *Model) lspDidClose(*Document)                       {}
func (m *Model) lspDidSave(*Document)                        {}
func (m *Model) lspOnChange(*Document, buffer.Change)        {}
func (m *Model) indexFile(string)                            {}
func (m *Model) externalChanges([]string)                    {}
func (m *Model) tickLSP(time.Time)                           {}
func (m *Model) handleServiceMsg(tea.Msg)                    {}
func (m *Model) lspStatus(*Document) string                  { return "" }
func (m *Model) indexStatus() string                         { return "" }
func (m *Model) diagnosticAtCursor() string                  { return "" }
func (m *Model) gutterFor(*Document) map[int]view.GutterMark { return nil }
func (m *Model) openProjectSearch(bool)                      {}
func (m *Model) undoReplaceInFiles()                         {}
func (m *Model) gotoDefinition()                             {}
func (m *Model) findUsages()                                 {}
func (m *Model) showCallers()                                {}
func (m *Model) hover()                                      {}
func (m *Model) showDiagnostics()                            {}
func (m *Model) restartServers()                             {}
func (m *Model) openEverywhere(int, string)                  {}
func (m *Model) fileStructure()                              {}
func (m *Model) toggleLibraries()                            {}
