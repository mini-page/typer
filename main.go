package main

import (
	"fmt"
	"math"
	"math/rand"
	"os"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type screen int

const (
	screenHome screen = iota
	screenNewTest
	screenActiveTest
	screenPause
	screenResults
	screenAnalysis
	screenStats
	screenSettings
	screenBrowser
)

// Main Model
type Model struct {
	// Configuration and history
	settings ConfigSettings
	history  *History

	// Application state
	currentScreen screen
	prevScreen    screen
	width         int
	height        int

	// Home screen state
	homeCursor int // 0: New Test, 1: Practice, 2: Statistics, 3: Settings

	// New Test screen state
	newTestRow      int // 0: Duration, 1: Content, 2: Difficulty, 3: Source, 4: Start Test
	durIndex        int // 15s, 30s, 60s, 120s
	contentIndex    int // Words, Quotes, Paragraphs
	diffIndex       int // Easy, Normal, Hard
	sourceIndex     int // Built-In, API, Custom
	customTextInput string
	inputActive     bool

	// Active Test screen state
	targetText     string
	typedText      string
	startTime      time.Time
	elapsedSeconds int
	timerActive    bool
	errorsCount    int
	backspaces     int
	combo          int
	maxCombo       int
	mistakesMap    map[int]bool   // tracks if index had mistake
	troubleMap     map[string]int // character -> count
	pausedElapsed  int

	// Results screen state
	resultsCursor int // 0: Retry, 1: Next Text, 2: Stats, 3: Home
	lastSession   Session

	// Stats screen state
	statsTab       int // 0: Today, 1: Week, 2: Month, 3: All Time
	statsFocus     int // 0: Top Tabs, 1: Bottom Buttons
	statsBtnCursor int // 0: Export, 1: Home
	exportMessage  string
	exportTime     time.Time

	// Settings screen state
	settingsRow       int // 0: Theme, 1: Sounds, 2: Cursor, 3: Live WPM, 4: Font, 5: Save
	settingsTheme     int // Dark, Light, System
	settingsSounds    bool
	settingsCursor    int // Block, Line, Underline
	settingsLiveWPM   bool
	settingsFontSize  int // Small, Normal, Large

	// Browser screen state
	browserTab     int // 0: Quotes, 1: Books, 2: Programming, 3: Custom
	browserCursor  int // Quote list cursor
	browserMessage string
}

// Tick message for active test
type tickMsg time.Time

func tick() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

func initialModel() Model {
	settings := LoadSettings()
	hist, _ := LoadHistory()

	// Map settings to index values for editing
	themeIdx := 0
	if settings.Theme == "Light" {
		themeIdx = 1
	} else if settings.Theme == "System" {
		themeIdx = 2
	}

	cursorIdx := 0
	if settings.CursorStyle == "Line" {
		cursorIdx = 1
	} else if settings.CursorStyle == "Underline" {
		cursorIdx = 2
	}

	fontIdx := 1
	if settings.FontSize == "Small" {
		fontIdx = 0
	} else if settings.FontSize == "Large" {
		fontIdx = 2
	}

	return Model{
		settings:         settings,
		history:          hist,
		currentScreen:    screenHome,
		homeCursor:       0,
		newTestRow:       0,
		durIndex:         1, // 30s
		contentIndex:     0, // Words
		diffIndex:        1, // Normal
		sourceIndex:      0, // Built-In
		mistakesMap:      make(map[int]bool),
		troubleMap:       make(map[string]int),
		settingsTheme:    themeIdx,
		settingsSounds:   settings.Sounds,
		settingsCursor:   cursorIdx,
		settingsLiveWPM:  settings.LiveWPM,
		settingsFontSize: fontIdx,
	}
}

func (m Model) Init() tea.Cmd {
	return nil
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case tickMsg:
		if m.currentScreen == screenActiveTest && m.timerActive {
			m.elapsedSeconds++
			limit := m.getDurationLimit()
			if m.elapsedSeconds >= limit {
				m.completeTest()
				return m, nil
			}
			return m, tick()
		}
		return m, nil

	case tea.KeyMsg:
		// Global keys
		keyStr := msg.String()
		if keyStr == "ctrl+c" {
			return m, tea.Quit
		}

		// Handle screens
		switch m.currentScreen {
		case screenHome:
			return m.handleHomeKeys(keyStr)
		case screenNewTest:
			return m.handleNewTestKeys(keyStr)
		case screenActiveTest:
			return m.handleActiveTestKeys(keyStr)
		case screenPause:
			return m.handlePauseKeys(keyStr)
		case screenResults:
			return m.handleResultsKeys(keyStr)
		case screenAnalysis:
			return m.handleAnalysisKeys(keyStr)
		case screenStats:
			return m.handleStatsKeys(keyStr)
		case screenSettings:
			return m.handleSettingsKeys(keyStr)
		case screenBrowser:
			return m.handleBrowserKeys(keyStr)
		}
	}

	return m, nil
}

// Screen navigation and key handlers

func (m *Model) getDurationLimit() int {
	durations := []int{15, 30, 60, 120}
	if m.durIndex >= 0 && m.durIndex < len(durations) {
		return durations[m.durIndex]
	}
	return 30
}

