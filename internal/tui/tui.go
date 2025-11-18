package tui

import (
	"fmt"
	"regexp"
	"strings"
	"sync"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// LogLine represents a single log line with its source
type LogLine struct {
	Source string
	Text   string
}

// Model represents the TUI state
type Model struct {
	viewportLeft   viewport.Model
	viewportRight  viewport.Model
	logs           []LogLine
	logsMutex      sync.RWMutex
	colors         map[string]lipgloss.Style
	ready          bool
	width          int
	height         int
	colorIndex     int
	logChannel     chan LogLine
	showOptions    bool
	showHelp       bool
	selectedSource int              // Index of selected source in options panel
	enabledSources map[string]bool  // Which sources are enabled for display
	sourcesList    []string         // Ordered list of sources for display
	sourcePanes    map[string]string // Which pane each source is assigned to: "left", "right", or "" (both)
	searchMode        bool             // Whether search mode is active
	searchInput       textinput.Model  // Text input for search
	searchRegex       *regexp.Regexp   // Compiled regex for filtering
	searchError       string           // Error message if regex is invalid
	lastSearchPattern string           // Last used search pattern
	scrollPaused      bool             // Whether auto-scrolling is paused
	wordWrap          bool             // Whether word wrap is enabled
	colorWholeLine    bool             // Whether to color the whole line with source color
	showServer        bool             // Whether to show server name in log prefix
	showLogFile       bool             // Whether to show log file name in log prefix
}

// Available colors for different log sources
var availableColors = []lipgloss.Color{
	lipgloss.Color("#00D7FF"), // Cyan
	lipgloss.Color("#FFD700"), // Gold
	lipgloss.Color("#FF6B6B"), // Red
	lipgloss.Color("#4ECDC4"), // Teal
	lipgloss.Color("#95E1D3"), // Mint
	lipgloss.Color("#F38181"), // Pink
	lipgloss.Color("#AA96DA"), // Purple
	lipgloss.Color("#FCBAD3"), // Light Pink
	lipgloss.Color("#A8E6CF"), // Light Green
	lipgloss.Color("#FFD3B6"), // Peach
}

// Colors for regex capture groups highlighting
var captureGroupColors = []lipgloss.Color{
	lipgloss.Color("#FFD700"), // Gold
	lipgloss.Color("#00D7FF"), // Cyan
	lipgloss.Color("#FF6B6B"), // Red
	lipgloss.Color("#95E1D3"), // Mint
	lipgloss.Color("#AA96DA"), // Purple
	lipgloss.Color("#F38181"), // Pink
	lipgloss.Color("#4ECDC4"), // Teal
	lipgloss.Color("#FCBAD3"), // Light Pink
}

// NewModel creates a new TUI model
func NewModel() *Model {
	ti := textinput.New()
	ti.Placeholder = "Enter regex pattern..."
	ti.CharLimit = 100
	ti.Width = 50

	return &Model{
		logs:           make([]LogLine, 0),
		colors:         make(map[string]lipgloss.Style),
		logChannel:     make(chan LogLine, 1000),
		enabledSources: make(map[string]bool),
		sourcesList:    make([]string, 0),
		sourcePanes:    make(map[string]string),
		selectedSource: 0,
		searchInput:    ti,
		searchMode:     false,
		searchRegex:    nil,
		searchError:    "",
		colorWholeLine: false,
		showServer:     true, // Par défaut, afficher le serveur
		showLogFile:    true, // Par défaut, afficher le fichier de log
	}
}

// GetLogChannel returns the channel to send logs to
func (m *Model) GetLogChannel() chan<- LogLine {
	return m.logChannel
}

// Init initializes the model
func (m *Model) Init() tea.Cmd {
	return tea.Batch(
		waitForLogs(m.logChannel),
	)
}

// Update handles messages
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height

		m.updateViewportSize()
		m.updateViewport()

	case LogLine:
		m.addLog(msg)
		m.updateViewport()
		return m, waitForLogs(m.logChannel)

	case tea.KeyMsg:
		// Handle search mode input
		if m.searchMode {
			switch msg.String() {
			case "enter":
				// Save the pattern and exit search mode
				m.lastSearchPattern = m.searchInput.Value()
				m.searchMode = false
				m.updateViewportSize()
				m.updateViewport()
				return m, nil
			case "esc":
				// Cancel search mode, restore previous pattern
				m.searchMode = false
				if m.lastSearchPattern != "" {
					regex, err := compileRegexSafe(m.lastSearchPattern)
					if err == nil {
						m.searchRegex = regex
						m.searchError = ""
					}
				}
				m.updateViewportSize()
				return m, nil
			default:
				// Update the text input
				var cmd tea.Cmd
				m.searchInput, cmd = m.searchInput.Update(msg)

				// Apply live filtering during typing
				pattern := m.searchInput.Value()
				if pattern == "" {
					m.searchRegex = nil
					m.searchError = ""
				} else {
					regex, err := compileRegexSafe(pattern)
					if err != nil {
						m.searchError = fmt.Sprintf("Invalid regex: %v", err)
						m.searchRegex = nil
					} else {
						m.searchRegex = regex
						m.searchError = ""
					}
				}
				m.updateViewport()
				return m, cmd
			}
		}

		// Normal mode key handling
		switch msg.String() {
		case "q", "ctrl+c":
			return m, tea.Quit
		case "/":
			// Enter search mode with last pattern pre-filled
			m.searchMode = true
			m.searchInput.SetValue(m.lastSearchPattern)
			m.searchInput.Focus()
			m.searchError = ""
			m.updateViewportSize()
			return m, nil
		case "enter":
			m.showOptions = !m.showOptions
			if m.showOptions {
				m.selectedSource = 0 // Reset selection when opening
			}
			m.updateViewportSize()
			m.updateViewport()
			return m, nil
		case "h", "?":
			m.showHelp = !m.showHelp
			return m, nil
		case "s":
			// Toggle scroll pause
			m.scrollPaused = !m.scrollPaused
			return m, nil
		case "w":
			// Toggle word wrap
			m.wordWrap = !m.wordWrap
			m.updateViewport()
			return m, nil
		case "c":
			// Toggle whole line coloring
			m.colorWholeLine = !m.colorWholeLine
			m.updateViewport()
			return m, nil
		case "S":
			// Toggle server name display
			m.showServer = !m.showServer
			m.updateViewport()
			return m, nil
		case "L":
			// Toggle log file name display
			m.showLogFile = !m.showLogFile
			m.updateViewport()
			return m, nil
		case "esc":
			if m.showHelp {
				m.showHelp = false
				return m, nil
			}
			if m.showOptions {
				m.showOptions = false
				m.updateViewportSize()
				m.updateViewport()
				return m, nil
			}
			// Clear search filter with ESC
			if m.searchRegex != nil {
				m.searchRegex = nil
				m.searchError = ""
				m.updateViewport()
				return m, nil
			}
		case "up":
			if m.showOptions && len(m.sourcesList) > 0 {
				m.selectedSource--
				if m.selectedSource < 0 {
					m.selectedSource = len(m.sourcesList) - 1
				}
				return m, nil
			}
		case "down":
			if m.showOptions && len(m.sourcesList) > 0 {
				m.selectedSource++
				if m.selectedSource >= len(m.sourcesList) {
					m.selectedSource = 0
				}
				return m, nil
			}
		case " ":
			if m.showOptions && len(m.sourcesList) > 0 {
				// Toggle the selected source
				m.logsMutex.Lock()
				source := m.sourcesList[m.selectedSource]
				m.enabledSources[source] = !m.enabledSources[source]
				m.logsMutex.Unlock()
				m.updateViewport()
				return m, nil
			}
		case "left":
			if m.showOptions && len(m.sourcesList) > 0 {
				// Assign selected source to left pane
				m.logsMutex.Lock()
				source := m.sourcesList[m.selectedSource]
				m.sourcePanes[source] = "left"
				m.logsMutex.Unlock()
				m.updateViewportSize() // Resize viewports for split mode
				m.updateViewport()
				return m, nil
			}
		case "right":
			if m.showOptions && len(m.sourcesList) > 0 {
				// Assign selected source to right pane
				m.logsMutex.Lock()
				source := m.sourcesList[m.selectedSource]
				m.sourcePanes[source] = "right"
				m.logsMutex.Unlock()
				m.updateViewportSize() // Resize viewports for split mode
				m.updateViewport()
				return m, nil
			}
		}
	}

	// Update both viewports
	m.viewportLeft, cmd = m.viewportLeft.Update(msg)
	cmds = append(cmds, cmd)
	m.viewportRight, cmd = m.viewportRight.Update(msg)
	cmds = append(cmds, cmd)

	return m, tea.Batch(cmds...)
}

