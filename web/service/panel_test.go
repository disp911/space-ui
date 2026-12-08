package service

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIsNewerVersion(t *testing.T) {
	cases := []struct {
		latest  string
		current string
		want    bool
	}{
		{"v2.9.6", "2.9.5", true},
		{"v2.10.0", "2.9.9", true},
		{"v2.9.5", "2.9.5", false},
		{"v2.9.4", "2.9.5", false},
		{"v3.0.0", "2.9.3", true},
	}

	for _, tc := range cases {
		if got := isNewerVersion(tc.latest, tc.current); got != tc.want {
			t.Fatalf("isNewerVersion(%q, %q) = %v, want %v", tc.latest, tc.current, got, tc.want)
		}
	}
}

func TestCompareVersionStringsRejectsUnexpectedFormats(t *testing.T) {
	if _, ok := compareVersionStrings("latest", "2.9.3"); ok {
		t.Fatal("expected non-semver latest tag to be rejected")
	}
	if _, ok := compareVersionStrings("v2.9", "2.9.3"); ok {
		t.Fatal("expected short version to be rejected")
	}
}

func TestUpdateStateReadsWhatUpdateShRecorded(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SPACE_UI_LOG_FOLDER", dir)
	s := PanelService{}
	if st := s.GetUpdateState(); st.Result != "" || st.Version == "" {
		t.Fatalf("without a result: %+v", st)
	}
	for line, want := range map[string]UpdateState{
		"ok v3.0.20\n": {Result: "ok", Detail: "v3.0.20"},
		"failed: v3.0.20 did not stay up; v3.0.19 runs again\n": {Result: "failed", Detail: "v3.0.20 did not stay up; v3.0.19 runs again"},
		"something else\n": {},
	} {
		if err := os.WriteFile(filepath.Join(dir, "update.result"), []byte(line), 0o644); err != nil {
			t.Fatal(err)
		}
		st := s.GetUpdateState()
		if st.Result != want.Result || st.Detail != want.Detail {
			t.Errorf("%q: %+v", line, st)
		}
	}
}