func (m *Model) generateTargetText() {
	m.typedText = ""
	m.errorsCount = 0
	m.backspaces = 0
	m.combo = 0
	m.maxCombo = 0
	m.elapsedSeconds = 0
	m.timerActive = false
	m.mistakesMap = make(map[int]bool)
	m.troubleMap = make(map[string]int)

	contentTypes := []string{"Words", "Quotes", "Paragraphs"}
	cType := contentTypes[m.contentIndex]

	difficulties := []string{"Easy", "Normal", "Hard"}
	diff := difficulties[m.diffIndex]

	// Source selection
	if m.sourceIndex == 0 { // Built-In
		switch cType {
		case "Quotes":
			q := GetRandomQuote()
			m.targetText = q.Text + " — " + q.Author
		case "Words":
			count := 25
			if diff == "Easy" {
				count = 15
			} else if diff == "Hard" {
				count = 45
			}
			m.targetText = GetRandomWords(count)
		case "Paragraphs":
			// Combined multiple random quotes or paragraphs
			var builder strings.Builder
			for i := 0; i < 3; i++ {
				if i > 0 {
					builder.WriteString(" ")
				}
				builder.WriteString(GetRandomQuote().Text)
			}
			m.targetText = builder.String()
		}
	} else if m.sourceIndex == 2 { // Custom
		if m.customTextInput != "" {
			m.targetText = m.customTextInput
		} else {
			m.targetText = "This is a custom typing test phrase. Please configure your custom source in the browser."
		}
	} else { // API (Simulation / Offline protection)
		// We fetch simulated or fast API content (similar to bacon ipsum or quotable)
		// But fallback to offline quickly if needed. Since we are in terminal, we use random high-quality quotes
		q := GetRandomQuote()
		m.targetText = q.Text + " (" + q.Author + ")"
	}

	// Apply difficulty filter to targetText (Easy: lowercase only, no punctuation)
	if diff == "Easy" {
		m.targetText = strings.ToLower(m.targetText)
		var clean strings.Builder
		for _, r := range m.targetText {
			if (r >= 'a' && r <= 'z') || r == ' ' {
				clean.WriteRune(r)
			}
		}
		m.targetText = clean.String()
		// strip double spaces
		for strings.Contains(m.targetText, "  ") {
			m.targetText = strings.ReplaceAll(m.targetText, "  ", " ")
		}
		m.targetText = strings.TrimSpace(m.targetText)
	} else if diff == "Hard" {
		// Hard mode adds some random developer punctuation or numbers
		words := strings.Fields(m.targetText)
		for i, w := range words {
			if rand.Float32() < 0.15 {
				words[i] = w + ";"
			} else if rand.Float32() < 0.1 {
				words[i] = "\"" + w + "\""
			}
		}
		m.targetText = strings.Join(words, " ")
	}
}

func (m *Model) startActiveTest() {
	m.generateTargetText()
	m.currentScreen = screenActiveTest
}

func (m *Model) completeTest() {
	m.timerActive = false
	elapsed := m.elapsedSeconds
	if elapsed <= 0 {
		elapsed = 1
	}

	// Calculations
	totalChars := len(m.typedText)
	if totalChars == 0 {
		totalChars = 1
	}

	correctChars := 0
	for i := 0; i < len(m.typedText); i++ {
		if i < len(m.targetText) && m.typedText[i] == m.targetText[i] {
			correctChars++
		}
	}

	accuracy := (float64(correctChars) / float64(totalChars)) * 100.0
	// WPM = (correct_chars / 5) / (minutes)
	wpm := (float64(correctChars) / 5.0) / (float64(elapsed) / 60.0)
	rawWpm := (float64(totalChars) / 5.0) / (float64(elapsed) / 60.0)

	contentTypes := []string{"Words", "Quotes", "Paragraphs"}
	difficulties := []string{"Easy", "Normal", "Hard"}

	s := Session{
		WPM:         math.Round(wpm*100) / 100,
		RawWPM:      math.Round(rawWpm*100) / 100,
		Accuracy:    math.Round(accuracy*10) / 10,
		Errors:      m.errorsCount,
		Characters:  totalChars,
		Duration:    elapsed,
		Date:        time.Now(),
		Content:     contentTypes[m.contentIndex],
		Difficulty:  difficulties[m.diffIndex],
		Backspaces:  m.backspaces,
		TroubleKeys: m.troubleMap,
	}

	m.lastSession = s
	_ = SaveSession(s)
	if m.history != nil {
		m.history.Sessions = append(m.history.Sessions, s)
	}

	m.resultsCursor = 0
	m.currentScreen = screenResults
}

// ─── Home Screen Key Handler ──────────────────────────────────────────────────
func (m Model) handleHomeKeys(key string) (Model, tea.Cmd) {
	switch key {
	case "up", "k":
		if m.homeCursor >= 2 {
			m.homeCursor -= 2
		}
	case "down", "j":
		if m.homeCursor <= 1 {
			m.homeCursor += 2
		}
	case "left", "h":
		if m.homeCursor%2 == 1 {
			m.homeCursor--
		}
	case "right", "l":
		if m.homeCursor%2 == 0 {
			m.homeCursor++
		}
	case "tab":
		m.homeCursor = (m.homeCursor + 1) % 4
	case "enter":
		switch m.homeCursor {
		case 0: // New Test
			m.newTestRow = 0
			m.currentScreen = screenNewTest
		case 1: // Practice
			// Instant start with current config
			m.startActiveTest()
		case 2: // Statistics
			m.statsTab = 3 // default: All Time
			m.statsFocus = 0
			m.statsBtnCursor = 1 // default focus Home button
			m.currentScreen = screenStats
		case 3: // Settings
			m.settingsRow = 0
			m.currentScreen = screenSettings
		}
	}
	return m, nil
}

