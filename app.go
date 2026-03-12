package main

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type focusArea int

const (
	focusManagers focusArea = iota
	focusPackages
	focusSearch
)

type sortMode int

const (
	sortBySize sortMode = iota
	sortByName
)

type modelOptions struct {
	watch     bool
	noRefresh bool
	interval  time.Duration
}

type snapshotLoadedMsg struct {
	snapshot Snapshot
}

type refreshFailedMsg struct {
	err error
}

type refreshTickMsg time.Time

type model struct {
	baseDir string

	width  int
	height int

	snapshot  *Snapshot
	focus     focusArea
	sortMode  sortMode
	loading   bool
	watch     bool
	noRefresh bool
	interval  time.Duration

	managerIndex int
	packageIndex int

	filterInput textinput.Model
	spinner     spinner.Model

	status string
	err    string
}

func newModel(baseDir string, snapshot *Snapshot, options modelOptions) model {
	filterInput := textinput.New()
	filterInput.Prompt = "Filter> "
	filterInput.Placeholder = "name, version, path, note"
	filterInput.CharLimit = 120

	spin := spinner.New()
	spin.Spinner = spinner.MiniDot
	spin.Style = lipgloss.NewStyle().Foreground(lipgloss.Color("69"))

	status := "Press r to refresh"
	if snapshot != nil {
		status = fmt.Sprintf("Loaded snapshot from %s", snapshot.Meta.GeneratedAt)
	}
	if !options.noRefresh {
		status = "Refreshing inventory..."
	}

	return model{
		baseDir:     baseDir,
		snapshot:    snapshot,
		focus:       focusManagers,
		sortMode:    sortBySize,
		loading:     !options.noRefresh,
		watch:       options.watch,
		noRefresh:   options.noRefresh,
		interval:    options.interval,
		filterInput: filterInput,
		spinner:     spin,
		status:      status,
	}
}

func (m model) Init() tea.Cmd {
	cmds := []tea.Cmd{}

	if m.loading {
		cmds = append(cmds, m.spinner.Tick, refreshSnapshotCmd(m.baseDir))
	}

	if m.watch {
		cmds = append(cmds, scheduleRefreshCmd(m.interval))
	}

	return tea.Batch(cmds...)
}

func refreshSnapshotCmd(baseDir string) tea.Cmd {
	return func() tea.Msg {
		cmd := exec.Command(filepath.Join(baseDir, "collect.sh"), "--quiet")
		cmd.Dir = baseDir

		if output, err := cmd.CombinedOutput(); err != nil {
			message := strings.TrimSpace(string(output))
			if message == "" {
				message = err.Error()
			}
			return refreshFailedMsg{err: fmt.Errorf("collector failed: %s", message)}
		}

		snapshot, err := loadSnapshot(baseDir)
		if err != nil {
			return refreshFailedMsg{err: err}
		}

		return snapshotLoadedMsg{snapshot: snapshot}
	}
}

