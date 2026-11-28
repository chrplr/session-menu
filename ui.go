// Copyright (2026) Christophe Pallier <christophe@pallier.org>
// Licensed under the Apache License, Version 2.0 (see LICENSE).

package main

// The terminal menu: the list of sessions, and the programs of a session.

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// guard is how long the menu ignores the keyboard after a program returns.
// Otherwise an Enter pressed twice to leave a program starts the next one: a
// second Enter 0.05-0.3 s after the first did, in a test under tmux.
const guard = 500 * time.Millisecond

// clockTick is how often the timer is redrawn when nothing else happens.
const clockTick = 30 * time.Second

// run runs cmd in the folder dir, in the terminal, after printing shown. On
// failure, it keeps the output on screen until the user has read it; the end
// of the run is taken before that.
func run(cmd []string, shown, dir string) result {
	fmt.Printf("\n%s\n", shown)

	// Ctrl-C stops the program, not the menu
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt)
	defer signal.Stop(sig)

	c := exec.Command(cmd[0], cmd[1:]...)
	c.Dir = dir
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	start := time.Now()
	err := c.Run()
	res := result{start: start, end: time.Now(), exitCode: exitCode(err)}
	if err == nil {
		return res
	}
	name := filepath.Base(cmd[0])
	var exitErr *exec.ExitError
	switch {
	case errors.As(err, &exitErr) && exitErr.ExitCode() >= 0:
		fmt.Printf("\n*** %s exited with code %d ***\n", name, exitErr.ExitCode())
	case errors.As(err, &exitErr): // killed by a signal
		fmt.Printf("\n*** %s: %v ***\n", name, err)
	default:
		fmt.Printf("Could not start %s (%v)\n", cmd[0], err)
	}
	fmt.Print("\nPress Enter to return to menu...")
	bufio.NewReader(os.Stdin).ReadString('\n')
	return res
}

// The width of the column of marks: minMarkWidth while no entry needs more,
// and at most maxMarkWidth, so that a line run many times does not push the
// commands off the screen.
const (
	minMarkWidth = 10
	maxMarkWidth = 24
)

// markOf is the mark of an entry whose runs ended with codes, oldest first
// ("" if it has not run). The last run is in words: "✓", "■ stopped" (a
// program stopped before the end, exitStopped), "✗ exit 2", or "✗ failed"
// (killed by a signal, or could not be started). The earlier runs come before
// it as one symbol each (✓, ■, ✗2, ✗), as many as fit in maxMarkWidth, after
// "…" if some do not.
func markOf(codes []int) string {
	n := len(codes)
	if n == 0 {
		return ""
	}
	mark := ""
	switch last := codes[n-1]; {
	case last == 0:
		mark = "✓"
	case last == exitStopped:
		mark = "■ stopped"
	case last > 0:
		mark = fmt.Sprintf("✗ exit %d", last)
	default:
		mark = "✗ failed"
	}
	for j := n - 2; j >= 0; j-- {
		s := shortMark(codes[j]) + " " + mark
		room := maxMarkWidth
		if j > 0 {
			room -= 2 // for "… " in front, as older runs remain
		}
		if utf8.RuneCountInString(s) > room {
			return "… " + mark
		}
		mark = s
	}
	return mark
}

// shortMark is the symbol of an earlier run in markOf.
func shortMark(code int) string {
	switch {
	case code == 0:
		return "✓"
	case code == exitStopped:
		return "■"
	case code > 0:
		return fmt.Sprintf("✗%d", code)
	default:
		return "✗"
	}
}

// markWidth is the width of the column of marks for these marks.
func markWidth(marks []string) int {
	width := minMarkWidth
	for _, mk := range marks {
		width = max(width, utf8.RuneCountInString(mk))
	}
	return width
}

// markText is the text of entry i of a session in the list: its mark (see
// markOf) in a column width wide, then its number and its line (for a shell
// script, its label, ie the command to execute, stripped of moving to
// directories and env activations: see menuLine).
func markText(i int, e entry, mark string, width int) string {
	return tview.Escape(fmt.Sprintf("%-*s %d. %s", width, mark, i+1, menuLine(e)))
}

