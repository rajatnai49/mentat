package ui

import (
	"fmt"
	"math"
	"os"
	"os/exec"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/rajatnai49/mentat/helpers"
	"github.com/rajatnai49/mentat/vault"
)

type styles struct {
	app           lipgloss.Style
	title         lipgloss.Style
	statusMessage lipgloss.Style
}

type editorErrMsg struct {
	err error
}

type successMsg struct {
	status string
}

func newStyles() styles {
	return styles{
		app: lipgloss.NewStyle().
			Padding(1, 2),
		title: lipgloss.NewStyle().
			Foreground(lipgloss.Color("#f4ede8")).
			Background(lipgloss.Color("#286983")).
			Padding(0, 1),
		statusMessage: lipgloss.NewStyle().
			Foreground(lipgloss.Color("#ea9d34")),
	}
}

type timerTickMsg time.Time

func timerTickCmd() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg {
		return timerTickMsg(t)
	})
}

type TaskListModel struct {
	styles       styles
	list         list.Model
	loadFn       func(bool) ([]vault.TaskItem, error)
	cfg          *vault.Config
	isAll        bool
	timerActive  bool
	timerTask    vault.TaskItem
	timerStart   time.Time
	timerElapsed time.Duration
}

func (m TaskListModel) Init() tea.Cmd {
	return tea.Batch(
		tea.RequestBackgroundColor,
	)
}

func (m TaskListModel) View() tea.View {
	if m.timerActive {
		totalSec := int(m.timerElapsed.Seconds())
		hrs := totalSec / 3600
		mins := (totalSec % 3600) / 60
		secs := totalSec % 60

		clock := fmt.Sprintf("%02d:%02d:%02d", hrs, mins, secs)

		header := lipgloss.NewStyle().
			Foreground(lipgloss.Color("#f4ede8")).
			Background(lipgloss.Color("#eb6f92")).
			Padding(0, 2).
			Bold(true).
			Render("Timer Running")

		taskTitle := lipgloss.NewStyle().
			Foreground(lipgloss.Color("#ebbcba")).
			Bold(true).
			Render(m.timerTask.Title())

		parts := []string{header, "", taskTitle}

		if desc := m.timerTask.Description(); desc != "" {
			taskDesc := lipgloss.NewStyle().
				Foreground(lipgloss.Color("#908caa")).
				Render(desc)
			parts = append(parts, taskDesc)
		}

		clockView := lipgloss.NewStyle().
			Foreground(lipgloss.Color("#c4a7e7")).
			Bold(true).
			Padding(1, 0).
			Render("⏱  " + clock)

		help := lipgloss.NewStyle().
			Foreground(lipgloss.Color("#6e6a86")).
			Render("enter / s: stop & save  •  esc: cancel")

		parts = append(parts, clockView, help)

		content := lipgloss.JoinVertical(lipgloss.Left, parts...)
		v := tea.NewView(m.styles.app.Render(content))
		v.AltScreen = true
		return v
	}

	v := tea.NewView(m.styles.app.Render(m.list.View()))
	v.AltScreen = true
	return v
}

