package procmon

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestClassifyApp(t *testing.T) {
	tests := []struct {
		name string
		cats []string
		want string
	}{
		{"first category wins", []string{"Network", "WebBrowser"}, "Network"},
		{"browser standalone", []string{"WebBrowser"}, "Browser"},
		{"development IDE", []string{"Development", "IDE"}, "Development"},
		{"media categories", []string{"Audio", "Video", "Player"}, "Media"},
		{"case insensitive", []string{"WEBBROWSER"}, "Browser"},
		{"mixed case", []string{"webBrowser"}, "Browser"},
		{"unknown falls through", []string{"UnknownCategory"}, "UnknownCategory"},
		{"nil returns Other", nil, "Other"},
		{"empty returns Other", []string{}, "Other"},
		{"chat category", []string{"InstantMessaging"}, "Chat"},
		{"p2p category", []string{"P2P"}, "P2P"},
		{"file transfer", []string{"FileTransfer"}, "File Transfer"},
		{"game", []string{"Game"}, "Game"},
		{"office word processor", []string{"WordProcessor"}, "Office"},
		{"spreadsheet", []string{"Spreadsheet"}, "Office"},
		{"terminal", []string{"TerminalEmulator"}, "Terminal"},
		{"file manager", []string{"FileManager"}, "File Manager"},
		{"security", []string{"Security"}, "Security"},
		{"science math", []string{"Math"}, "Science"},
		{"finance", []string{"Finance"}, "Finance"},
		{"education", []string{"Education"}, "Education"},
		{"package manager", []string{"PackageManager"}, "Package Manager"},
		{"unknown first then known", []string{"Foo", "WebBrowser"}, "Browser"},
		{"email", []string{"Email"}, "Email"},
		{"settings", []string{"Settings"}, "Settings"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := classifyApp(tt.cats)
			if got != tt.want {
				t.Errorf("classifyApp(%v) = %q, want %q", tt.cats, got, tt.want)
			}
		})
	}
}

func TestParseDesktopFile(t *testing.T) {
	dir := t.TempDir()
	content := `[Desktop Entry]
Type=Application
Name=Test Browser
Exec=/usr/bin/test-browser %u
Icon=test-browser
Categories=Network;WebBrowser;
`
	path := filepath.Join(dir, "test.desktop")
	os.WriteFile(path, []byte(content), 0644)

	app := parseDesktopFile(path)
	if app == nil {
		t.Fatal("expected app, got nil")
	}
	if app.Name != "Test Browser" {
		t.Errorf("name = %q, want %q", app.Name, "Test Browser")
	}
	if app.Exec != "/usr/bin/test-browser" {
		t.Errorf("exec = %q, want %q", app.Exec, "/usr/bin/test-browser")
	}
	if app.Icon != "test-browser" {
		t.Errorf("icon = %q, want %q", app.Icon, "test-browser")
	}
	if app.Category != "Network" {
		t.Errorf("category = %q, want %q", app.Category, "Network")
	}
	if len(app.Categories) != 2 {
		t.Errorf("categories count = %d, want 2", len(app.Categories))
	}
}

func TestParseDesktopFileExecArgStripping(t *testing.T) {
	tests := []struct {
		name     string
		exec     string
		wantExec string
	}{
		{"strip %u", "/usr/bin/app %u", "/usr/bin/app"},
		{"strip %f", "/usr/bin/app %f", "/usr/bin/app"},
		{"strip %U", "/usr/bin/app %U", "/usr/bin/app"},
		{"strip %F with extra args", "/usr/bin/app --flag %F", "/usr/bin/app --flag"},
		{"no args", "/usr/bin/app", "/usr/bin/app"},
		{"bare name", "myapp", "myapp"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			content := "[Desktop Entry]\nType=Application\nName=App\nExec=" + tt.exec + "\n"
			path := filepath.Join(dir, "test.desktop")
			os.WriteFile(path, []byte(content), 0644)

			app := parseDesktopFile(path)
			if app == nil {
				t.Fatal("expected app, got nil")
			}
			if app.Exec != tt.wantExec {
				t.Errorf("exec = %q, want %q", app.Exec, tt.wantExec)
			}
		})
	}
}

func TestParseDesktopFileNoDisplay(t *testing.T) {
	dir := t.TempDir()
	content := `[Desktop Entry]
Type=Application
Name=Hidden App
NoDisplay=true
Exec=/usr/bin/hidden
`
	path := filepath.Join(dir, "hidden.desktop")
	os.WriteFile(path, []byte(content), 0644)

	app := parseDesktopFile(path)
	if app != nil {
		t.Error("expected nil for NoDisplay=true")
	}
}