// timerText is the text of the timer, in HH:mm: the time of day it started,
// the time elapsed, and, with a limit (a whole number of minutes; 0: none), the
// time remaining. Elapsed time rounds down and remaining time up, so that they
// add up to the limit; past the limit, the time remaining is negative.
func timerText(started time.Time, elapsed, limit time.Duration) string {
	hhmm := func(minutes int) string { return fmt.Sprintf("%02d:%02d", minutes/60, minutes%60) }
	done := int(elapsed / time.Minute)
	text := "Started " + started.Format("15:04") + " | Elapsed " + hhmm(done)
	if limit <= 0 {
		return text
	}
	text += " | Remaining "
	left := int(limit/time.Minute) - done
	if left < 0 {
		return text + "-" + hhmm(-left)
	}
	return text + hhmm(left)
}

// menu is the state of the terminal menu.
type menu struct {
	app   *tview.Application
	pages *tview.Pages

	root        string   // project folder, where the programs run
	logPath     string   // the log of the runs
	subjectPath string   // the last Subject ID
	common      []string // the common arguments
	header      string   // second line of every page
	// the same for a session that is a shell script, which gets no common
	// arguments
	scriptHeader string

	started time.Time       // when the menu was launched
	limit   time.Duration   // the planned duration of the session (0: none)
	clock   *tview.TextView // the timer, first line of every page

	// The session files of the picker (none: no picker), and how to read one.
	sessions []string
	load     func(path string) ([]entry, error)
	picker   *tview.List

	// The session shown: its file as the log names it ("" for the programs
	// of bin/), its entries, and the exit codes of the runs of each entry (by
	// index, oldest first), for the Subject ID marksFor.
	session  string
	entries  []entry
	marks    map[int][]int
	marksFor string
	field    *tview.InputField
	list     *tview.List

	subjectID string          // the Subject ID last typed
	resumed   time.Time       // when the last program returned
	focus     tview.Primitive // what has the focus when the menu starts
}

func newMenu(root, logPath, subjectPath string, common []string, subjectID string, limit time.Duration) *menu {
	args := "(none: no " + argsFile + ")"
	if len(common) > 0 {
		args = shellJoin(common)
	}
	m := &menu{
		app:          tview.NewApplication(),
		pages:        tview.NewPages(),
		root:         root,
		logPath:      logPath,
		subjectPath:  subjectPath,
		common:       common,
		header:       fmt.Sprintf("Project: %s | Common args: %s", homeTilde(root), args),
		scriptHeader: fmt.Sprintf("Project: %s | Common args: not used by a shell script", homeTilde(root)),
		subjectID:    subjectID,
		started:      time.Now(),
		limit:        limit,
		clock:        tview.NewTextView().SetTextColor(tcell.ColorGreen),
	}
	m.app.SetInputCapture(m.keys)
	// The timer is computed at every draw, so that it is right after a key
	// or when a program returns, not only at a tick of runMenu.
	m.app.SetBeforeDrawFunc(func(tcell.Screen) bool {
		m.clock.SetText(timerText(m.started, time.Since(m.started), m.limit))
		return false
	})
	return m
}

// homeTilde writes path with ~ for the home folder, to keep it short.
func homeTilde(path string) string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return path
	}
	if rel, err := filepath.Rel(home, path); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return filepath.Join("~", rel)
	}
	return path
}

// page frames the items of a page: the timer and the header at the top, the
// help line at the bottom.
func (m *menu) page(header, title, help string, items ...tview.Primitive) *tview.Flex {
	f := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(m.clock, 1, 0, false).
		AddItem(tview.NewTextView().SetText(header).SetTextColor(tcell.ColorGreen), 1, 0, false).
		AddItem(nil, 1, 0, false)
	for _, it := range items {
		if _, isList := it.(*tview.List); isList {
			f.AddItem(it, 0, 1, false)
		} else {
			f.AddItem(it, 1, 0, false)
		}
	}
	f.AddItem(tview.NewTextView().SetText(help).SetTextColor(tcell.ColorGray), 1, 0, false)
	f.SetBorder(true).SetTitle(" " + title + " ")
	return f
}

