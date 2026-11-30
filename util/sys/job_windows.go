//go:build windows

package sys

import (
	"os"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	jobOnce sync.Once
	job     windows.Handle
	jobErr  error
)

// BindToPanel puts a process the panel started, Xray or telemt, into a job
// that Windows ends together with the panel: when the panel exits in any way,
// a crash or End task included, its last handle to the job closes and the
// job's processes are killed. Without it they outlive the panel and hold
// their ports, so the next start fails. The job is made once and its handle
// is never closed by the panel itself.
func BindToPanel(p *os.Process) error {
	jobOnce.Do(func() { job, jobErr = killOnCloseJob() })
	if jobErr != nil {
		return jobErr
	}
	return assignToJob(job, p)
}

// killOnCloseJob creates a job whose processes are killed when its last
// handle closes.
func killOnCloseJob() (windows.Handle, error) {
	h, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0, err
	}
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{
		BasicLimitInformation: windows.JOBOBJECT_BASIC_LIMIT_INFORMATION{LimitFlags: windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE},
	}
	if _, err := windows.SetInformationJobObject(h, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		_ = windows.CloseHandle(h)
		return 0, err
	}
	return h, nil
}

func assignToJob(job windows.Handle, p *os.Process) error {
	h, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(p.Pid))
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	return windows.AssignProcessToJobObject(job, h)
}