// View renders the UI
func (m *Model) View() string {
	if !m.ready {
		return "\n  Initializing..."
	}

	// If help is shown, display full-screen help
	if m.showHelp {
		return m.renderHelp()
	}

	headerStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("#FAFAFA")).
		Background(lipgloss.Color("#7D56F4")).
		PaddingLeft(2).
		PaddingRight(2)

	footerStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#626262"))

	header := headerStyle.Render("dmon - Distant Monitor")

	// Update footer based on search state and options
	var footer string
	var statusParts []string

	// Scroll status
	if m.scrollPaused {
		statusParts = append(statusParts, "[PAUSED]")
	}

	// Word wrap status
	if m.wordWrap {
		statusParts = append(statusParts, "[WRAP]")
	}

	// Color whole line status
	if m.colorWholeLine {
		statusParts = append(statusParts, "[COLOR]")
	}

	// Server display status
	if !m.showServer {
		statusParts = append(statusParts, "[NO-SERVER]")
	}

	// Log file display status
	if !m.showLogFile {
		statusParts = append(statusParts, "[NO-FILE]")
	}

	// Search filter status
	if m.searchRegex != nil {
		statusParts = append(statusParts, fmt.Sprintf("[Filter: %s]", m.searchRegex.String()))
	}

	statusStr := ""
	if len(statusParts) > 0 {
		statusStr = strings.Join(statusParts, " ") + " | "
	}

	footer = footerStyle.Render(fmt.Sprintf(" %s/ search | Enter options | s pause | w wrap | c color | S server | L file | ? help | q quit", statusStr))

	// Render viewports (split or single based on pane assignments)
	viewportsView := m.renderViewports()

	// Build the view with optional search input and options panel
	var view string
	if m.searchMode {
		searchLine := m.renderSearchInput()
		if m.showOptions {
			optionsPanel := m.renderOptionsPanel()
			view = fmt.Sprintf("%s\n%s\n%s\n%s\n%s", header, optionsPanel, viewportsView, searchLine, footer)
		} else {
			view = fmt.Sprintf("%s\n%s\n%s\n%s", header, viewportsView, searchLine, footer)
		}
	} else {
		if m.showOptions {
			optionsPanel := m.renderOptionsPanel()
			view = fmt.Sprintf("%s\n%s\n%s\n%s", header, optionsPanel, viewportsView, footer)
		} else {
			view = fmt.Sprintf("%s\n%s\n%s", header, viewportsView, footer)
		}
	}

	return view
}