// pickerText is the text of a session file in the list: its name, and what is
// wrong with it, if anything, on one line and with only the name of the file.
func pickerText(path string, err error) string {
	text := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	if err != nil {
		why := strings.ReplaceAll(err.Error(), path, filepath.Base(path))
		text += "  ✗ " + strings.Join(strings.Fields(why), " ")
	}
	return tview.Escape(text)
}

// showPicker adds the list of the session files, and shows it. It reads each
// of them now, so that what is wrong with one shows before the session, and
// not when it is opened. One that cannot work does not stop the others.
func (m *menu) showPicker(sessions []string, load func(string) ([]entry, error)) {
	m.sessions, m.load = sessions, load
	m.picker = tview.NewList().ShowSecondaryText(false).SetWrapAround(false)
	for _, path := range sessions {
		_, err := load(path)
		m.picker.AddItem(pickerText(path, err), "", 0, nil)
	}
	m.picker.AddItem(quit, "", 0, nil)
	m.picker.SetSelectedFunc(func(i int, _, _ string, _ rune) {
		if i == len(m.sessions) {
			m.app.Stop()
			return
		}
		entries, err := m.load(m.sessions[i])
		if err != nil {
			m.showError(err.Error(), m.picker)
			return
		}
		m.openSession(m.sessions[i], entries)
	})
	m.pages.AddPage("picker", m.page(m.header, "Sessions", "Enter: open   q: quit", m.picker), true, true)
	m.setFocus(m.picker)
}

// openSession shows the entries of the session file at path ("" for the
// programs of bin/), with the marks of the Subject ID, and the cursor on the
// first entry not done.
func (m *menu) openSession(path string, entries []entry) {
	m.session, m.entries = sessionKey(path, m.root), entries
	title := "Programs of bin/"
	if path != "" {
		title = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		if id, ok := subjectFromName(path); ok {
			m.subjectID = id
		}
	}

	m.list = tview.NewList().ShowSecondaryText(false).SetWrapAround(false)
	for i, e := range entries {
		m.list.AddItem(markText(i, e, "", minMarkWidth), "", 0, nil)
	}
	m.list.AddItem(fmt.Sprintf("%-*s %s", minMarkWidth, "", quit), "", 0, nil) // under the lines
	m.list.SetSelectedFunc(func(i int, _, _ string, _ rune) {
		if i == len(m.entries) {
			m.app.Stop()
			return
		}
		m.runEntry(i)
	})

	m.field = tview.NewInputField().SetLabel("Subject ID: ").SetText(m.subjectID)
	m.field.SetChangedFunc(func(text string) {
		m.subjectID = strings.TrimSpace(text)
		m.loadMarks()
	})
	m.field.SetDoneFunc(func(tcell.Key) { m.app.SetFocus(m.list) })

	m.marksFor = "\x00" // no Subject ID: loadMarks reads the log
	m.loadMarks()
	next := len(entries) // Quit, if all are done
	for i := range entries {
		if codes := m.marks[i]; len(codes) == 0 || codes[len(codes)-1] != 0 {
			next = i
			break
		}
	}
	m.list.SetCurrentItem(next)

	help := "Enter: run   Tab: Subject ID   q: quit"
	if len(m.sessions) > 0 {
		help = "Enter: run   Tab: Subject ID   Esc: sessions   q: quit"
	}
	header := m.header
	if entries[0].script != nil {
		header = m.scriptHeader
	}
	m.pages.AddAndSwitchToPage("session", m.page(header, title, help, m.field, nil, m.list), true)
	m.setFocus(m.field)
}

// loadMarks reads the marks of the Subject ID from the log, if they are not
// those shown, and shows them. The programs of bin/, without a session file,
// have no line numbers: their marks are only those of this menu.
func (m *menu) loadMarks() {
	if m.subjectID == m.marksFor {
		return
	}
	m.marks, m.marksFor = map[int][]int{}, m.subjectID
	if m.session != "" && validSubject(m.subjectID) == nil {
		byLine, err := loadMarks(m.logPath, m.subjectID, m.session)
		if err != nil {
			m.showError("Could not read the log: "+err.Error(), m.list)
		}
		for i, e := range m.entries {
			if codes, ok := byLine[e.lineno]; ok {
				m.marks[i] = codes
			}
		}
	}
	m.showMarks()
}