func TestParseDesktopFileNonApplication(t *testing.T) {
	dir := t.TempDir()
	content := `[Desktop Entry]
Type=Link
Name=Some Link
URL=https://example.com
`
	path := filepath.Join(dir, "link.desktop")
	os.WriteFile(path, []byte(content), 0644)

	app := parseDesktopFile(path)
	if app != nil {
		t.Error("expected nil for Type=Link")
	}
}

func TestParseDesktopFileMultipleSections(t *testing.T) {
	dir := t.TempDir()
	content := `[Desktop Entry]
Type=Application
Name=Real Name
Exec=/usr/bin/real
Categories=Network;

[Desktop Action NewWindow]
Name=New Window
Exec=/usr/bin/real --new-window
`
	path := filepath.Join(dir, "multi.desktop")
	os.WriteFile(path, []byte(content), 0644)

	app := parseDesktopFile(path)
	if app == nil {
		t.Fatal("expected app, got nil")
	}
	if app.Name != "Real Name" {
		t.Errorf("name = %q, want %q (should use [Desktop Entry] section only)", app.Name, "Real Name")
	}
	if app.Exec != "/usr/bin/real" {
		t.Errorf("exec = %q, want %q (should use [Desktop Entry] section only)", app.Exec, "/usr/bin/real")
	}
}

func TestParseDesktopFileEmptyFields(t *testing.T) {
	dir := t.TempDir()
	content := `[Desktop Entry]
Type=Application
Name=
Exec=
`
	path := filepath.Join(dir, "empty.desktop")
	os.WriteFile(path, []byte(content), 0644)

	app := parseDesktopFile(path)
	if app != nil {
		t.Error("expected nil for empty Name and Exec")
	}
}

func TestParseDesktopFileComments(t *testing.T) {
	dir := t.TempDir()
	content := `# This is a comment
[Desktop Entry]
Type=Application
# Another comment
Name=Commented App
Exec=/usr/bin/commented
Categories=Utility;
`
	path := filepath.Join(dir, "commented.desktop")
	os.WriteFile(path, []byte(content), 0644)

	app := parseDesktopFile(path)
	if app == nil {
		t.Fatal("expected app, got nil")
	}
	if app.Name != "Commented App" {
		t.Errorf("name = %q", app.Name)
	}
}

func TestParseDesktopFileMissingFile(t *testing.T) {
	app := parseDesktopFile("/nonexistent/path/app.desktop")
	if app != nil {
		t.Error("expected nil for missing file")
	}
}

func TestCategoryDBLookup(t *testing.T) {
	db := NewCategoryDB()
	db.mu.Lock()
	db.byExec["/usr/bin/firefox"] = &AppInfo{
		Name:     "Firefox",
		Exec:     "/usr/bin/firefox",
		Category: "Browser",
	}
	db.byExec["firefox"] = db.byExec["/usr/bin/firefox"]
	db.mu.Unlock()

	t.Run("full path match", func(t *testing.T) {
		app := db.Lookup("/usr/bin/firefox")
		if app == nil || app.Category != "Browser" {
			t.Errorf("full path: got %v", app)
		}
	})

	t.Run("basename fallback", func(t *testing.T) {
		app := db.Lookup("/snap/bin/firefox")
		if app == nil || app.Category != "Browser" {
			t.Errorf("basename fallback: got %v", app)
		}
	})

	t.Run("unknown returns nil", func(t *testing.T) {
		app := db.Lookup("/usr/bin/unknown")
		if app != nil {
			t.Errorf("unknown: got %v, want nil", app)
		}
	})

	t.Run("LookupCategory helper", func(t *testing.T) {
		if cat := db.LookupCategory("/usr/bin/firefox"); cat != "Browser" {
			t.Errorf("LookupCategory = %q, want %q", cat, "Browser")
		}
	})

	t.Run("LookupCategory unknown", func(t *testing.T) {
		if cat := db.LookupCategory("/usr/bin/unknown"); cat != "" {
			t.Errorf("LookupCategory unknown = %q, want empty", cat)
		}
	})
}