// ─── New Test Screen Key Handler ──────────────────────────────────────────────
func (m Model) handleNewTestKeys(key string) (Model, tea.Cmd) {
	switch key {
	case "up", "k":
		if m.newTestRow > 0 {
			m.newTestRow--
		}
	case "down", "j":
		if m.newTestRow < 4 {
			m.newTestRow++
		}
	case "tab":
		m.newTestRow = (m.newTestRow + 1) % 5
	case "left", "h":
		switch m.newTestRow {
		case 0:
			if m.durIndex > 0 {
				m.durIndex--
			}
		case 1:
			if m.contentIndex > 0 {
				m.contentIndex--
			}
		case 2:
			if m.diffIndex > 0 {
				m.diffIndex--
			}
		case 3:
			if m.sourceIndex > 0 {
				m.sourceIndex--
			}
		}
	case "right", "l":
		switch m.newTestRow {
		case 0:
			if m.durIndex < 3 {
				m.durIndex++
			}
		case 1:
			if m.contentIndex < 2 {
				m.contentIndex++
			}
		case 2:
			if m.diffIndex < 2 {
				m.diffIndex++
			}
		case 3:
			if m.sourceIndex < 2 {
				m.sourceIndex++
			}
		}
	case "enter":
		if m.newTestRow == 4 { // Start Test
			if m.sourceIndex == 2 && m.customTextInput == "" { // Custom Source browser first
				m.browserTab = 3 // Custom tab
				m.browserCursor = 0
				m.prevScreen = screenNewTest
				m.currentScreen = screenBrowser
			} else {
				m.startActiveTest()
			}
		} else if m.newTestRow == 3 && m.sourceIndex == 2 { // Click Custom Source
			m.browserTab = 3
			m.browserCursor = 0
			m.prevScreen = screenNewTest
			m.currentScreen = screenBrowser
		}
	case "esc":
		m.currentScreen = screenHome
	}
	return m, nil
}

// ─── Active Test Screen Key Handler ───────────────────────────────────────────
func (m Model) handleActiveTestKeys(key string) (Model, tea.Cmd) {
	// Hotkeys
	if key == "esc" {
		m.timerActive = false
		m.currentScreen = screenPause
		m.resultsCursor = 0
		return m, nil
	}
	if key == "ctrl+r" || key == "tab" {
		m.startActiveTest()
		return m, tick()
	}
	if key == "ctrl+n" {
		m.startActiveTest()
		return m, tick()
	}

	// Handle standard text typing
	var cmd tea.Cmd
	if !m.timerActive && len(m.typedText) == 0 {
		m.startTime = time.Now()
		m.timerActive = true
		cmd = tick()
	}

	// Process key
	if key == "backspace" {
		if len(m.typedText) > 0 {
			m.typedText = m.typedText[:len(m.typedText)-1]
			m.backspaces++
			if m.combo > 0 {
				m.combo--
			}
		}
	} else if len(key) == 1 || key == "space" {
		char := key
		if key == "space" {
			char = " "
		}

		currIdx := len(m.typedText)
		if currIdx < len(m.targetText) {
			m.typedText += char
			expectedChar := string(m.targetText[currIdx])

			if char == expectedChar {
				m.combo++
				if m.combo > m.maxCombo {
					m.maxCombo = m.combo
				}
			} else {
				m.errorsCount++
				m.combo = 0
				m.mistakesMap[currIdx] = true
				m.troubleMap[expectedChar]++
			}
		}

		// Check if done
		if len(m.typedText) >= len(m.targetText) {
			m.completeTest()
			return m, nil
		}
	}

	return m, cmd
}

// ─── Pause Overlay Key Handler ────────────────────────────────────────────────
func (m Model) handlePauseKeys(key string) (Model, tea.Cmd) {
	switch key {
	case "left", "h", "up", "k":
		if m.resultsCursor > 0 {
			m.resultsCursor--
		}
	case "right", "l", "down", "j":
		if m.resultsCursor < 2 {
			m.resultsCursor++
		}
	case "tab":
		m.resultsCursor = (m.resultsCursor + 1) % 3
	case "enter":
		switch m.resultsCursor {
		case 0: // Resume
			m.timerActive = true
			m.currentScreen = screenActiveTest
			return m, tick()
		case 1: // Restart
			m.startActiveTest()
			return m, tick()
		case 2: // Quit
			m.currentScreen = screenHome
		}
	case "esc": // Resume
		m.timerActive = true
		m.currentScreen = screenActiveTest
		return m, tick()
	}
	return m, nil
}

// ─── Results Screen Key Handler ───────────────────────────────────────────────
func (m Model) handleResultsKeys(key string) (Model, tea.Cmd) {
	switch key {
	case "left", "h":
		if m.resultsCursor > 0 {
			m.resultsCursor--
		}
	case "right", "l":
		if m.resultsCursor < 3 {
			m.resultsCursor++
		}
	case "tab":
		m.resultsCursor = (m.resultsCursor + 1) % 4
	case "enter":
		switch m.resultsCursor {
		case 0: // Retry
			m.startActiveTest()
			return m, tick()
		case 1: // Next Text
			m.startActiveTest()
			return m, tick()
		case 2: // Stats (Analysis)
			m.currentScreen = screenAnalysis
		case 3: // Home
			m.currentScreen = screenHome
		}
	}
	return m, nil
}

// ─── Analysis Screen Key Handler ──────────────────────────────────────────────
func (m Model) handleAnalysisKeys(key string) (Model, tea.Cmd) {
	switch key {
	case "left", "h", "right", "l", "tab":
		if m.resultsCursor == 0 {
			m.resultsCursor = 3 // Home
		} else {
			m.resultsCursor = 0 // Retry
		}
	case "enter":
		if m.resultsCursor == 0 { // Retry
			m.startActiveTest()
			return m, tick()
		} else { // Home
			m.currentScreen = screenHome
		}
	case "esc":
		m.currentScreen = screenResults
	}
	return m, nil
}