// renderOptionsPanel renders the options panel
func (m *Model) renderOptionsPanel() string {
	m.logsMutex.RLock()
	defer m.logsMutex.RUnlock()

	var content strings.Builder

	titleStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("#7D56F4"))

	content.WriteString(titleStyle.Render("Log Sources"))
	content.WriteString(" (↑/↓ navigate | Space toggle | ←/→ pane | ESC close)\n\n")

	if len(m.sourcesList) == 0 {
		content.WriteString("No log sources yet...")
	} else {
		for i, source := range m.sourcesList {
			checkbox := "[x]"
			if !m.enabledSources[source] {
				checkbox = "[ ]"
			}

			// Get pane assignment
			pane := m.sourcePanes[source]
			paneIndicator := ""
			if pane == "left" {
				paneIndicator = " ◀"
			} else if pane == "right" {
				paneIndicator = " ▶"
			}

			line := fmt.Sprintf("%s %s%s", checkbox, source, paneIndicator)

			// Highlight selected line
			if i == m.selectedSource {
				selectedStyle := lipgloss.NewStyle().
					Background(lipgloss.Color("#7D56F4")).
					Foreground(lipgloss.Color("#FAFAFA")).
					Bold(true)
				line = selectedStyle.Render(line)
			} else {
				// Apply source color
				if style, exists := m.colors[source]; exists {
					line = checkbox + " " + style.Render(source+paneIndicator)
				}
			}

			content.WriteString(line)
			content.WriteString("\n")
		}
	}

	boxStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("#7D56F4")).
		Padding(0, 1).
		Width(m.width - 4)

	return boxStyle.Render(content.String())
}