func TestCategoryDBScanFromTempDir(t *testing.T) {
	dir := t.TempDir()
	appsDir := filepath.Join(dir, "applications")
	os.MkdirAll(appsDir, 0755)

	apps := []struct {
		filename string
		content  string
	}{
		{"firefox.desktop", `[Desktop Entry]
Type=Application
Name=Firefox
Exec=/usr/bin/firefox
Icon=firefox
Categories=Network;WebBrowser;
`},
		{"code.desktop", `[Desktop Entry]
Type=Application
Name=Visual Studio Code
Exec=/usr/bin/code
Icon=code
Categories=Development;IDE;TextEditor;
`},
		{"vlc.desktop", `[Desktop Entry]
Type=Application
Name=VLC
Exec=/usr/bin/vlc
Icon=vlc
Categories=Audio;Video;Player;
`},
		{"hidden.desktop", `[Desktop Entry]
Type=Application
Name=Hidden
NoDisplay=true
Exec=/usr/bin/hidden
`},
		{"notdesktop.txt", "just a text file\n"},
	}

	for _, a := range apps {
		os.WriteFile(filepath.Join(appsDir, a.filename), []byte(a.content), 0644)
	}

	db := NewCategoryDB()
	// Override desktopFileDirs by directly scanning our temp dir
	db.mu.Lock()
	entries, _ := os.ReadDir(appsDir)
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".desktop" {
			continue
		}
		app := parseDesktopFile(filepath.Join(appsDir, e.Name()))
		if app == nil {
			continue
		}
		db.allApps = append(db.allApps, app)
		if app.Exec != "" {
			db.byExec[app.Exec] = app
			db.byExec[filepath.Base(app.Exec)] = app
		}
	}
	db.scanned = true
	db.mu.Unlock()

	if db.Count() != 3 {
		t.Errorf("count = %d, want 3 (hidden and txt should be excluded)", db.Count())
	}

	all := db.AllApps()
	if len(all) != 3 {
		t.Fatalf("AllApps len = %d, want 3", len(all))
	}

	ff := db.Lookup("/usr/bin/firefox")
	if ff == nil {
		t.Fatal("firefox not found")
	}
	if ff.Category != "Network" {
		t.Errorf("firefox category = %q, want Network", ff.Category)
	}
	if ff.Name != "Firefox" {
		t.Errorf("firefox name = %q", ff.Name)
	}

	code := db.Lookup("/usr/bin/code")
	if code == nil {
		t.Fatal("code not found")
	}
	if code.Category != "Development" {
		t.Errorf("code category = %q, want Development", code.Category)
	}

	vlc := db.Lookup("/usr/bin/vlc")
	if vlc == nil {
		t.Fatal("vlc not found")
	}
	if vlc.Category != "Media" {
		t.Errorf("vlc category = %q, want Media", vlc.Category)
	}

	// Hidden app should not be in the DB
	hidden := db.Lookup("/usr/bin/hidden")
	if hidden != nil {
		t.Error("hidden app should not be in the DB")
	}

	// Basename lookup
	byBase := db.Lookup("firefox")
	if byBase == nil || byBase.Name != "Firefox" {
		t.Error("basename lookup for firefox failed")
	}
}

func TestCategoryDBConcurrentAccess(t *testing.T) {
	db := NewCategoryDB()
	db.mu.Lock()
	db.byExec["/usr/bin/test"] = &AppInfo{
		Name:     "Test",
		Exec:     "/usr/bin/test",
		Category: "Utility",
	}
	db.byExec["test"] = db.byExec["/usr/bin/test"]
	db.allApps = []*AppInfo{db.byExec["/usr/bin/test"]}
	db.mu.Unlock()

	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = db.Lookup("/usr/bin/test")
			_ = db.LookupCategory("/usr/bin/test")
			_ = db.AllApps()
			_ = db.Count()
		}()
	}
	wg.Wait()
}

func TestDesktopFileDirs(t *testing.T) {
	dirs := desktopFileDirs()
	if len(dirs) == 0 {
		t.Error("expected at least some desktop file directories")
	}

	found := false
	for _, d := range dirs {
		if d == "/usr/share/applications" {
			found = true
			break
		}
	}
	if !found {
		t.Error("expected /usr/share/applications in dirs")
	}
}

func TestCategoryDBAllAppsReturnsCopy(t *testing.T) {
	db := NewCategoryDB()
	db.mu.Lock()
	app := &AppInfo{Name: "App1", Exec: "/bin/app1", Category: "Utility"}
	db.allApps = []*AppInfo{app}
	db.mu.Unlock()

	all := db.AllApps()
	all[0] = &AppInfo{Name: "Modified"}

	original := db.AllApps()
	if original[0].Name != "App1" {
		t.Error("AllApps should return a copy, not a reference to the internal slice")
	}
}

func TestParseDesktopFileSpecialCharacters(t *testing.T) {
	dir := t.TempDir()
	content := `[Desktop Entry]
Type=Application
Name=LibreOffice Calc
Exec=/usr/bin/libreoffice --calc %U
Icon=libreoffice-calc
Categories=Office;Spreadsheet;GTK;
`
	path := filepath.Join(dir, "libreoffice-calc.desktop")
	os.WriteFile(path, []byte(content), 0644)

	app := parseDesktopFile(path)
	if app == nil {
		t.Fatal("expected app")
	}
	if app.Name != "LibreOffice Calc" {
		t.Errorf("name = %q", app.Name)
	}
	if app.Exec != "/usr/bin/libreoffice --calc" {
		t.Errorf("exec = %q, want %q", app.Exec, "/usr/bin/libreoffice --calc")
	}
	if app.Category != "Office" {
		t.Errorf("category = %q, want Office", app.Category)
	}
}
