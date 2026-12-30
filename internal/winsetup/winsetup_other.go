//go:build !windows

package winsetup

import "errors"

// Supported is false where there is nothing to install.
const Supported = false

var errWindowsOnly = errors.New("only supported on Windows")

type folder int

const (
	folderPrograms folder = iota
	folderDesktop
)

func (folder) path() (string, error) { return "", errWindowsOnly }

// Startup does nothing outside Windows.
func Startup() {}

// Start is only supported on Windows.
func (Program) Start(...string) error { return errWindowsOnly }

func installElevated(string, string) error       { return errWindowsOnly }
func writeShortcut(string, string, string) error { return errWindowsOnly }