// renderSearchInput renders the search input line
func (m *Model) renderSearchInput() string {
	searchStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#FAFAFA")).
		Background(lipgloss.Color("#333333")).
		Padding(0, 1)

	var content string
	if m.searchError != "" {
		errorStyle := lipgloss.NewStyle().
			Foreground(lipgloss.Color("#FF6B6B")).
			Bold(true)
		content = fmt.Sprintf("Search: %s  %s", m.searchInput.View(), errorStyle.Render(m.searchError))
	} else {
		content = fmt.Sprintf("Search: %s  (Enter to apply, ESC to cancel)", m.searchInput.View())
	}

	return searchStyle.Render(content)
}

// renderHelp renders the full-screen help
func (m *Model) renderHelp() string {
	helpStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("#7D56F4")).
		Padding(1, 2).
		Width(m.width - 4).
		Height(m.height - 4)

	titleStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("#7D56F4")).
		MarginBottom(1)

	keyStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("#00D7FF"))

	helpContent := titleStyle.Render("dmon - Distant Monitor - Help") + "\n\n" +
		keyStyle.Render("Navigation:") + "\n" +
		"  ↑/↓        Scroll up/down\n" +
		"  PgUp/PgDn  Page up/down\n" +
		"  Home/End   Jump to top/bottom\n\n" +
		keyStyle.Render("Commands:") + "\n" +
		"  Enter      Toggle options panel\n" +
		"  /          Search/filter logs with regex\n" +
		"  s          Toggle auto-scroll pause/resume\n" +
		"  w          Toggle word wrap on/off\n" +
		"  c          Toggle whole line coloring\n" +
		"  S          Toggle server name display\n" +
		"  L          Toggle log file name display\n" +
		"  h or ?     Toggle this help screen\n" +
		"  q          Quit application\n" +
		"  Ctrl+C     Quit application\n" +
		"  ESC        Close help/options/clear filter\n\n" +
		keyStyle.Render("Display Options:") + "\n" +
		"  In options panel (Enter):\n" +
		"    Space    Toggle source on/off\n" +
		"    ←        Assign source to left pane\n" +
		"    →        Assign source to right pane\n\n" +
		keyStyle.Render("Configuration:") + "\n" +
		"  dmon add <server>                Add server (journalctl)\n" +
		"  dmon add <server:logfile>        Add specific log file\n" +
		"  dmon add '<server:pattern>'      Add wildcard pattern\n" +
		"  dmon list                        List configured sources\n" +
		"  dmon remove <key>                Remove log source\n\n" +
		keyStyle.Render("Contexts:") + "\n" +
		"  dmon ctx                         List all contexts\n" +
		"  dmon ctx <name>                  Switch to context\n" +
		"  dmon ctx add <name>              Create new context\n" +
		"  dmon ctx remove <name>           Remove context\n\n" +
		keyStyle.Render("Examples:") + "\n" +
		"  dmon add server01                         # Monitor journalctl\n" +
		"  dmon add server01:/var/log/syslog         # Monitor specific file\n" +
		"  dmon add 'server01:/var/log/nginx/*.log'  # Monitor multiple files\n" +
		"  dmon ctx add production                   # Create production context\n" +
		"  dmon ctx production                       # Switch to production\n\n" +
		lipgloss.NewStyle().Foreground(lipgloss.Color("#626262")).Render("Press ESC or ? to close this help")

	return helpStyle.Render(helpContent)
}

