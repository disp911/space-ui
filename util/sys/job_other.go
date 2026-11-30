//go:build !windows

package sys

import "os"

// BindToPanel is needed on Windows only: elsewhere the panel stops Xray and
// telemt itself, and systemd ends what is left of its service.
func BindToPanel(*os.Process) error { return nil }