// showMarks writes the marks of the entries into the list, in a column as
// wide as the widest needs.
func (m *menu) showMarks() {
	marks := make([]string, len(m.entries))
	for i := range m.entries {
		marks[i] = markOf(m.marks[i])
	}
	width := markWidth(marks)
	for i, e := range m.entries {
		m.list.SetItemText(i, markText(i, e, marks[i], width), "")
	}
	m.list.SetItemText(len(m.entries), fmt.Sprintf("%-*s %s", width, "", quit), "")
}

// runEntry runs entry i, logs it, marks it, and moves the cursor to the next
// entry if it succeeded.
func (m *menu) runEntry(i int) {
	id := strings.TrimSpace(m.field.GetText())
	if err := validSubject(id); err != nil {
		m.showError(err.Error(), m.field)
		return
	}
	m.subjectID = id
	m.loadMarks()
	os.Setenv(subjectVar, id)
	// Save to File (Persistence); don't stop if it can't be written
	os.WriteFile(m.subjectPath, []byte(id), 0o644)

	e := m.entries[i]
	cmd := command(e, m.common, id)
	shown := shownCommand(e, m.common, id)
	// Leave the full screen so that the program's output goes to a normal
	// terminal
	var res result
	m.app.Suspend(func() { res = run(cmd, shown, m.root) })
	m.resumed = time.Now()

	m.marks[i] = append(m.marks[i], res.exitCode)
	m.showMarks()
	if res.exitCode == 0 && i < len(m.entries)-1 {
		m.list.SetCurrentItem(i + 1)
	}
	if err := appendLog(m.logPath, res, id, m.session, e.lineno, shown); err != nil {
		m.showError(fmt.Sprintf("Could not write the log: %v", err), m.list)
	}
}

// showError shows msg in a dialog, then gives the focus to back.
func (m *menu) showError(msg string, back tview.Primitive) {
	modal := tview.NewModal().SetText(msg).AddButtons([]string{"OK"}).
		SetDoneFunc(func(int, string) {
			m.pages.RemovePage("error")
			m.app.SetFocus(back)
		})
	m.pages.AddPage("error", modal, false, true)
	m.app.SetFocus(modal)
}

// keys handles the keys of every page: TAB between the Subject ID and the
// list, q to quit from a list, Esc back to the sessions. All keys are
// ignored for a moment after a program returns (see guard).
func (m *menu) keys(ev *tcell.EventKey) *tcell.EventKey {
	if time.Since(m.resumed) < guard {
		return nil
	}
	if m.pages.HasPage("error") {
		return ev
	}
	front, _ := m.pages.GetFrontPage()
	inList := (front == "picker" && m.picker.HasFocus()) || (front == "session" && m.list.HasFocus())
	switch {
	case ev.Key() == tcell.KeyRune && ev.Rune() == 'q' && inList:
		m.app.Stop()
	case front == "session" && (ev.Key() == tcell.KeyTab || ev.Key() == tcell.KeyBacktab):
		if m.field.HasFocus() {
			m.app.SetFocus(m.list)
		} else {
			m.app.SetFocus(m.field)
		}
	case front == "session" && ev.Key() == tcell.KeyEscape && len(m.sessions) > 0:
		m.pages.RemovePage("session")
		m.pages.SwitchToPage("picker")
		m.app.SetFocus(m.picker)
	default:
		return ev
	}
	return nil
}

// setFocus gives the focus to p, now or, before the menu runs, when it
// starts (SetRoot would take it back).
func (m *menu) setFocus(p tview.Primitive) {
	m.focus = p
	m.app.SetFocus(p)
}

// runMenu runs the menu until Quit.
func (m *menu) runMenu() error {
	// Redraw for the timer when nothing else happens. Draw goes through the
	// event loop, which waits while a program runs, so that a tick does not
	// write over its output; ForceDraw would. After Quit, this goroutine stays
	// blocked in Draw until the process exits, right after.
	go func() {
		for range time.Tick(clockTick) {
			m.app.Draw()
		}
	}()
	return m.app.SetRoot(m.pages, true).SetFocus(m.focus).Run()
}
