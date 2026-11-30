//go:build windows

package sys

import (
	"os"
	"os/exec"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// The test binary run again as a child that would wait a minute.
func TestMain(m *testing.M) {
	if os.Getenv("SPACE_UI_JOB_CHILD") == "1" {
		time.Sleep(time.Minute)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// A process in the job ends as soon as the job's last handle closes, as it
// does when the panel exits.
func TestJobEndsItsProcessesWithTheLastHandle(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	child := exec.Command(self, "-test.run=^$")
	child.Env = append(os.Environ(), "SPACE_UI_JOB_CHILD=1")
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		_ = child.Wait()
		close(done)
	}()
	defer child.Process.Kill()

	h, err := killOnCloseJob()
	if err != nil {
		t.Fatal(err)
	}
	if err := assignToJob(h, child.Process); err != nil {
		_ = windows.CloseHandle(h)
		t.Fatal(err)
	}
	select {
	case <-done:
		t.Fatal("the child ended before the job closed")
	case <-time.After(300 * time.Millisecond):
	}
	_ = windows.CloseHandle(h)
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the child outlived the job")
	}
}