func scheduleRefreshCmd(interval time.Duration) tea.Cmd {
	return tea.Tick(interval, func(t time.Time) tea.Msg {
		return refreshTickMsg(t)
	})
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.filterInput.Width = max(16, msg.Width/3)
		return m, nil

	case spinner.TickMsg:
		if !m.loading {
			return m, nil
		}

		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd

	case snapshotLoadedMsg:
		m.applySnapshot(msg.snapshot)
		m.loading = false
		m.err = ""
		m.status = fmt.Sprintf("Refreshed %s", msg.snapshot.Meta.GeneratedAt)

		if m.watch {
			return m, scheduleRefreshCmd(m.interval)
		}

		return m, nil

	case refreshFailedMsg:
		m.loading = false
		m.err = msg.err.Error()
		m.status = "Refresh failed"

		if m.watch {
			return m, scheduleRefreshCmd(m.interval)
		}

		return m, nil

	case refreshTickMsg:
		if !m.watch || m.loading {
			return m, nil
		}

		m.loading = true
		m.status = "Auto-refreshing inventory..."
		return m, tea.Batch(m.spinner.Tick, refreshSnapshotCmd(m.baseDir))

	case tea.KeyMsg:
		if m.focus == focusSearch {
			switch msg.String() {
			case "esc":
				m.focus = focusPackages
				m.filterInput.Blur()
				return m, nil
			case "enter":
				m.focus = focusPackages
				m.filterInput.Blur()
				m.packageIndex = 0
				return m, nil
			}

			var cmd tea.Cmd
			m.filterInput, cmd = m.filterInput.Update(msg)
			m.packageIndex = 0
			return m, cmd
		}

		switch msg.String() {
		case "ctrl+c", "q":
			return m, tea.Quit

		case "tab":
			if m.focus == focusManagers {
				m.focus = focusPackages
			} else {
				m.focus = focusManagers
			}
			return m, nil

		case "shift+tab":
			if m.focus == focusPackages {
				m.focus = focusManagers
			} else {
				m.focus = focusPackages
			}
			return m, nil

		case "/":
			m.focus = focusSearch
			m.filterInput.Focus()
			return m, nil

		case "r":
			if m.loading {
				return m, nil
			}
			m.loading = true
			m.err = ""
			m.status = "Refreshing inventory..."
			return m, tea.Batch(m.spinner.Tick, refreshSnapshotCmd(m.baseDir))

		case "w":
			m.watch = !m.watch
			if m.watch {
				m.status = fmt.Sprintf("Watch enabled (%s)", m.interval.Round(time.Second))
				return m, scheduleRefreshCmd(m.interval)
			}
			m.status = "Watch disabled"
			return m, nil

		case "s":
			if m.sortMode == sortBySize {
				m.sortMode = sortByName
				m.status = "Sorting packages by name"
			} else {
				m.sortMode = sortBySize
				m.status = "Sorting packages by size"
			}
			m.packageIndex = 0
			return m, nil

		case "left", "h":
			m.focus = focusManagers
			return m, nil

		case "right", "l", "enter":
			m.focus = focusPackages
			return m, nil

		case "up", "k":
			if m.focus == focusManagers {
				m.managerIndex--
				m.managerIndex = clamp(m.managerIndex, 0, max(0, len(m.managerList())-1))
				m.packageIndex = 0
			} else {
				m.packageIndex--
				m.packageIndex = clamp(m.packageIndex, 0, max(0, len(m.filteredPackages())-1))
			}
			return m, nil

		case "down", "j":
			if m.focus == focusManagers {
				m.managerIndex++
				m.managerIndex = clamp(m.managerIndex, 0, max(0, len(m.managerList())-1))
				m.packageIndex = 0
			} else {
				m.packageIndex++
				m.packageIndex = clamp(m.packageIndex, 0, max(0, len(m.filteredPackages())-1))
			}
			return m, nil

		case "home", "g":
			if m.focus == focusManagers {
				m.managerIndex = 0
				m.packageIndex = 0
			} else {
				m.packageIndex = 0
			}
			return m, nil

		case "end", "G":
			if m.focus == focusManagers {
				m.managerIndex = max(0, len(m.managerList())-1)
				m.packageIndex = 0
			} else {
				m.packageIndex = max(0, len(m.filteredPackages())-1)
			}
			return m, nil
		}
	}

	return m, nil
}

func (m *model) applySnapshot(snapshot Snapshot) {
	selectedManagerID := ""
	selectedPackageName := ""

	if currentManager := m.currentManager(); currentManager != nil {
		selectedManagerID = currentManager.Manager
	}

	if currentPackage := m.currentPackage(); currentPackage != nil {
		selectedPackageName = currentPackage.Name
	}

	m.snapshot = &snapshot
	managers := m.managerList()

	if len(managers) == 0 {
		m.managerIndex = 0
		m.packageIndex = 0
		return
	}

	m.managerIndex = 0
	if selectedManagerID != "" {
		for index, manager := range managers {
			if manager.Manager == selectedManagerID {
				m.managerIndex = index
				break
			}
		}
	}

	packages := m.filteredPackages()
	m.packageIndex = 0
	if selectedPackageName != "" {
		for index, pkg := range packages {
			if pkg.Name == selectedPackageName {
				m.packageIndex = index
				break
			}
		}
	}
}