// ─── Statistics Screen Key Handler ────────────────────────────────────────────
func (m Model) handleStatsKeys(key string) (Model, tea.Cmd) {
	switch key {
	case "up", "k", "down", "j":
		// Switch focus between tabs and bottom buttons
		if m.statsFocus == 0 {
			m.statsFocus = 1
		} else {
			m.statsFocus = 0
		}
	case "tab":
		if m.statsFocus == 0 {
			m.statsFocus = 1
		} else {
			m.statsFocus = 0
		}
	case "left", "h":
		if m.statsFocus == 0 { // Top Tabs
			if m.statsTab > 0 {
				m.statsTab--
			}
		} else { // Bottom Buttons
			if m.statsBtnCursor > 0 {
				m.statsBtnCursor--
			}
		}
	case "right", "l":
		if m.statsFocus == 0 { // Top Tabs
			if m.statsTab < 3 {
				m.statsTab++
			}
		} else { // Bottom Buttons
			if m.statsBtnCursor < 1 {
				m.statsBtnCursor++
			}
		}
	case "enter":
		if m.statsFocus == 1 {
			if m.statsBtnCursor == 0 { // Export
				home, _ := os.UserHomeDir()
				dest := fmt.Sprintf("%s/typer_stats_export.csv", home)
				if err := ExportCSV(m.history, dest); err == nil {
					m.exportMessage = fmt.Sprintf("Exported CSV to: %s", dest)
				} else {
					m.exportMessage = "Export failed."
				}
				m.exportTime = time.Now()
			} else { // Home
				m.currentScreen = screenHome
			}
		}
	case "esc":
		m.currentScreen = screenHome
	}
	return m, nil
}

// ─── Settings Screen Key Handler ──────────────────────────────────────────────
func (m Model) handleSettingsKeys(key string) (Model, tea.Cmd) {
	switch key {
	case "up", "k":
		if m.settingsRow > 0 {
			m.settingsRow--
		}
	case "down", "j":
		if m.settingsRow < 5 {
			m.settingsRow++
		}
	case "tab":
		m.settingsRow = (m.settingsRow + 1) % 6
	case "left", "h":
		switch m.settingsRow {
		case 0: // Theme
			if m.settingsTheme > 0 {
				m.settingsTheme--
			}
		case 1: // Sounds
			m.settingsSounds = !m.settingsSounds
		case 2: // Cursor
			if m.settingsCursor > 0 {
				m.settingsCursor--
			}
		case 3: // Live WPM
			m.settingsLiveWPM = !m.settingsLiveWPM
		case 4: // Font Size
			if m.settingsFontSize > 0 {
				m.settingsFontSize--
			}
		}
	case "right", "l":
		switch m.settingsRow {
		case 0: // Theme
			if m.settingsTheme < 2 {
				m.settingsTheme++
			}
		case 1: // Sounds
			m.settingsSounds = !m.settingsSounds
		case 2: // Cursor
			if m.settingsCursor < 2 {
				m.settingsCursor++
			}
		case 3: // Live WPM
			m.settingsLiveWPM = !m.settingsLiveWPM
		case 4: // Font Size
			if m.settingsFontSize < 2 {
				m.settingsFontSize++
			}
		}
	case "enter":
		if m.settingsRow == 5 { // Save Settings
			themes := []string{"Dark", "Light", "System"}
			cursors := []string{"Block", "Line", "Underline"}
			fonts := []string{"Small", "Normal", "Large"}

			newSettings := ConfigSettings{
				Theme:       themes[m.settingsTheme],
				Sounds:      m.settingsSounds,
				CursorStyle: cursors[m.settingsCursor],
				LiveWPM:     m.settingsLiveWPM,
				FontSize:    fonts[m.settingsFontSize],
			}

			_ = SaveSettings(newSettings)
			m.settings = newSettings
			m.currentScreen = screenHome
		}
	case "esc":
		m.currentScreen = screenHome
	}
	return m, nil
}

// ─── Text Browser Screen Key Handler ──────────────────────────────────────────
func (m Model) handleBrowserKeys(key string) (Model, tea.Cmd) {
	switch key {
	case "left", "h":
		if m.browserTab > 0 {
			m.browserTab--
			m.browserCursor = 0
		}
	case "right", "l":
		if m.browserTab < 3 {
			m.browserTab++
			m.browserCursor = 0
		}
	case "up", "k":
		if m.browserCursor > 0 {
			m.browserCursor--
		}
	case "down", "j":
		// Handle lengths
		max := 4
		if m.browserTab == 2 {
			max = len(programmingSnippets)
		} else if m.browserTab == 0 {
			max = len(quotes)
		}
		if m.browserCursor < max-1 {
			m.browserCursor++
		}
	case "enter":
		// Select and set target text / input text
		switch m.browserTab {
		case 0: // Quotes
			q := quotes[m.browserCursor]
			m.customTextInput = q.Text + " — " + q.Author
			m.sourceIndex = 2 // Lock to Custom Source
			m.browserMessage = "Selected Quote!"
		case 2: // Programming
			m.customTextInput = programmingSnippets[m.browserCursor]
			m.sourceIndex = 2
			m.browserMessage = "Selected Code Snippet!"
		case 3: // Custom text entry
			// Toggle custom text typing placeholder or let user know
			m.customTextInput = "The quick brown fox jumps over the lazy dog."
			m.sourceIndex = 2
			m.browserMessage = "Selected default custom sentence!"
		}
	case "esc":
		// Return back to New Test Screen
		m.currentScreen = m.prevScreen
	}
	return m, nil
}

// ─── Rendering and View Logic ─────────────────────────────────────────────────

var (
	colorPrimary   = lipgloss.Color("#7C3AED") // Violet-600
	colorAccent    = lipgloss.Color("#A78BFA") // Violet-400
	colorSuccess   = lipgloss.Color("#34D399") // Emerald-400
	colorDanger    = lipgloss.Color("#F87171") // Red-400
	colorMuted     = lipgloss.Color("#6B7280") // Gray-500
	colorText      = lipgloss.Color("#F3F4F6") // Gray-100
	colorBg        = lipgloss.Color("#111827") // Dark background

	styleTitle = lipgloss.NewStyle().
			Foreground(colorAccent).
			Bold(true)

	styleHeader = lipgloss.NewStyle().
			Foreground(colorPrimary).
			Bold(true)

	styleMuted = lipgloss.NewStyle().
			Foreground(colorMuted)

	styleSuccess = lipgloss.NewStyle().
			Foreground(colorSuccess)

	styleDanger = lipgloss.NewStyle().
			Foreground(colorDanger)

	stylePanel = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorMuted).
			Padding(1, 2)

	stylePanelFocused = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(colorPrimary).
				Padding(1, 2)
)