func (m TaskListModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		h, v := m.styles.app.GetFrameSize()
		m.list.SetSize(
			msg.Width-h,
			msg.Height-v,
		)

	case timerTickMsg:
		if !m.timerActive {
			return m, nil
		}
		m.timerElapsed = time.Since(m.timerStart)
		return m, timerTickCmd()

	case tea.KeyPressMsg:
		if m.timerActive {
			switch msg.String() {
			case "enter", "s":
				m.timerActive = false
				elapsed := time.Since(m.timerStart)
				mins := int(math.Round(elapsed.Minutes()))
				if mins < 1 {
					return m, func() tea.Msg { return editorErrMsg{err: fmt.Errorf("Less than 1 min task are skipped")} }
				}

				total, err := helpers.AddTimeToTask(
					m.timerTask.Task.LineNumber,
					mins,
					m.timerTask.Filepath,
					m.timerTask.Task.RawLine,
				)
				if err != nil {
					return m, func() tea.Msg { return editorErrMsg{err: err} }
				}

				m.refresh()
				return m, func() tea.Msg {
					return successMsg{
						status: fmt.Sprintf("Logged +%dm (total #%s)", mins, total),
					}
				}

			case "esc", "q":
				m.timerActive = false
				return m, func() tea.Msg {
					return successMsg{status: "Timer cancelled"}
				}
			}
			return m, nil
		}

		switch msg.String() {
		case "t":
			if m.list.FilterState() == list.Filtering {
				break
			}
			selected, ok := m.list.SelectedItem().(vault.TaskItem)
			if !ok {
				break
			}
			m.timerActive = true
			m.timerTask = selected
			m.timerStart = time.Now()
			m.timerElapsed = 0
			return m, timerTickCmd()
		case "enter":
			if m.list.FilterState() == list.Filtering {
				break
			}
			selected := m.list.SelectedItem().(vault.TaskItem)

			c := exec.Command(m.cfg.Editor, selected.Filepath)
			c.Stdout = os.Stdout
			c.Stdin = os.Stdin
			c.Stderr = os.Stderr

			return m, tea.ExecProcess(c, func(err error) tea.Msg {
				if err != nil {
					return editorErrMsg{err: err}
				}
				return nil
			})
		case "r":
			if m.list.FilterState() == list.Filtering {
				break
			}
			return m, m.refresh()
		case "ctrl+a":
			m.isAll = !m.isAll
			return m, m.refresh()
		}

	case editorErrMsg:
		m.list.NewStatusMessage(
			m.styles.statusMessage.Render(
				fmt.Sprintf("failed opening editor: %v", msg.err),
			),
		)

	case successMsg:
		m.list.NewStatusMessage(
			m.styles.statusMessage.Render(
				msg.status,
			),
		)
	}

	m.list, cmd = m.list.Update(msg)
	return m, cmd
}

func (m *TaskListModel) refresh() tea.Cmd {
	tasks, err := m.loadFn(m.isAll)
	if err != nil {
		return func() tea.Msg {
			return editorErrMsg{err: err}
		}
	}
	var items []list.Item

	for _, t := range tasks {
		items = append(items, t)
	}

	m.list.ResetFilter()
	m.list.SetItems(items)

	return func() tea.Msg {
		return successMsg{status: "Tasks Refreshed"}
	}
}

func RenderList(cfg *vault.Config, loadFn func(all bool) ([]vault.TaskItem, error), isAll bool) error {
	tasks, err := loadFn(isAll)
	if err != nil {
		return err
	}

	var items []list.Item

	for _, t := range tasks {
		items = append(items, t)
	}

	d := getMentatDelegate()

	l := list.New(items, d, 0, 0)
	titleStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#f4ede8")).
		Background(lipgloss.Color("#eb6f92")).
		Padding(0, 2).
		Bold(true)

	l.Title = "Task Items"
	l.Styles.Title = titleStyle
	l.SetFilteringEnabled(true)
	l.SetShowFilter(true)

	l.AdditionalShortHelpKeys = func() []key.Binding {
		return []key.Binding{
			key.NewBinding(
				key.WithKeys("r"),
				key.WithHelp("r", "refresh"),
			),
			key.NewBinding(
				key.WithKeys("enter"),
				key.WithHelp("enter", "open"),
			),
			key.NewBinding(
				key.WithKeys("ctrl+a"),
				key.WithHelp("ctrl+a", "toggle all/daily"),
			),
			key.NewBinding(
				key.WithKeys("t"),
				key.WithHelp("t", "start timer"),
			),
		}
	}

	p := tea.NewProgram(
		TaskListModel{
			styles: newStyles(),
			list:   l,
			loadFn: loadFn,
			cfg:    cfg,
			isAll:  isAll,
		},
	)

	_, err = p.Run()
	return err
}

func getMentatDelegate() list.ItemDelegate {
	d := list.NewDefaultDelegate()

	d.Styles.SelectedTitle = d.Styles.SelectedTitle.
		Foreground(lipgloss.Color("#ebbcba")).
		BorderForeground(lipgloss.Color("#c4a7e7")).
		Bold(true)

	d.Styles.SelectedDesc = d.Styles.SelectedDesc.
		Foreground(lipgloss.Color("#908caa")).
		BorderForeground(lipgloss.Color("#c4a7e7"))

	d.Styles.NormalTitle = d.Styles.NormalTitle.
		Foreground(lipgloss.Color("#e0def4"))

	d.Styles.NormalDesc = d.Styles.NormalDesc.
		Foreground(lipgloss.Color("#6e6a86"))

	d.Styles.DimmedTitle = d.Styles.DimmedTitle.
		Foreground(lipgloss.Color("#6e6a86"))

	return d
}