func (m model) managerList() []ManagerSummary {
	if m.snapshot == nil {
		return nil
	}
	return m.snapshot.Managers
}

func (m model) currentManager() *ManagerSummary {
	managers := m.managerList()
	if len(managers) == 0 {
		return nil
	}

	index := clamp(m.managerIndex, 0, len(managers)-1)
	return &managers[index]
}

func (m model) filteredPackages() []PackageEntry {
	if m.snapshot == nil {
		return nil
	}

	manager := m.currentManager()
	if manager == nil {
		return nil
	}

	query := strings.TrimSpace(strings.ToLower(m.filterInput.Value()))
	filtered := make([]PackageEntry, 0, manager.PackageCount)

	for _, pkg := range m.snapshot.Packages {
		if pkg.Manager != manager.Manager {
			continue
		}

		if query != "" {
			haystack := strings.ToLower(strings.Join([]string{
				pkg.Name,
				pkg.Version,
				pkg.Kind,
				pkg.Path,
				pkg.Notes,
			}, " "))
			if !strings.Contains(haystack, query) {
				continue
			}
		}

		filtered = append(filtered, pkg)
	}

	sort.Slice(filtered, func(i, j int) bool {
		if m.sortMode == sortByName {
			if filtered[i].Name == filtered[j].Name {
				return filtered[i].SizeKB > filtered[j].SizeKB
			}
			return filtered[i].Name < filtered[j].Name
		}

		if filtered[i].SizeKB == filtered[j].SizeKB {
			return filtered[i].Name < filtered[j].Name
		}
		return filtered[i].SizeKB > filtered[j].SizeKB
	})

	return filtered
}

func (m model) currentPackage() *PackageEntry {
	packages := m.filteredPackages()
	if len(packages) == 0 {
		return nil
	}

	index := clamp(m.packageIndex, 0, len(packages)-1)
	return &packages[index]
}

func (m model) View() string {
	if m.width == 0 || m.height == 0 {
		return "Loading package-footprint..."
	}

	if m.width < 80 || m.height < 24 {
		return "Terminal too small for package-footprint. Resize to at least 80x24."
	}

	docStyle := lipgloss.NewStyle().
		Padding(1, 2)

	contentWidth := m.width - docStyle.GetHorizontalFrameSize()
	contentHeight := m.height - docStyle.GetVerticalFrameSize()

	header := m.renderHeader(contentWidth)
	if m.height < 30 {
		header = m.renderCompactHeader(contentWidth)
	}
	footer := m.renderFooter(contentWidth)
	bodyHeight := max(8, contentHeight-lipgloss.Height(header)-lipgloss.Height(footer)-1)
	body := m.renderBody(contentWidth, bodyHeight)

	return docStyle.Render(lipgloss.JoinVertical(lipgloss.Left, header, body, footer))
}