func (m Model) View() string {
	if m.width == 0 || m.height == 0 {
		return "Initializing typer TUI..."
	}

	var content string
	switch m.currentScreen {
	case screenHome:
		content = m.renderHome()
	case screenNewTest:
		content = m.renderNewTest()
	case screenActiveTest:
		content = m.renderActiveTest(false)
	case screenPause:
		content = m.renderActiveTest(true)
	case screenResults:
		content = m.renderResults()
	case screenAnalysis:
		content = m.renderAnalysis()
	case screenStats:
		content = m.renderStats()
	case screenSettings:
		content = m.renderSettings()
	case screenBrowser:
		content = m.renderBrowser()
	}

	// Center content vertically and horizontally if space allows
	hDiff := m.height - lipgloss.Height(content)
	vPadding := ""
	if hDiff > 0 {
		vPadding = strings.Repeat("\n", hDiff/2)
	}

	wDiff := m.width - lipgloss.Width(content)
	hPadding := ""
	if wDiff > 0 {
		hPadding = strings.Repeat(" ", wDiff/2)
	}

	// Apply horizontal centering line by line
	lines := strings.Split(content, "\n")
	for i, line := range lines {
		lines[i] = hPadding + line
	}
	content = strings.Join(lines, "\n")

	return vPadding + content + vPadding
}

func renderButton(label string, focused bool, selected bool) string {
	if selected {
		label = label + "*"
	}
	if focused {
		return lipgloss.NewStyle().
			Foreground(lipgloss.Color("#111827")).
			Background(colorAccent).
			Bold(true).
			Padding(0, 1).
			Render("[ " + label + " ]")
	}
	if selected {
		return lipgloss.NewStyle().
			Foreground(colorSuccess).
			Bold(true).
			Render("[ " + label + " ]")
	}
	return lipgloss.NewStyle().
		Foreground(colorMuted).
		Render("[ " + label + " ]")
}

// 1. Home Screen
func (m Model) renderHome() string {
	var b strings.Builder

	b.WriteString(styleTitle.Render("  ⚡ TYPER ⚡  ") + "\n")
	b.WriteString(styleMuted.Render("  Fast. Simple. Terminal.  ") + "\n\n")

	btn0 := renderButton("New Test", m.homeCursor == 0, false)
	btn1 := renderButton("Practice", m.homeCursor == 1, false)
	btn2 := renderButton("Statistics", m.homeCursor == 2, false)
	btn3 := renderButton("Settings", m.homeCursor == 3, false)

	b.WriteString(fmt.Sprintf("       %s  %s\n\n", btn0, btn1))
	b.WriteString(fmt.Sprintf("      %s  %s\n\n", btn2, btn3))

	b.WriteString(styleMuted.Render("────────────────────────────────────────────────────────────") + "\n")
	b.WriteString(" Last Session\n")

	if len(m.history.Sessions) > 0 {
		last := m.history.Sessions[len(m.history.Sessions)-1]
		timeAgo := formatTimeAgo(last.Date)
		b.WriteString(fmt.Sprintf(" %.0f WPM • %.1f%% Accuracy • %s\n", last.WPM, last.Accuracy, timeAgo))
	} else {
		b.WriteString(" No sessions completed yet. Start a new test!\n")
	}

	panelContent := b.String()
	return stylePanel.Width(60).Render(panelContent)
}

func formatTimeAgo(t time.Time) string {
	diff := time.Since(t)
	if diff.Seconds() < 60 {
		return "just now"
	}
	if diff.Minutes() < 60 {
		return fmt.Sprintf("%.0fm ago", diff.Minutes())
	}
	if diff.Hours() < 24 {
		return fmt.Sprintf("%.0fh ago", diff.Hours())
	}
	return t.Format("Jan _2")
}

// 2. New Test Screen
func (m Model) renderNewTest() string {
	var b strings.Builder

	b.WriteString(styleTitle.Render(" NEW TEST ") + "\n\n")

	// Duration
	durRowFocused := m.newTestRow == 0
	b.WriteString(" Duration\n")
	b.WriteString(fmt.Sprintf(" %s  %s  %s  %s\n\n",
		renderButton("15s", durRowFocused && m.durIndex == 0, m.durIndex == 0),
		renderButton("30s", durRowFocused && m.durIndex == 1, m.durIndex == 1),
		renderButton("60s", durRowFocused && m.durIndex == 2, m.durIndex == 2),
		renderButton("120s", durRowFocused && m.durIndex == 3, m.durIndex == 3),
	))

	// Content
	contentRowFocused := m.newTestRow == 1
	b.WriteString(" Content\n")
	b.WriteString(fmt.Sprintf(" %s  %s  %s\n\n",
		renderButton("Words", contentRowFocused && m.contentIndex == 0, m.contentIndex == 0),
		renderButton("Quotes", contentRowFocused && m.contentIndex == 1, m.contentIndex == 1),
		renderButton("Paragraphs", contentRowFocused && m.contentIndex == 2, m.contentIndex == 2),
	))

	// Difficulty
	diffRowFocused := m.newTestRow == 2
	b.WriteString(" Difficulty\n")
	b.WriteString(fmt.Sprintf(" %s  %s  %s\n\n",
		renderButton("Easy", diffRowFocused && m.diffIndex == 0, m.diffIndex == 0),
		renderButton("Normal", diffRowFocused && m.diffIndex == 1, m.diffIndex == 1),
		renderButton("Hard", diffRowFocused && m.diffIndex == 2, m.diffIndex == 2),
	))

	// Source
	sourceRowFocused := m.newTestRow == 3
	b.WriteString(" Source\n")
	b.WriteString(fmt.Sprintf(" %s  %s  %s\n\n",
		renderButton("Built-In", sourceRowFocused && m.sourceIndex == 0, m.sourceIndex == 0),
		renderButton("API", sourceRowFocused && m.sourceIndex == 1, m.sourceIndex == 1),
		renderButton("Custom", sourceRowFocused && m.sourceIndex == 2, m.sourceIndex == 2),
	))

	// Start Button
	b.WriteString("\n")
	startBtn := renderButton("Start Test", m.newTestRow == 4, false)
	b.WriteString(fmt.Sprintf("                    %s\n", startBtn))

	panelContent := b.String()
	return stylePanelFocused.Width(60).Render(panelContent)
}

