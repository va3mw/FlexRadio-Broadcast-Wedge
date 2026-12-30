// Package wailssetup offers winsetup's actions in a Wails window.
package wailssetup

import (
	"context"
	"errors"

	"github.com/wailsapp/wails/v2/pkg/menu"
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/va3mw/FlexRadio-Broadcast-Wedge/internal/winsetup"
)

// Setup is bound to the window, or used through Menu. Set Ctx in OnStartup.
type Setup struct {
	Ctx     context.Context  `json:"-"`
	Program winsetup.Program `json:"-"`
	Warning string           `json:"-"` // what restarting interrupts
	Log     func(msg string) `json:"-"` // optional
	// Prepare is optional and runs before the program is copied.
	Prepare func() error `json:"-"`
}

// Available reports whether installing makes sense: on Windows, and not from
// the installed copy.
func (s *Setup) Available() bool { return winsetup.Supported && !s.Program.Running() }

// Supported reports whether shortcuts can be made here.
func (s *Setup) Supported() bool { return winsetup.Supported }

// Install asks first, installs the program and restarts it from there. It
// returns "" if the user cancels.
func (s *Setup) Install() (string, error) {
	name := s.Program.Name
	if s.Program.Running() {
		return name + " is already installed", nil
	}
	if !s.ask("Install " + name + " in " + s.Program.Exe() + " and add it to " + winsetup.ToolsGroup + " in the Start menu?\n\n" +
		"Windows asks for administrator permission. Your settings are kept. " + name + " then restarts. " + s.Warning +
		"\n\nIf Windows Firewall asks again, allow private networks only.") {
		return "", nil
	}
	if s.Prepare != nil {
		if err := s.Prepare(); err != nil {
			return s.done("", err)
		}
	}
	err := s.Program.InstallFiles(s.ask("Add a desktop shortcut too?"))
	var noLink *winsetup.ShortcutError
	if err != nil && !errors.As(err, &noLink) {
		return s.done("", err)
	}
	if err != nil {
		s.log(err.Error()) // the program itself is installed
	}
	if err := s.Program.Start(); err != nil {
		return s.done("", errors.New("installed, but could not restart; please start it from the Start menu: "+err.Error()))
	}
	s.log("installed to " + s.Program.Exe())
	runtime.Quit(s.Ctx)
	return "Installed; restarting", nil
}

// AddToTools adds the running copy to VA3MW Tools in the Start menu.
func (s *Setup) AddToTools() (string, error) {
	return s.done("Added to "+winsetup.ToolsGroup+" in the Start menu", s.Program.AddToTools())
}

// AddToDesktop puts a shortcut to the running copy on the desktop.
func (s *Setup) AddToDesktop() (string, error) {
	return s.done("Desktop shortcut created", s.Program.AddToDesktop())
}

func (s *Setup) done(msg string, err error) (string, error) {
	if err != nil {
		s.log("setup: " + err.Error())
		return "", err
	}
	s.log(msg)
	return msg, nil
}

func (s *Setup) log(msg string) {
	if s.Log != nil {
		s.Log(msg)
	}
}

func (s *Setup) ask(msg string) bool {
	r, err := runtime.MessageDialog(s.Ctx, runtime.MessageDialogOptions{Type: runtime.QuestionDialog, Title: "Install " + s.Program.Name, Message: msg})
	return err == nil && r == "Yes"
}

// Menu is a menu bar for a program without its own place for these actions. It
// is nil where there is nothing to install.
func Menu(s *Setup) *menu.Menu {
	if !winsetup.Supported {
		return nil
	}
	run := func(f func() (string, error)) menu.Callback {
		return func(*menu.CallbackData) {
			go func() {
				msg, err := f()
				kind := runtime.InfoDialog
				if err != nil {
					msg, kind = err.Error(), runtime.ErrorDialog
				}
				if msg != "" {
					runtime.MessageDialog(s.Ctx, runtime.MessageDialogOptions{Type: kind, Title: s.Program.Name, Message: msg})
				}
			}()
		}
	}
	m := menu.NewMenu()
	sub := m.AddSubmenu("Setup")
	if s.Available() {
		sub.AddText("Install "+s.Program.Name+"...", nil, run(s.Install))
	}
	sub.AddText("Add to VA3MW Tools (Start menu)", nil, run(s.AddToTools))
	sub.AddText("Add desktop shortcut", nil, run(s.AddToDesktop))
	return m
}