func (m model) renderHeader(width int) string {
	titleStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("69"))
	labelStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("245"))
	valueStyle := lipgloss.NewStyle().Bold(true)
	cardStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("240")).
		Padding(0, 1)

	snapshotCard := []string{
		titleStyle.Render("package-footprint"),
		labelStyle.Render("Global package inventory by manager"),
	}

	if m.snapshot != nil {
		totalPackages := 0
		totalInstall := int64(0)
		totalCache := int64(0)

		for _, manager := range m.snapshot.Managers {
			totalPackages += manager.PackageCount
			totalInstall += manager.InstallKB
			totalCache += manager.CacheKB
		}

		snapshotCard = append(snapshotCard,
			"",
			fmt.Sprintf("%s %s", labelStyle.Render("Host:"), valueStyle.Render(m.snapshot.Meta.Host)),
			fmt.Sprintf("%s %s", labelStyle.Render("Generated:"), valueStyle.Render(m.snapshot.Meta.GeneratedAt)),
			fmt.Sprintf("%s %d", labelStyle.Render("Managers:"), len(m.snapshot.Managers)),
			fmt.Sprintf("%s %d", labelStyle.Render("Packages:"), totalPackages),
			fmt.Sprintf("%s %s", labelStyle.Render("Installed:"), humanKB(totalInstall)),
			fmt.Sprintf("%s %s", labelStyle.Render("Cache:"), humanKB(totalCache)),
		)
	} else {
		snapshotCard = append(snapshotCard, "", labelStyle.Render("No snapshot loaded yet"))
	}

	statusPrefix := "Idle"
	if m.loading {
		statusPrefix = m.spinner.View() + " Refreshing"
	} else if m.err != "" {
		statusPrefix = "Error"
	}

	gap := 2
	leftWidth := max(36, width*2/3-gap)
	rightWidth := max(26, width-leftWidth-gap)
	statusWidth := max(18, rightWidth-cardStyle.GetHorizontalFrameSize()-11)

	statusBody := []string{
		titleStyle.Copy().Foreground(lipgloss.Color("81")).Render("Session"),
		"",
		fmt.Sprintf("%s %s", labelStyle.Render("Status:"), valueStyle.Render(statusPrefix)),
		fmt.Sprintf("%s %s", labelStyle.Render("Message:"), truncateText(m.status, statusWidth)),
		fmt.Sprintf("%s %s", labelStyle.Render("Focus:"), valueStyle.Render(m.focusLabel())),
		fmt.Sprintf("%s %s", labelStyle.Render("Sort:"), valueStyle.Render(m.sortLabel())),
		fmt.Sprintf("%s %t", labelStyle.Render("Watch:"), m.watch),
	}

	if m.err != "" {
		statusBody = append(statusBody, fmt.Sprintf("%s %s", labelStyle.Render("Last error:"), truncateText(m.err, statusWidth)))
	}

	leftCard := cardStyle.Copy().Width(leftWidth).Render(strings.Join(snapshotCard, "\n"))
	rightCard := cardStyle.Copy().Width(rightWidth).Render(strings.Join(statusBody, "\n"))

	return lipgloss.JoinHorizontal(lipgloss.Top, leftCard, strings.Repeat(" ", gap), rightCard)
}

func (m model) renderCompactHeader(width int) string {
	boxStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("240")).
		Padding(0, 1).
		Width(width)
	titleStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("69"))
	labelStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("245"))

	managerLabel := "none"
	managerItems := 0
	if manager := m.currentManager(); manager != nil {
		managerLabel = fmt.Sprintf("%s/%s", manager.Manager, manager.DisplayName)
		managerItems = manager.PackageCount
	}

	topLine := fmt.Sprintf(
		"%s  %s  %s  %s  %s",
		titleStyle.Render("package-footprint"),
		labelStyle.Render(fallback(m.snapshotHost(), "no host")),
		labelStyle.Render(fallback(m.snapshotGenerated(), "no snapshot")),
		labelStyle.Render("sort:"+m.sortLabel()),
		labelStyle.Render("watch:"+fmt.Sprintf("%t", m.watch)),
	)
	bottomLine := fmt.Sprintf(
		"%s  %s  %s",
		labelStyle.Render("manager:"+managerLabel),
		labelStyle.Render(fmt.Sprintf("items:%d", managerItems)),
		labelStyle.Render("status:"+truncateText(m.status, max(18, width/3))),
	)

	return boxStyle.Render(strings.Join([]string{
		truncateText(topLine, width-boxStyle.GetHorizontalFrameSize()),
		truncateText(bottomLine, width-boxStyle.GetHorizontalFrameSize()),
	}, "\n"))
}