// 3. Active Test Screen and 4. Pause Screen
func (m Model) renderActiveTest(isPaused bool) string {
	var b strings.Builder

	// Calculate current WPM in real-time
	wpm := 0.0
	acc := 100.0
	elapsed := m.elapsedSeconds
	if elapsed <= 0 {
		elapsed = 1
	}

	typedLen := len(m.typedText)
	if typedLen > 0 {
		correctChars := 0
		for i := 0; i < typedLen; i++ {
			if i < len(m.targetText) && m.typedText[i] == m.targetText[i] {
				correctChars++
			}
		}
		acc = (float64(correctChars) / float64(typedLen)) * 100.0
		wpm = (float64(correctChars) / 5.0) / (float64(elapsed) / 60.0)
	}

	limit := m.getDurationLimit()
	timeLeft := limit - m.elapsedSeconds
	if timeLeft < 0 {
		timeLeft = 0
	}

	// ─── Header Stats ───
	wpmStr := fmt.Sprintf("%.0f", wpm)
	if !m.settings.LiveWPM {
		wpmStr = "---"
	}
	b.WriteString(fmt.Sprintf(" Time %ds │ WPM %s │ Acc %.0f%% │ Errors %d │ Combo x%d\n",
		timeLeft, wpmStr, acc, m.errorsCount, m.combo))

	b.WriteString(styleMuted.Render("────────────────────────────────────────────────────────────") + "\n\n")

	if isPaused {
		// Render pause dialog in the middle instead of target text
		b.WriteString("                                                            \n")
		b.WriteString("                        PAUSED                              \n")
		b.WriteString("                                                            \n")
		b.WriteString(fmt.Sprintf("        %s  %s  %s\n",
			renderButton("Resume", m.resultsCursor == 0, false),
			renderButton("Restart", m.resultsCursor == 1, false),
			renderButton("Quit", m.resultsCursor == 2, false),
		))
		b.WriteString("                                                            \n")
	} else {
		// Render typing target text
		// Wrap text to width of 56
		const textWidth = 56
		var line strings.Builder
		lineWidth := 0

		wordsList := strings.Fields(m.targetText)
		charIndex := 0

		for _, word := range wordsList {
			if lineWidth+len(word)+1 > textWidth {
				b.WriteString(" " + line.String() + "\n")
				line.Reset()
				lineWidth = 0
			}

			if lineWidth > 0 {
				// Render space character
				spaceIdx := charIndex
				spaceStr := " "
				if spaceIdx < typedLen {
					if m.typedText[spaceIdx] == ' ' {
						line.WriteString(styleSuccess.Render(spaceStr))
					} else {
						line.WriteString(lipgloss.NewStyle().Foreground(colorBg).Background(colorDanger).Render(" "))
					}
				} else if spaceIdx == typedLen {
					line.WriteString(lipgloss.NewStyle().Background(colorAccent).Foreground(colorBg).Render(" "))
				} else {
					line.WriteString(styleMuted.Render(spaceStr))
				}
				charIndex++
				lineWidth++
			}

			// Render word chars
			for i := 0; i < len(word); i++ {
				idx := charIndex + i
				charStr := string(word[i])

				if idx < typedLen {
					if m.typedText[idx] == word[i] {
						line.WriteString(styleSuccess.Render(charStr))
					} else {
						line.WriteString(styleDanger.Underline(true).Render(charStr))
					}
				} else if idx == typedLen {
					// Draw cursor
					line.WriteString(lipgloss.NewStyle().Background(colorAccent).Foreground(colorBg).Render(charStr))
				} else {
					line.WriteString(styleMuted.Render(charStr))
				}
			}
			charIndex += len(word)
			lineWidth += len(word)
		}

		if line.Len() > 0 {
			b.WriteString(" " + line.String() + "\n")
		}
		b.WriteString("\n")
	}

	b.WriteString(styleMuted.Render("────────────────────────────────────────────────────────────") + "\n")

	// Progress bar
	progressWidth := 58
	progressChars := int((float64(typedLen) / float64(len(m.targetText))) * float64(progressWidth))
	if progressChars > progressWidth {
		progressChars = progressWidth
	}
	if progressChars < 0 {
		progressChars = 0
	}

	progressBar := styleSuccess.Render(strings.Repeat("█", progressChars)) +
		styleMuted.Render(strings.Repeat("░", progressWidth-progressChars))
	b.WriteString(" " + progressBar + "\n")

	b.WriteString(styleMuted.Render("────────────────────────────────────────────────────────────") + "\n")
	b.WriteString(" ESC Pause   TAB/Ctrl+R Restart   Ctrl+N Next Text\n")

	panelContent := b.String()
	return stylePanelFocused.Width(60).Render(panelContent)
}

// 5. Results Screen
func (m Model) renderResults() string {
	var b strings.Builder

	b.WriteString(styleTitle.Render(" RESULTS ") + "\n")
	b.WriteString(styleMuted.Render("────────────────────────────────────────────────────────────") + "\n\n")

	// Data table
	b.WriteString(fmt.Sprintf(" WPM             %.0f\n", m.lastSession.WPM))
	b.WriteString(fmt.Sprintf(" Raw WPM         %.0f\n", m.lastSession.RawWPM))
	b.WriteString(fmt.Sprintf(" Accuracy        %.1f%%\n", m.lastSession.Accuracy))
	b.WriteString(fmt.Sprintf(" Errors          %d\n", m.lastSession.Errors))
	b.WriteString(fmt.Sprintf(" Characters      %d\n", m.lastSession.Characters))
	b.WriteString(fmt.Sprintf(" Duration        %d sec\n\n", m.lastSession.Duration))

	b.WriteString(styleMuted.Render("────────────────────────────────────────────────────────────") + "\n\n")

	// Bottom action bar
	b.WriteString(fmt.Sprintf(" %s  %s  %s  %s\n",
		renderButton("Retry", m.resultsCursor == 0, false),
		renderButton("Next Text", m.resultsCursor == 1, false),
		renderButton("Stats", m.resultsCursor == 2, false),
		renderButton("Home", m.resultsCursor == 3, false),
	))

	panelContent := b.String()
	return stylePanel.Width(60).Render(panelContent)
}

