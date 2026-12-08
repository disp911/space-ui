package service

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/disp911/space-ui/v3/config"
	"github.com/disp911/space-ui/v3/logger"
)

// PanelService provides business logic for panel management operations.
// It handles panel restart, updates, and system-level panel controls.
type PanelService struct{}

// PanelUpdateInfo contains the current and latest available panel versions.
type PanelUpdateInfo struct {
	CurrentVersion  string `json:"currentVersion"`
	LatestVersion   string `json:"latestVersion"`
	UpdateAvailable bool   `json:"updateAvailable"`
}

// restarts carries the panel's own requests to restart to main, which treats
// them as SIGHUP: a signal to itself does not reach a panel on Windows.
var restarts = make(chan struct{}, 1)

// Restarts are the panel's own requests to restart its servers.
func Restarts() <-chan struct{} { return restarts }

// RestartPanel restarts the panel's servers after the delay, in the same
// process, as SIGHUP does.
func (s *PanelService) RestartPanel(delay time.Duration) error {
	time.AfterFunc(delay, func() {
		select {
		case restarts <- struct{}{}:
		default: // one is waiting already
		}
	})
	return nil
}

// GetUpdateInfo checks GitHub for the latest Space UI release.
func (s *PanelService) GetUpdateInfo() (*PanelUpdateInfo, error) {
	latest, err := fetchLatestPanelVersion()
	if err != nil {
		return nil, err
	}
	current := config.GetVersion()
	return &PanelUpdateInfo{
		CurrentVersion:  current,
		LatestVersion:   latest,
		UpdateAvailable: isNewerVersion(latest, current),
	}, nil
}

// UpdateState is what the panel knows about the last update: its own
// version, and the outcome update.sh recorded ("" while one runs or none
// ran, "ok" or "failed") with its detail.
type UpdateState struct {
	Version string `json:"version"`
	Result  string `json:"result"`
	Detail  string `json:"detail"`
}

// updateResultFile is where update.sh records the outcome of an update.
func updateResultFile() string {
	return filepath.Join(config.GetLogFolder(), "update.result")
}

// GetUpdateState reads the outcome of the last update.
func (s *PanelService) GetUpdateState() UpdateState {
	state := UpdateState{Version: config.GetVersion()}
	data, err := os.ReadFile(updateResultFile())
	if err != nil {
		return state
	}
	line := strings.TrimSpace(string(data))
	if rest, ok := strings.CutPrefix(line, "ok "); ok {
		state.Result, state.Detail = "ok", rest
	} else if rest, ok := strings.CutPrefix(line, "failed: "); ok {
		state.Result, state.Detail = "failed", rest
	}
	return state
}