func (m model) renderBody(width, height int) string {
	paneStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("240"))
	focusedPaneStyle := paneStyle.Copy().BorderForeground(lipgloss.Color("69"))

	if width < 72 {
		managerHeight := max(5, height/4)
		detailsHeight := max(5, height/4)
		packagesHeight := height - managerHeight - detailsHeight - 2
		if packagesHeight < 4 {
			packagesHeight = 4
		}
		for managerHeight+detailsHeight+packagesHeight+2 > height && managerHeight > 5 {
			managerHeight--
		}
		for managerHeight+detailsHeight+packagesHeight+2 > height && detailsHeight > 5 {
			detailsHeight--
		}
		if managerHeight+detailsHeight+packagesHeight+2 > height {
			packagesHeight = max(4, height-managerHeight-detailsHeight-2)
		}

		managerPane := paneStyle
		if m.focus == focusManagers {
			managerPane = focusedPaneStyle
		}

		packagePane := paneStyle
		if m.focus == focusPackages || m.focus == focusSearch {
			packagePane = focusedPaneStyle
		}

		top := managerPane.Width(width).Height(managerHeight).Render(m.renderManagers(width-managerPane.GetHorizontalFrameSize(), managerHeight-managerPane.GetVerticalFrameSize()))
		middle := packagePane.Width(width).Height(packagesHeight).Render(m.renderPackages(width-packagePane.GetHorizontalFrameSize(), packagesHeight-packagePane.GetVerticalFrameSize()))
		bottom := paneStyle.Width(width).Height(detailsHeight).Render(m.renderDetails(width-paneStyle.GetHorizontalFrameSize(), detailsHeight-paneStyle.GetVerticalFrameSize()))

		return lipgloss.JoinVertical(lipgloss.Left, top, middle, bottom)
	}

	gap := 2
	leftWidth := clamp(width/3, 30, 42)
	rightWidth := width - leftWidth - gap
	detailsHeight := clamp(height/3, 5, 10)
	packagesHeight := height - detailsHeight - 1
	if packagesHeight < 6 {
		packagesHeight = 6
		detailsHeight = max(4, height-packagesHeight-1)
	}

	managerPane := paneStyle
	if m.focus == focusManagers {
		managerPane = focusedPaneStyle
	}

	packagePane := paneStyle
	if m.focus == focusPackages || m.focus == focusSearch {
		packagePane = focusedPaneStyle
	}

	left := managerPane.Width(leftWidth).Height(height).Render(m.renderManagers(leftWidth-managerPane.GetHorizontalFrameSize(), height-managerPane.GetVerticalFrameSize()))
	packages := packagePane.Width(rightWidth).Height(packagesHeight).Render(m.renderPackages(rightWidth-packagePane.GetHorizontalFrameSize(), packagesHeight-packagePane.GetVerticalFrameSize()))
	details := paneStyle.Width(rightWidth).Height(detailsHeight).Render(m.renderDetails(rightWidth-paneStyle.GetHorizontalFrameSize(), detailsHeight-paneStyle.GetVerticalFrameSize()))
	right := lipgloss.JoinVertical(lipgloss.Left, packages, details)

	return lipgloss.JoinHorizontal(lipgloss.Top, left, strings.Repeat(" ", gap), right)
}

func (m model) renderManagers(width, height int) string {
	labelStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("245"))
	headerStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("69"))
	selectedStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("230")).
		Background(lipgloss.Color("69")).
		Bold(true)
	secondarySelected := lipgloss.NewStyle().
		Foreground(lipgloss.Color("230")).
		Background(lipgloss.Color("69"))

	lines := []string{
		headerStyle.Render("Managers"),
		labelStyle.Render("Package manager categories"),
		"",
	}

	managers := m.managerList()
	if len(managers) == 0 {
		lines = append(lines, labelStyle.Render("No manager data yet. Press r to refresh."))
		return padHeight(lines, height)
	}

	nameWidth := max(8, width-20)
	for index, manager := range managers {
		managerID := truncateText(manager.Manager, 8)
		name := truncateText(manager.DisplayName, nameWidth)
		size := humanKB(manager.InstallKB)
		row := fmt.Sprintf("%-8s %-*s %4d %9s", managerID, nameWidth, name, manager.PackageCount, size)
		note := truncateText(manager.Notes, width)

		if index == clamp(m.managerIndex, 0, len(managers)-1) {
			lines = append(lines, selectedStyle.Render(truncateText(row, width)))
			lines = append(lines, secondarySelected.Render(truncateText(note, width)))
		} else {
			lines = append(lines, truncateText(row, width))
			lines = append(lines, labelStyle.Render(truncateText(note, width)))
		}
		lines = append(lines, "")
	}

	return padHeight(lines, height)
}