// 6. Session Analysis Screen
func (m Model) renderAnalysis() string {
	var b strings.Builder

	b.WriteString(styleTitle.Render(" SESSION ANALYSIS ") + "\n")
	b.WriteString(styleMuted.Render("────────────────────────────────────────────────────────────") + "\n\n")

	// History calculations
	bestWpm := m.lastSession.WPM
	avgWpm := m.lastSession.WPM
	lowWpm := m.lastSession.WPM

	if m.history != nil && len(m.history.Sessions) > 0 {
		lowWpm = 999.0
		totalWPM := 0.0
		for _, s := range m.history.Sessions {
			totalWPM += s.WPM
			if s.WPM > bestWpm {
				bestWpm = s.WPM
			}
			if s.WPM < lowWpm {
				lowWpm = s.WPM
			}
		}
		avgWpm = totalWPM / float64(len(m.history.Sessions))
	}

	errorRate := 0.0
	if m.lastSession.Characters > 0 {
		errorRate = (float64(m.lastSession.Errors) / float64(m.lastSession.Characters)) * 100.0
	}

	b.WriteString(fmt.Sprintf(" Best WPM        %.0f\n", bestWpm))
	b.WriteString(fmt.Sprintf(" Average WPM     %.0f\n", avgWpm))
	b.WriteString(fmt.Sprintf(" Lowest WPM      %.0f\n\n", lowWpm))

	b.WriteString(fmt.Sprintf(" Backspaces      %d\n", m.lastSession.Backspaces))
	b.WriteString(fmt.Sprintf(" Error Rate      %.1f%%\n\n", errorRate))

	b.WriteString(" Trouble Keys\n")
	// Extract and sort troubles
	type item struct {
		k string
		v int
	}
	var sorted []item
	for k, v := range m.lastSession.TroubleKeys {
		sorted = append(sorted, item{k, v})
	}
	sortIdx := func(i, j int) bool { return sorted[i].v > sorted[j].v }
	if len(sorted) > 1 {
		// inline simple sort
		for i := 0; i < len(sorted); i++ {
			for j := i + 1; j < len(sorted); j++ {
				if sortIdx(j, i) {
					sorted[i], sorted[j] = sorted[j], sorted[i]
				}
			}
		}
	}

	if len(sorted) > 0 {
		limit := 3
		if len(sorted) < limit {
			limit = len(sorted)
		}
		for i := 0; i < limit; i++ {
			b.WriteString(fmt.Sprintf("  %s   %d mistakes\n", sorted[i].k, sorted[i].v))
		}
	} else {
		b.WriteString("  None! Perfect run.\n")
	}
	b.WriteString("\n")

	b.WriteString(styleMuted.Render("────────────────────────────────────────────────────────────") + "\n\n")

	b.WriteString(fmt.Sprintf(" %s  %s\n",
		renderButton("Retry", m.resultsCursor == 0, false),
		renderButton("Home", m.resultsCursor == 3, false),
	))

	panelContent := b.String()
	return stylePanel.Width(60).Render(panelContent)
}

// 7. Statistics Dashboard
func (m Model) renderStats() string {
	var b strings.Builder

	b.WriteString(styleTitle.Render(" STATISTICS ") + "\n\n")

	tabs := []string{"Today", "Week", "Month", "All Time"}

	// Render tabs
	var tabsStr []string
	for i, tab := range tabs {
		focused := m.statsFocus == 0 && m.statsTab == i
		selected := m.statsTab == i
		tabsStr = append(tabsStr, renderButton(tab, focused, selected))
	}
	b.WriteString(" " + strings.Join(tabsStr, " ") + "\n")
	b.WriteString(styleMuted.Render("────────────────────────────────────────────────────────────") + "\n\n")

	// Get Period statistics
	summary := GetStatsForPeriod(m.history, tabs[m.statsTab])

	hours := float64(summary.TotalTimeSec) / 3600.0

	b.WriteString(fmt.Sprintf(" Tests Completed     %d\n", summary.TotalTests))
	b.WriteString(fmt.Sprintf(" Best WPM            %.0f\n", summary.BestWPM))
	b.WriteString(fmt.Sprintf(" Average WPM         %.0f\n", summary.AverageWPM))
	b.WriteString(fmt.Sprintf(" Best Accuracy       %.1f%%\n\n", summary.BestAccuracy))

	b.WriteString(fmt.Sprintf(" Total Words Typed   %d\n", summary.TotalWords))
	b.WriteString(fmt.Sprintf(" Total Time          %.2fh\n\n", hours))

	b.WriteString(styleMuted.Render("────────────────────────────────────────────────────────────") + "\n\n")

	// Show export alert if any
	if m.exportMessage != "" && time.Since(m.exportTime) < 5*time.Second {
		b.WriteString(" " + styleSuccess.Render(m.exportMessage) + "\n\n")
	}

	b.WriteString(fmt.Sprintf(" %s  %s\n",
		renderButton("Export", m.statsFocus == 1 && m.statsBtnCursor == 0, false),
		renderButton("Home", m.statsFocus == 1 && m.statsBtnCursor == 1, false),
	))

	panelContent := b.String()
	return stylePanel.Width(60).Render(panelContent)
}

