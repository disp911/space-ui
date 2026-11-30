package config

import (
	"path/filepath"
	"runtime"
	"testing"
)

// Xray's folder and, on Windows, the log folder are beside the panel, as the
// database is, not in the folder it was started from, which for a scheduled
// task or a service is another one. SPACE_UI_BIN_FOLDER still wins.
func TestBinAndLogFoldersAreBesideThePanel(t *testing.T) {
	t.Setenv("SPACE_UI_BIN_FOLDER", "")
	t.Setenv("SPACE_UI_LOG_FOLDER", "")
	base := getBaseDir()
	if got := GetBinFolderPath(); got != filepath.Join(base, "bin") || !filepath.IsAbs(got) {
		t.Fatalf("bin folder %q, want %q", got, filepath.Join(base, "bin"))
	}
	if runtime.GOOS == "windows" {
		if got := GetLogFolder(); got != filepath.Join(base, "log") {
			t.Fatalf("log folder %q, want %q", got, filepath.Join(base, "log"))
		}
	}

	t.Setenv("SPACE_UI_BIN_FOLDER", "custom")
	if got := GetBinFolderPath(); got != "custom" {
		t.Fatalf("SPACE_UI_BIN_FOLDER ignored: %q", got)
	}
}