func (m model) renderPackages(width, height int) string {
	labelStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("245"))
	headerStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("81"))
	selectedStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("230")).
		Background(lipgloss.Color("63"))

	lines := []string{}
	manager := m.currentManager()
	if manager == nil {
		lines = append(lines,
			headerStyle.Render("Packages"),
			"",
			labelStyle.Render("No package manager selected."),
		)
		return padHeight(lines, height)
	}

	filterView := m.filterInput.View()
	if m.focus != focusSearch && m.filterInput.Value() == "" {
		filterView = "Filter> all packages"
	}

	lines = append(lines,
		headerStyle.Render(fmt.Sprintf("Packages: %s [%s]", manager.DisplayName, manager.Manager)),
		fmt.Sprintf("%s  %s", labelStyle.Render("Sort:"), m.sortLabel()),
		fmt.Sprintf("%s  %s", labelStyle.Render("Query:"), filterView),
		"",
	)

	packages := m.filteredPackages()
	if len(packages) == 0 {
		lines = append(lines, labelStyle.Render("No packages match this manager/filter."))
		return padHeight(lines, height)
	}

	m.packageIndex = clamp(m.packageIndex, 0, len(packages)-1)

	kindWidth := 10
	versionWidth := 16
	sizeWidth := 10
	nameWidth := max(12, width-kindWidth-versionWidth-sizeWidth-6)

	headerRow := fmt.Sprintf("%-10s %-*s %-16s %10s", "TYPE", nameWidth, "PACKAGE", "VERSION", "SIZE")
	lines = append(lines, headerStyle.Render(truncateText(headerRow, width)))

	availableRows := max(1, height-len(lines))
	start, end := sliceWindow(len(packages), m.packageIndex, availableRows)

	for index := start; index < end; index++ {
		pkg := packages[index]
		row := fmt.Sprintf(
			"%-10s %-*s %-16s %10s",
			truncateText(pkg.Kind, 10),
			nameWidth,
			truncateText(pkg.Name, nameWidth),
			truncateText(pkg.Version, 16),
			humanKB(pkg.SizeKB),
		)

		if index == m.packageIndex {
			lines = append(lines, selectedStyle.Render(truncateText(row, width)))
		} else {
			lines = append(lines, truncateText(row, width))
		}
	}

	if end < len(packages) {
		lines = append(lines, labelStyle.Render(fmt.Sprintf("... %d more packages", len(packages)-end)))
	}

	return padHeight(lines, height)
}