// addLog adds a new log line
func (m *Model) addLog(log LogLine) {
	m.logsMutex.Lock()
	defer m.logsMutex.Unlock()

	// Assign color if new source
	if _, exists := m.colors[log.Source]; !exists {
		colorIndex := m.colorIndex % len(availableColors)
		m.colors[log.Source] = lipgloss.NewStyle().
			Foreground(availableColors[colorIndex]).
			Bold(true)
		m.colorIndex++

		// Add to sources list and enable by default
		m.sourcesList = append(m.sourcesList, log.Source)
		m.enabledSources[log.Source] = true
	}

	m.logs = append(m.logs, log)

	// Keep only last 1000 lines
	if len(m.logs) > 1000 {
		m.logs = m.logs[len(m.logs)-1000:]
	}
}

// updateViewportSize recalculates viewport dimensions
func (m *Model) updateViewportSize() {
	headerHeight := 3
	footerHeight := 2
	searchLineHeight := 0
	if m.searchMode {
		searchLineHeight = 1
	}
	optionsPanelHeight := 0
	if m.showOptions {
		// Header (2 lines) + sources list + border (2 lines) + padding (2 lines)
		numSources := len(m.sourcesList)
		if numSources == 0 {
			numSources = 1 // "No log sources yet..."
		}
		optionsPanelHeight = 2 + numSources + 2 + 2
	}
	verticalMarginHeight := headerHeight + footerHeight + optionsPanelHeight + searchLineHeight
	viewportHeight := m.height - verticalMarginHeight

	// Determine if we need split view
	_, needsSplit := m.needsSplitView()

	if !m.ready {
		if needsSplit {
			// Split view - each viewport gets half width minus separator (1 char)
			// Left: (width-1)/2, Separator: 1, Right: (width-1)/2
			splitWidth := (m.width - 1) / 2
			m.viewportLeft = viewport.New(splitWidth, viewportHeight)
			m.viewportRight = viewport.New(splitWidth, viewportHeight)
			m.viewportLeft.YPosition = headerHeight
			m.viewportRight.YPosition = headerHeight
		} else {
			// Single view - use full width
			m.viewportLeft = viewport.New(m.width, viewportHeight)
			m.viewportLeft.YPosition = headerHeight
		}
		m.ready = true
	} else {
		if needsSplit {
			// Split view - each viewport gets half width minus separator (1 char)
			splitWidth := (m.width - 1) / 2
			m.viewportLeft.Width = splitWidth
			m.viewportLeft.Height = viewportHeight
			m.viewportRight.Width = splitWidth
			m.viewportRight.Height = viewportHeight
		} else {
			m.viewportLeft.Width = m.width
			m.viewportLeft.Height = viewportHeight
		}
	}
}