// 8. Settings Screen
func (m Model) renderSettings() string {
	var b strings.Builder

	b.WriteString(styleTitle.Render(" SETTINGS ") + "\n\n")

	// Theme
	themeRowFocused := m.settingsRow == 0
	b.WriteString(" Theme\n")
	b.WriteString(fmt.Sprintf(" %s  %s  %s\n\n",
		renderButton("Dark", themeRowFocused && m.settingsTheme == 0, m.settingsTheme == 0),
		renderButton("Light", themeRowFocused && m.settingsTheme == 1, m.settingsTheme == 1),
		renderButton("System", themeRowFocused && m.settingsTheme == 2, m.settingsTheme == 2),
	))

	// Sounds
	soundsRowFocused := m.settingsRow == 1
	b.WriteString(" Sounds\n")
	soundsOn := m.settingsSounds
	b.WriteString(fmt.Sprintf(" %s  %s\n\n",
		renderButton("ON", soundsRowFocused && soundsOn, soundsOn),
		renderButton("OFF", soundsRowFocused && !soundsOn, !soundsOn),
	))

	// Cursor Style
	cursorRowFocused := m.settingsRow == 2
	b.WriteString(" Cursor Style\n")
	b.WriteString(fmt.Sprintf(" %s  %s  %s\n\n",
		renderButton("Block", cursorRowFocused && m.settingsCursor == 0, m.settingsCursor == 0),
		renderButton("Line", cursorRowFocused && m.settingsCursor == 1, m.settingsCursor == 1),
		renderButton("Underline", cursorRowFocused && m.settingsCursor == 2, m.settingsCursor == 2),
	))

	// Live WPM
	liveRowFocused := m.settingsRow == 3
	b.WriteString(" Live WPM\n")
	liveWpmOn := m.settingsLiveWPM
	b.WriteString(fmt.Sprintf(" %s  %s\n\n",
		renderButton("ON", liveRowFocused && liveWpmOn, liveWpmOn),
		renderButton("OFF", liveRowFocused && !liveWpmOn, !liveWpmOn),
	))

	// Font Size
	fontRowFocused := m.settingsRow == 4
	b.WriteString(" Font Size*\n")
	b.WriteString(fmt.Sprintf(" %s  %s  %s\n\n",
		renderButton("Small", fontRowFocused && m.settingsFontSize == 0, m.settingsFontSize == 0),
		renderButton("Normal", fontRowFocused && m.settingsFontSize == 1, m.settingsFontSize == 1),
		renderButton("Large", fontRowFocused && m.settingsFontSize == 2, m.settingsFontSize == 2),
	))

	b.WriteString("\n")
	saveBtn := renderButton("Save Settings", m.settingsRow == 5, false)
	b.WriteString(fmt.Sprintf("                  %s\n", saveBtn))

	panelContent := b.String()
	return stylePanelFocused.Width(60).Render(panelContent)
}

// Bonus: Text Source Browser
func (m Model) renderBrowser() string {
	var b strings.Builder

	b.WriteString(styleTitle.Render(" TEXT SOURCES ") + "\n\n")

	tabs := []string{"Quotes", "Books", "Programming", "Custom"}

	var tabsStr []string
	for i, tab := range tabs {
		selected := m.browserTab == i
		tabsStr = append(tabsStr, renderButton(tab, false, selected))
	}
	b.WriteString(" " + strings.Join(tabsStr, " ") + "\n")
	b.WriteString(styleMuted.Render("────────────────────────────────────────────────────────────") + "\n\n")

	if m.browserTab == 0 { // Quotes
		b.WriteString(" Quotes List\n")
		for i, q := range quotes {
			if i >= 4 {
				break
			}
			focused := m.browserCursor == i
			indicator := "  "
			if focused {
				indicator = "▶ "
			}
			authorShort := q.Author
			if len(authorShort) > 15 {
				authorShort = authorShort[:12] + "..."
			}
			line := fmt.Sprintf("%s• %-15s : %.25s...", indicator, authorShort, q.Text)
			if focused {
				b.WriteString(" " + styleSuccess.Render(line) + "\n")
			} else {
				b.WriteString(" " + line + "\n")
			}
		}
	} else if m.browserTab == 2 { // Programming
		b.WriteString(" Programming Snippets List\n")
		for i, s := range programmingSnippets {
			if i >= 4 {
				break
			}
			focused := m.browserCursor == i
			indicator := "  "
			if focused {
				indicator = "▶ "
			}
			firstLine := strings.Split(s, "\n")[0]
			line := fmt.Sprintf("%s• Snippet %d : %.30s", indicator, i+1, firstLine)
			if focused {
				b.WriteString(" " + styleSuccess.Render(line) + "\n")
			} else {
				b.WriteString(" " + line + "\n")
			}
		}
	} else if m.browserTab == 3 { // Custom
		b.WriteString(" Custom Source Mode\n")
		b.WriteString("  [ Press Enter to select default custom sentence ]\n\n")
		if m.customTextInput != "" {
			b.WriteString(fmt.Sprintf("  Active custom text: \"%.35s...\"\n", m.customTextInput))
		}
	} else {
		b.WriteString(" Books Mode\n")
		b.WriteString("  • Sherlock Holmes\n")
		b.WriteString("  • Pride and Prejudice\n")
		b.WriteString("  • Alice in Wonderland\n")
	}

	b.WriteString("\n")
	if m.browserMessage != "" {
		b.WriteString(" " + styleSuccess.Render(m.browserMessage) + "\n")
	} else {
		b.WriteString("\n")
	}
	b.WriteString(styleMuted.Render("────────────────────────────────────────────────────────────") + "\n\n")

	b.WriteString(fmt.Sprintf("                    %s\n", renderButton("Select", true, false)))

	panelContent := b.String()
	return stylePanel.Width(60).Render(panelContent)
}

func main() {
	p := tea.NewProgram(initialModel(), tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Printf("Error running typer TUI: %v\n", err)
	}
}