func (m model) renderDetails(width, height int) string {
	titleStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("212"))
	labelStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("245"))

	lines := []string{titleStyle.Render("Details")}
	manager := m.currentManager()
	pkg := m.currentPackage()

	if manager == nil {
		lines = append(lines, "", labelStyle.Render("No manager details available."))
		return padHeight(lines, height)
	}

	lines = append(lines,
		"",
		fmt.Sprintf("%s %s (%s)", labelStyle.Render("Manager:"), manager.DisplayName, manager.Manager),
		fmt.Sprintf("%s %d  %s %s  %s %s", labelStyle.Render("Items:"), manager.PackageCount, labelStyle.Render("Installed:"), humanKB(manager.InstallKB), labelStyle.Render("Cache:"), humanKB(manager.CacheKB)),
	)

	for _, root := range splitRoots(manager.InstallRoots) {
		lines = append(lines, fmt.Sprintf("%s %s", labelStyle.Render("Install root:"), root))
	}
	for _, root := range splitRoots(manager.CacheRoots) {
		lines = append(lines, fmt.Sprintf("%s %s", labelStyle.Render("Cache root:"), root))
	}
	for _, root := range splitRoots(manager.BinRoots) {
		lines = append(lines, fmt.Sprintf("%s %s", labelStyle.Render("Bin root:"), root))
	}
	if manager.Notes != "" {
		lines = append(lines, fmt.Sprintf("%s %s", labelStyle.Render("Manager note:"), manager.Notes))
	}

	if pkg != nil {
		lines = append(lines,
			"",
			fmt.Sprintf("%s %s  %s %s  %s %s", labelStyle.Render("Package:"), pkg.Name, labelStyle.Render("Type:"), pkg.Kind, labelStyle.Render("Size:"), humanKB(pkg.SizeKB)),
			fmt.Sprintf("%s %s", labelStyle.Render("Version:"), fallback(pkg.Version, "-")),
			fmt.Sprintf("%s %s", labelStyle.Render("Path:"), pkg.Path),
		)
		if pkg.Notes != "" {
			lines = append(lines, fmt.Sprintf("%s %s", labelStyle.Render("Package note:"), pkg.Notes))
		}
	}

	return fitWrapped(lines, width, height)
}

func (m model) renderFooter(width int) string {
	labelStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("245"))
	helpStyle := lipgloss.NewStyle().
		Border(lipgloss.NormalBorder()).
		BorderForeground(lipgloss.Color("240")).
		Padding(0, 1).
		Width(width)

	help := strings.Join([]string{
		"tab switch pane",
		"j/k or arrows move",
		"/ filter",
		"s sort",
		"r refresh",
		"w watch",
		"q quit",
	}, "  •  ")

	status := truncateText(m.status, width)
	if m.err != "" {
		status = truncateText("error: "+m.err, width)
	}

	return helpStyle.Render(strings.Join([]string{
		labelStyle.Render(help),
		labelStyle.Render(status),
	}, "\n"))
}

func (m model) focusLabel() string {
	switch m.focus {
	case focusManagers:
		return "managers"
	case focusPackages:
		return "packages"
	case focusSearch:
		return "filter"
	default:
		return "unknown"
	}
}

func (m model) sortLabel() string {
	if m.sortMode == sortByName {
		return "name"
	}
	return "size"
}

func (m model) snapshotHost() string {
	if m.snapshot == nil {
		return ""
	}
	return m.snapshot.Meta.Host
}

func (m model) snapshotGenerated() string {
	if m.snapshot == nil {
		return ""
	}
	return m.snapshot.Meta.GeneratedAt
}

func sliceWindow(total, selected, visible int) (int, int) {
	if total <= 0 || visible <= 0 {
		return 0, 0
	}

	selected = clamp(selected, 0, total-1)
	if total <= visible {
		return 0, total
	}

	start := selected - visible/2
	start = clamp(start, 0, total-visible)
	return start, start + visible
}

func fitWrapped(lines []string, width, height int) string {
	expanded := make([]string, 0, len(lines))
	for _, line := range lines {
		wrapped := wrapExact(line, max(1, width))
		if len(wrapped) == 0 {
			expanded = append(expanded, "")
			continue
		}
		expanded = append(expanded, wrapped...)
	}

	return padHeight(expanded, height)
}

func padHeight(lines []string, height int) string {
	if len(lines) > height {
		lines = lines[:max(0, height-1)]
		lines = append(lines, truncateText("...", 3))
	}

	for len(lines) < height {
		lines = append(lines, "")
	}

	return strings.Join(lines, "\n")
}

func fallback(value, defaultValue string) string {
	if value == "" {
		return defaultValue
	}
	return value
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