// updateViewport updates the viewport content for both panes
func (m *Model) updateViewport() {
	m.logsMutex.RLock()
	defer m.logsMutex.RUnlock()

	paneAssignments, needsSplit := m.needsSplitView()

	var contentLeft strings.Builder
	var contentRight strings.Builder

	for _, log := range m.logs {
		// Skip disabled sources
		if enabled, exists := m.enabledSources[log.Source]; exists && !enabled {
			continue
		}

		// Determine which pane(s) this log belongs to
		pane := paneAssignments[log.Source]
		if pane == "" {
			pane = "left" // Default to left if not assigned
		}

		// Skip if wrong pane when in split view
		if needsSplit {
			// In split view, only show in assigned pane
			if pane != "left" && pane != "right" {
				pane = "left" // Default
			}
		}

		sourceStyle := m.colors[log.Source]

		// Build source prefix based on display options
		var sourcePrefix string
		if m.showServer || m.showLogFile {
			// Parse the source key to extract server and logfile
			parts := strings.SplitN(log.Source, ":", 2)
			serverName := parts[0]
			logFile := ""
			if len(parts) > 1 {
				logFile = parts[1]
			}

			var prefixParts []string
			if m.showServer {
				prefixParts = append(prefixParts, serverName)
			}
			if m.showLogFile && logFile != "" {
				prefixParts = append(prefixParts, logFile)
			}

			if len(prefixParts) > 0 {
				sourcePrefix = "[" + strings.Join(prefixParts, ":") + "]"
			}
		}

		var source string
		if sourcePrefix != "" {
			source = sourceStyle.Render(sourcePrefix)
		}

		var textToDisplay string

		// Apply regex filtering and highlighting
		if m.searchRegex != nil {
			fullLine := fmt.Sprintf("[%s] %s", log.Source, log.Text)
			if !m.searchRegex.MatchString(fullLine) {
				continue
			}

			// Highlight capture groups if there are any
			if m.searchRegex.NumSubexp() > 0 {
				textToDisplay = highlightCaptureGroups(log.Text, m.searchRegex)
			} else {
				textToDisplay = log.Text
			}
		} else {
			textToDisplay = log.Text
		}

		// Choose which content builder to use
		var content *strings.Builder
		var viewportWidth int

		if needsSplit {
			if pane == "right" {
				content = &contentRight
				viewportWidth = m.viewportRight.Width
			} else {
				content = &contentLeft
				viewportWidth = m.viewportLeft.Width
			}
		} else {
			content = &contentLeft
			viewportWidth = m.viewportLeft.Width
		}

		// Apply color to whole line if enabled
		if m.colorWholeLine {
			textToDisplay = sourceStyle.Render(textToDisplay)
		}

		// Apply word wrap if enabled
		if m.wordWrap {
			effectiveWidth := viewportWidth
			if source != "" {
				effectiveWidth -= lipgloss.Width(source) + 1
			}
			wrappedLines := wrapText(textToDisplay, effectiveWidth)
			for i, line := range wrappedLines {
				if i == 0 {
					if source != "" {
						content.WriteString(fmt.Sprintf("%s %s\n", source, line))
					} else {
						content.WriteString(fmt.Sprintf("%s\n", line))
					}
				} else {
					// Indent continuation lines
					if source != "" {
						indent := strings.Repeat(" ", lipgloss.Width(source)+1)
						content.WriteString(fmt.Sprintf("%s%s\n", indent, line))
					} else {
						content.WriteString(fmt.Sprintf("%s\n", line))
					}
				}
			}
		} else {
			if source != "" {
				content.WriteString(fmt.Sprintf("%s %s\n", source, textToDisplay))
			} else {
				content.WriteString(fmt.Sprintf("%s\n", textToDisplay))
			}
		}
	}

	// Update viewport contents
	m.viewportLeft.SetContent(contentLeft.String())
	if needsSplit {
		m.viewportRight.SetContent(contentRight.String())
	}

	// Only auto-scroll to bottom if not paused
	if !m.scrollPaused {
		m.viewportLeft.GotoBottom()
		if needsSplit {
			m.viewportRight.GotoBottom()
		}
	}
}

// waitForLogs waits for new log messages
func waitForLogs(sub <-chan LogLine) tea.Cmd {
	return func() tea.Msg {
		return <-sub
	}
}

// fixUnclosedParentheses adds missing closing parentheses to a regex pattern
func fixUnclosedParentheses(pattern string) string {
	depth := 0
	escaped := false

	for _, ch := range pattern {
		if escaped {
			escaped = false
			continue
		}

		if ch == '\\' {
			escaped = true
			continue
		}

		if ch == '(' {
			depth++
		} else if ch == ')' {
			depth--
		}
	}

	// Add missing closing parentheses
	if depth > 0 {
		for i := 0; i < depth; i++ {
			pattern += ")"
		}
	}

	return pattern
}

// compileRegexSafe compiles a regex pattern with automatic parenthesis fixing
func compileRegexSafe(pattern string) (*regexp.Regexp, error) {
	fixedPattern := fixUnclosedParentheses(pattern)
	return regexp.Compile(fixedPattern)
}

