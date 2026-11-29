//go:build windows

package parser

import (
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

func publishArtifactDirectory(root *os.Root, stage, target string) error {
	// The relative NT rename can fail with ERROR_INVALID_HANDLE. Use a
	// same-directory Win32 move with no replace or copy flags. OpenRoot pins
	// the directory on Windows, and its handle resolves any path aliases.
	dir, err := root.Open(".")
	if err != nil {
		return err
	}
	defer dir.Close()
	var pathBuffer [32768]uint16
	n, err := windows.GetFinalPathNameByHandle(windows.Handle(dir.Fd()), &pathBuffer[0], uint32(len(pathBuffer)), 0)
	if err != nil {
		return err
	}
	if n == 0 || n >= uint32(len(pathBuffer)) {
		return fmt.Errorf("invalid artifact root path: %w", os.ErrInvalid)
	}
	directory := windows.UTF16ToString(pathBuffer[:n])
	from, err := windows.UTF16PtrFromString(filepath.Join(directory, stage))
	if err != nil {
		return err
	}
	to, err := windows.UTF16PtrFromString(filepath.Join(directory, target))
	if err != nil {
		return err
	}
	return windows.MoveFile(from, to)
}

// Windows keeps the existing file Sync + rename behavior. os.File.Sync on an
// ordinary directory handle is not a portable directory flush on Windows.
// Do not advertise the POSIX directory barrier or physical power-loss safety.
func syncArtifactDirectory(_ *os.Root, _ string) error { return nil }
