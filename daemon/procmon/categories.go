package procmon

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

type AppInfo struct {
	Name       string   `json:"name"`
	Exec       string   `json:"exec"`
	Icon       string   `json:"icon"`
	Categories []string `json:"categories"`
	Category   string   `json:"category"`
}

type CategoryDB struct {
	mu      sync.RWMutex
	byExec  map[string]*AppInfo // executable path/name -> app info
	allApps []*AppInfo
	scanned bool
}

func NewCategoryDB() *CategoryDB {
	return &CategoryDB{
		byExec: make(map[string]*AppInfo),
	}
}

func (c *CategoryDB) Scan() {
	c.mu.Lock()
	defer c.mu.Unlock()

	dirs := desktopFileDirs()
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".desktop") {
				continue
			}
			path := filepath.Join(dir, e.Name())
			app := parseDesktopFile(path)
			if app == nil {
				continue
			}
			c.allApps = append(c.allApps, app)
			if app.Exec != "" {
				base := filepath.Base(app.Exec)
				c.byExec[app.Exec] = app
				c.byExec[base] = app
			}
		}
	}
	c.scanned = true
}

func (c *CategoryDB) Lookup(execPath string) *AppInfo {
	c.mu.RLock()
	defer c.mu.RUnlock()

	if app, ok := c.byExec[execPath]; ok {
		return app
	}
	base := filepath.Base(execPath)
	if app, ok := c.byExec[base]; ok {
		return app
	}
	return nil
}

func (c *CategoryDB) LookupCategory(execPath string) string {
	app := c.Lookup(execPath)
	if app != nil {
		return app.Category
	}
	return ""
}

func (c *CategoryDB) AllApps() []*AppInfo {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := make([]*AppInfo, len(c.allApps))
	copy(out, c.allApps)
	return out
}

func (c *CategoryDB) Count() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return len(c.allApps)
}

func (c *CategoryDB) SetTestApps(apps []*AppInfo) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.allApps = apps
	c.byExec = make(map[string]*AppInfo)
	for _, a := range apps {
		if a.Exec != "" {
			c.byExec[a.Exec] = a
			c.byExec[filepath.Base(a.Exec)] = a
		}
	}
	c.scanned = true
}

func desktopFileDirs() []string {
	dirs := []string{
		"/usr/share/applications",
		"/usr/local/share/applications",
	}
	home := os.Getenv("HOME")
	if home != "" {
		dirs = append(dirs, filepath.Join(home, ".local/share/applications"))
	}

	xdgDirs := os.Getenv("XDG_DATA_DIRS")
	if xdgDirs != "" {
		for _, d := range strings.Split(xdgDirs, ":") {
			d = strings.TrimSpace(d)
			if d != "" {
				dirs = append(dirs, filepath.Join(d, "applications"))
			}
		}
	}

	return dirs
}

var categoryMap = map[string]string{
	"webbrowser":       "Browser",
	"network":          "Network",
	"email":            "Email",
	"chat":             "Chat",
	"instantmessaging": "Chat",
	"p2p":              "P2P",
	"filetransfer":     "File Transfer",
	"game":             "Game",
	"development":      "Development",
	"ide":              "Development",
	"texteditor":       "Editor",
	"office":           "Office",
	"wordprocessor":    "Office",
	"spreadsheet":      "Office",
	"presentation":     "Office",
	"graphics":         "Graphics",
	"audio":            "Media",
	"video":            "Media",
	"audioplayer":      "Media",
	"videoplayer":      "Media",
	"player":           "Media",
	"system":           "System",
	"monitor":          "System",
	"settings":         "Settings",
	"utility":          "Utility",
	"security":         "Security",
	"terminalemulator": "Terminal",
	"filemanager":      "File Manager",
	"packagemanager":   "Package Manager",
	"education":        "Education",
	"science":          "Science",
	"math":             "Science",
	"finance":          "Finance",
}

func parseDesktopFile(path string) *AppInfo {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()

	app := &AppInfo{}
	inDesktopEntry := false
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || line[0] == '#' {
			continue
		}
		if line[0] == '[' {
			inDesktopEntry = line == "[Desktop Entry]"
			continue
		}
		if !inDesktopEntry {
			continue
		}

		idx := strings.Index(line, "=")
		if idx < 0 {
			continue
		}
		key := strings.TrimSpace(line[:idx])
		val := strings.TrimSpace(line[idx+1:])

		switch key {
		case "Name":
			if app.Name == "" {
				app.Name = val
			}
		case "Exec":
			exec := val
			// Strip %u %f etc arguments
			if i := strings.Index(exec, " %"); i > 0 {
				exec = exec[:i]
			}
			app.Exec = strings.TrimSpace(exec)
		case "Icon":
			app.Icon = val
		case "Categories":
			cats := strings.Split(val, ";")
			for _, c := range cats {
				c = strings.TrimSpace(c)
				if c != "" {
					app.Categories = append(app.Categories, c)
				}
			}
		case "NoDisplay":
			if val == "true" {
				return nil
			}
		case "Type":
			if val != "Application" {
				return nil
			}
		}
	}

	if app.Name == "" && app.Exec == "" {
		return nil
	}

	app.Category = classifyApp(app.Categories)
	return app
}

func classifyApp(categories []string) string {
	for _, c := range categories {
		lower := strings.ToLower(c)
		if mapped, ok := categoryMap[lower]; ok {
			return mapped
		}
	}
	if len(categories) > 0 {
		return categories[0]
	}
	return "Other"
}
