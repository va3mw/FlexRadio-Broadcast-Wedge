// Package winsetup installs a single-exe program on Windows, with a Start menu
// entry in the "VA3MW Tools" folder and an optional desktop shortcut. The same
// package is used by all VA3MW tools written in Go, so they install alike.
package winsetup

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// ToolsGroup is the Start menu folder shared by VA3MW's programs.
const ToolsGroup = "VA3MW Tools"

// Program describes the program to install.
type Program struct {
	Name string // folder, exe and shortcut name, such as "FlexWSPR"
	Desc string // shortcut description
	// PerUser installs for the current user, for a program that must be able
	// to replace its own exe. Otherwise it goes in Program Files, and Windows
	// asks for administrator permission.
	PerUser bool
}

// Exe is where Install puts the program.
func (p Program) Exe() string { return filepath.Join(p.base(), p.Name, p.Name+".exe") }

func (p Program) base() string {
	if p.PerUser {
		return filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs")
	}
	for _, v := range []string{"ProgramW6432", "ProgramFiles"} {
		if d := os.Getenv(v); d != "" {
			return d
		}
	}
	return `C:\Program Files`
}

// Running reports whether this process is the installed copy.
func (p Program) Running() bool {
	exe, err := os.Executable()
	return err == nil && samePath(exe, p.Exe())
}

// InstallFiles copies the running exe to Exe and points the shortcuts at it. A
// desktop shortcut that exists is updated even without desktop, so that it does
// not keep starting the old copy.
func (p Program) InstallFiles(desktop bool) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	dst := p.Exe()
	if err := installTo(exe, dst); err != nil {
		if p.PerUser || !errors.Is(err, fs.ErrPermission) {
			return err
		}
		if err := installElevated(exe, dst); err != nil {
			return err
		}
	}
	err = p.shortcut(folderPrograms, dst)
	if d, derr := p.link(folderDesktop); derr == nil {
		if _, statErr := os.Stat(d); desktop || statErr == nil {
			err = errors.Join(err, p.shortcut(folderDesktop, dst))
		}
	}
	if err != nil {
		return &ShortcutError{err}
	}
	return nil
}

// ShortcutError means the program was installed but a shortcut was not made.
type ShortcutError struct{ err error }

func (e *ShortcutError) Error() string { return "could not create a shortcut: " + e.err.Error() }

// AddToTools adds the running exe to VA3MW Tools in the Start menu.
func (p Program) AddToTools() error { return p.shortcutToSelf(folderPrograms) }

// AddToDesktop puts a shortcut to the running exe on the desktop.
func (p Program) AddToDesktop() error { return p.shortcutToSelf(folderDesktop) }

func (p Program) shortcutToSelf(where folder) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return p.shortcut(where, exe)
}

func (p Program) shortcut(where folder, target string) error {
	link, err := p.link(where)
	if err != nil {
		return err
	}
	return writeShortcut(link, target, p.Desc)
}

func (p Program) link(where folder) (string, error) {
	dir, err := where.path()
	if err != nil {
		return "", err
	}
	if where == folderPrograms {
		dir = filepath.Join(dir, ToolsGroup)
	}
	return filepath.Join(dir, p.Name+".lnk"), nil
}

func samePath(a, b string) bool {
	ca, errA := filepath.Abs(a)
	cb, errB := filepath.Abs(b)
	return errA == nil && errB == nil && strings.EqualFold(ca, cb)
}

// installTo copies src to dst. An exe already there is moved aside to .old
// first, since it may be running.
func installTo(src, dst string) error {
	if samePath(src, dst) {
		return errors.New("already running from " + filepath.Dir(dst))
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	tmp, old := dst+".new", dst+".old"
	if err := copyFile(src, tmp); err != nil {
		os.Remove(tmp)
		return err
	}
	os.Remove(old)
	moved := os.Rename(dst, old)
	if moved != nil && !errors.Is(moved, fs.ErrNotExist) {
		os.Remove(tmp)
		return moved
	}
	if err := os.Rename(tmp, dst); err != nil {
		if moved == nil {
			os.Rename(old, dst) // put the previous one back
		}
		os.Remove(tmp)
		return err
	}
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	return err
}