// highlightCaptureGroups highlights capture groups in a line with different colors
func highlightCaptureGroups(line string, regex *regexp.Regexp) string {
	matches := regex.FindStringSubmatchIndex(line)
	if matches == nil {
		return line
	}

	// Build highlighted string
	var result strings.Builder
	lastEnd := 0

	// Start from group 1 (skip full match at index 0)
	for i := 1; i < len(matches)/2; i++ {
		start := matches[i*2]
		end := matches[i*2+1]

		if start == -1 || end == -1 {
			continue
		}

		// Add text before this group
		if start > lastEnd {
			result.WriteString(line[lastEnd:start])
		}

		// Add highlighted group
		groupText := line[start:end]
		colorIndex := (i - 1) % len(captureGroupColors)
		style := lipgloss.NewStyle().
			Foreground(captureGroupColors[colorIndex]).
			Bold(true).
			Background(lipgloss.Color("#333333"))
		result.WriteString(style.Render(groupText))

		lastEnd = end
	}

	// Add remaining text
	if lastEnd < len(line) {
		result.WriteString(line[lastEnd:])
	}

	return result.String()
}

// wrapText wraps text to fit within a given width
func wrapText(text string, width int) []string {
	if width <= 0 {
		return []string{text}
	}

	// Strip ANSI codes for length calculation
	plainText := stripAnsiCodes(text)

	if len(plainText) <= width {
		return []string{text}
	}

	var lines []string
	var currentLine strings.Builder
	var plainCurrentLine strings.Builder
	words := strings.Fields(text)
	plainWords := strings.Fields(plainText)

	for i, word := range words {
		plainWord := plainWords[i]

		if plainCurrentLine.Len() == 0 {
			// First word on the line
			currentLine.WriteString(word)
			plainCurrentLine.WriteString(plainWord)
		} else if plainCurrentLine.Len()+1+len(plainWord) <= width {
			// Word fits on current line
			currentLine.WriteString(" ")
			currentLine.WriteString(word)
			plainCurrentLine.WriteString(" ")
			plainCurrentLine.WriteString(plainWord)
		} else {
			// Word doesn't fit, start new line
			lines = append(lines, currentLine.String())
			currentLine.Reset()
			plainCurrentLine.Reset()
			currentLine.WriteString(word)
			plainCurrentLine.WriteString(plainWord)
		}
	}

	// Add the last line
	if currentLine.Len() > 0 {
		lines = append(lines, currentLine.String())
	}

	if len(lines) == 0 {
		return []string{text}
	}

	return lines
}

// stripAnsiCodes removes ANSI escape codes from a string for length calculation
func stripAnsiCodes(text string) string {
	// Simple ANSI code stripper - matches ESC[ followed by any characters until 'm'
	var result strings.Builder
	inEscape := false

	for i := 0; i < len(text); i++ {
		ch := text[i]

		if ch == 27 && i+1 < len(text) && text[i+1] == '[' { // ESC[
			inEscape = true
			i++ // Skip the '['
			continue
		}

		if inEscape {
			if ch == 'm' {
				inEscape = false
			}
			continue
		}

		result.WriteByte(ch)
	}

	return result.String()
}

// needsSplitView determines if we need to split the view and returns pane assignments
func (m *Model) needsSplitView() (map[string]string, bool) {
	m.logsMutex.RLock()
	defer m.logsMutex.RUnlock()

	hasLeft := false
	hasRight := false

	// Check if any sources are assigned to specific panes
	for _, source := range m.sourcesList {
		pane := m.sourcePanes[source]
		if pane == "right" {
			hasRight = true
		} else {
			// pane == "left" or pane == "" (default to left)
			hasLeft = true
		}
	}

	// Need split view if we have sources on both sides
	needsSplit := hasLeft && hasRight

	return m.sourcePanes, needsSplit
}

// renderViewports renders the viewports (single or split)
func (m *Model) renderViewports() string {
	_, needsSplit := m.needsSplitView()

	if needsSplit {
		// Split view - render both panes side by side
		leftView := m.viewportLeft.View()
		rightView := m.viewportRight.View()

		// Use lipgloss to place them side by side
		return lipgloss.JoinHorizontal(
			lipgloss.Top,
			leftView,
			lipgloss.NewStyle().Render("│"), // Separator
			rightView,
		)
	}

	// Single view - just render left viewport
	return m.viewportLeft.View()
}
