//go:build !unix

package main

import tea "charm.land/bubbletea/v2"

func runTerminal(m tea.Model) (tea.Model, error) {
	// Keep the native Windows console event reader and its mode restoration.
	return tea.NewProgram(m).Run()
}
