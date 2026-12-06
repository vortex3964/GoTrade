package ui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestGlobalKeys(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 150, 44

	_, cmd := m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	if cmd == nil {
		t.Fatal("q should return a command")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatal("q should quit")
	}

	_, _ = m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'?'}})
	if m.overlay != overlayHelp {
		t.Fatal("? should open help")
	}
	_, _ = m.handleKey(tea.KeyMsg{Type: tea.KeyEsc})
	if m.overlay != overlayNone {
		t.Fatal("esc should close help")
	}

	before := m.view
	_, _ = m.handleKey(tea.KeyMsg{Type: tea.KeyTab})
	if m.view == before {
		t.Fatal("tab should change views")
	}

	_, _ = m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	if m.overlay != overlaySearch {
		t.Fatal("/ should open search")
	}
	_, _ = m.handleKey(tea.KeyMsg{Type: tea.KeyEsc})
	if m.overlay != overlayNone {
		t.Fatal("esc should close search")
	}
}

func TestPulseNavigation(t *testing.T) {
	m := testModel(t)
	m.view = viewPulse
	m.pulseCursor = 0
	_, _ = m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	if m.pulseCursor != 1 {
		t.Fatalf("cursor = %d", m.pulseCursor)
	}
	_, _ = m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'G'}})
	if m.pulseCursor != len(m.focusList())-1 {
		t.Fatalf("bottom cursor = %d", m.pulseCursor)
	}
}