// StartUpdate updates the panel to the latest release with the update.sh
// of the installed release, outside the panel's own service, which the
// update stops and starts.
func (s *PanelService) StartUpdate() error {
	if runtime.GOOS != "linux" {
		return fmt.Errorf("panel web update is supported only on Linux installations")
	}
	bash, err := exec.LookPath("bash")
	if err != nil {
		return fmt.Errorf("bash is required to run the panel updater: %w", err)
	}
	tag, err := fetchLatestPanelVersion()
	if err != nil {
		return err
	}
	if !releaseTag.MatchString(tag) {
		return fmt.Errorf("the latest release has an unexpected tag %q", tag)
	}
	mainFolder, serviceFolder := resolveUpdateFolders()
	script := filepath.Join(mainFolder, "update.sh")
	if _, err := os.Stat(script); err != nil {
		return fmt.Errorf("the panel's updater is missing: %w", err)
	}
	// The outcome of an earlier update must not pass for this one's.
	if err := os.Remove(updateResultFile()); err != nil && !os.IsNotExist(err) {
		return err
	}
	env := []string{
		"SPACE_UI_MAIN_FOLDER=" + mainFolder,
		"SPACE_UI_SERVICE=" + serviceFolder,
		"SPACE_UI_DB_FOLDER=" + config.GetDBFolderPath(),
		"SPACE_UI_LOG_FOLDER=" + config.GetLogFolder(),
	}

	if systemdRun, err := exec.LookPath("systemd-run"); err == nil {
		unitName := fmt.Sprintf("space-ui-web-update-%d", time.Now().Unix())
		args := []string{"--unit", unitName}
		for _, e := range env {
			args = append(args, "--setenv", e)
		}
		cmd := exec.Command(systemdRun, append(args, bash, script, tag)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			output := strings.TrimSpace(string(out))
			if !strings.Contains(output, "System has not been booted with systemd") &&
				!strings.Contains(output, "Failed to connect to bus") {
				return fmt.Errorf("failed to start panel update job: %w: %s", err, output)
			}
			logger.Warning("systemd-run is unavailable, falling back to detached update process:", output)
		} else {
			logger.Infof("started the update to %s via systemd-run unit %s", tag, unitName)
			return nil
		}
	}

	cmd := exec.Command(bash, script, tag)
	cmd.Env = append(os.Environ(), env...)
	setDetachedProcess(cmd)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("failed to start panel update job: %w", err)
	}
	if err := cmd.Process.Release(); err != nil {
		logger.Warning("failed to release panel update process:", err)
	}
	logger.Infof("started the update to %s with pid %d", tag, cmd.Process.Pid)
	return nil
}

// releaseTag is the form of a release tag, v3.0.19.
var releaseTag = regexp.MustCompile(`^v\d+\.\d+\.\d+$`)

func fetchLatestPanelVersion() (string, error) {
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Get("https://api.github.com/repos/disp911/space-ui/releases/latest")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GitHub API returned status %d: %s", resp.StatusCode, resp.Status)
	}

	var release Release
	if err := json.NewDecoder(resp.Body).Decode(&release); err != nil {
		return "", err
	}
	if release.TagName == "" {
		return "", fmt.Errorf("latest panel release tag is empty")
	}
	return release.TagName, nil
}

func resolveUpdateFolders() (string, string) {
	mainFolder := os.Getenv("SPACE_UI_MAIN_FOLDER")
	if mainFolder == "" {
		if exePath, err := os.Executable(); err == nil {
			mainFolder = filepath.Dir(exePath)
		}
	}
	if mainFolder == "" {
		mainFolder = "/usr/local/space-ui"
	}

	serviceFolder := os.Getenv("SPACE_UI_SERVICE")
	if serviceFolder == "" {
		serviceFolder = "/etc/systemd/system"
	}
	return mainFolder, serviceFolder
}

func isNewerVersion(latest string, current string) bool {
	cmp, ok := compareVersionStrings(latest, current)
	if !ok {
		return normalizeVersionTag(latest) != normalizeVersionTag(current)
	}
	return cmp > 0
}

func compareVersionStrings(a string, b string) (int, bool) {
	aParts, okA := parseVersionParts(a)
	bParts, okB := parseVersionParts(b)
	if !okA || !okB {
		return 0, false
	}
	for i := 0; i < len(aParts); i++ {
		if aParts[i] > bParts[i] {
			return 1, true
		}
		if aParts[i] < bParts[i] {
			return -1, true
		}
	}
	return 0, true
}

func parseVersionParts(version string) ([3]int, bool) {
	var result [3]int
	parts := strings.Split(normalizeVersionTag(version), ".")
	if len(parts) != 3 {
		return result, false
	}
	for i, part := range parts {
		n, err := strconv.Atoi(part)
		if err != nil {
			return result, false
		}
		result[i] = n
	}
	return result, true
}

// normalizeVersionTag drops the leading v of a release tag (v2.9.5), so it
// compares with config/version, which has none.
func normalizeVersionTag(version string) string {
	return strings.TrimPrefix(strings.TrimSpace(version), "v")
}
