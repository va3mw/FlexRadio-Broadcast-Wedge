package winsetup

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Supported is false where there is nothing to install.
const Supported = true

type folder int

const (
	folderPrograms folder = iota
	folderDesktop
)

func (f folder) path() (string, error) {
	id := windows.FOLDERID_Programs
	if f == folderDesktop {
		id = windows.FOLDERID_Desktop // wherever Windows has it, such as OneDrive
	}
	return windows.KnownFolderPath(id, 0)
}

const (
	elevatedFlag = "-elevated-install"
	waitFlag     = "-wait-pid"
)

// Startup handles the arguments this package passes to a new copy of the
// program. Call it first in main: it does not return in the elevated copy, and
// it removes its own arguments from os.Args.
func Startup() {
	if len(os.Args) < 2 {
		return
	}
	switch os.Args[1] {
	case elevatedFlag:
		os.Exit(elevatedCopy(os.Args[2:]))
	case waitFlag:
		if len(os.Args) > 2 {
			if pid, err := strconv.Atoi(os.Args[2]); err == nil {
				waitForExit(pid, 15*time.Second)
			}
			os.Args = append(os.Args[:1], os.Args[3:]...)
		}
	}
}

// Start starts the installed copy, which waits for this process to exit. The
// caller must exit soon after.
func (p Program) Start(args ...string) error {
	line := waitFlag + " " + strconv.Itoa(os.Getpid())
	for _, a := range args {
		line += " " + syscall.EscapeArg(a)
	}
	return shellExecute("open", p.Exe(), line)
}

func shellExecute(verb, exe, args string) error {
	v, _ := windows.UTF16PtrFromString(verb)
	e, err := windows.UTF16PtrFromString(exe)
	if err != nil {
		return err
	}
	a, err := windows.UTF16PtrFromString(args)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, v, e, a, nil, windows.SW_SHOWNORMAL)
}

func waitForExit(pid int, timeout time.Duration) {
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return
	}
	defer windows.CloseHandle(h)
	windows.WaitForSingleObject(h, uint32(timeout.Milliseconds()))
}

// ---- administrator permission ----

var procShellExecuteEx = windows.NewLazySystemDLL("shell32.dll").NewProc("ShellExecuteExW")

type shellExecuteInfo struct {
	size       uint32
	mask       uint32
	hwnd       uintptr
	verb       *uint16
	file       *uint16
	parameters *uint16
	directory  *uint16
	show       int32
	instApp    uintptr
	idList     uintptr
	class      *uint16
	hkeyClass  uintptr
	hotKey     uint32
	icon       uintptr
	process    windows.Handle
}

// installElevated runs installTo in an elevated copy of the running exe, which
// shows the Windows permission prompt, and waits for its result.
func installElevated(src, dst string) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	f, err := os.CreateTemp("", "va3mw-install-*.txt")
	if err != nil {
		return err
	}
	result := f.Name()
	f.Close()
	defer os.Remove(result)

	args := elevatedFlag
	for _, a := range []string{src, dst, result} {
		args += " " + syscall.EscapeArg(a)
	}
	const noCloseProcess, noAsync = 0x40, 0x100
	info := shellExecuteInfo{mask: noCloseProcess | noAsync, show: windows.SW_HIDE}
	info.verb, _ = windows.UTF16PtrFromString("runas")
	info.file, _ = windows.UTF16PtrFromString(self)
	info.parameters, _ = windows.UTF16PtrFromString(args)
	info.size = uint32(unsafe.Sizeof(info))
	if ok, _, err := procShellExecuteEx.Call(uintptr(unsafe.Pointer(&info))); ok == 0 {
		if errors.Is(err, windows.ERROR_CANCELLED) {
			return errors.New("Windows administrator permission was not given")
		}
		return fmt.Errorf("could not ask for administrator permission: %w", err)
	}
	if info.process == 0 {
		return errors.New("the installer did not start")
	}
	defer windows.CloseHandle(info.process)
	if _, err := windows.WaitForSingleObject(info.process, windows.INFINITE); err != nil {
		return err
	}
	var code uint32
	if err := windows.GetExitCodeProcess(info.process, &code); err != nil {
		return err
	}
	if code != 0 {
		msg, _ := os.ReadFile(result)
		return fmt.Errorf("the installer failed (code %d) %s", code, msg)
	}
	return nil
}

func elevatedCopy(args []string) int {
	if len(args) != 3 {
		return 2
	}
	src, dst, result := args[0], args[1], args[2]
	if err := installTo(src, dst); err != nil {
		os.WriteFile(result, []byte(err.Error()), 0o644)
		return 1
	}
	// The previous exe may still be running, and only an administrator can
	// delete it, so Windows does that at the next restart.
	if old, err := windows.UTF16PtrFromString(dst + ".old"); err == nil {
		windows.MoveFileEx(old, nil, windows.MOVEFILE_DELAY_UNTIL_REBOOT)
	}
	return 0
}

// ---- shortcuts ----

var (
	procCoCreateInstance = windows.NewLazySystemDLL("ole32.dll").NewProc("CoCreateInstance")
	clsidShellLink       = windows.GUID{Data1: 0x00021401, Data4: [8]byte{0xC0, 7: 0x46}}
	iidShellLink         = windows.GUID{Data1: 0x000214F9, Data4: [8]byte{0xC0, 7: 0x46}}
	iidPersistFile       = windows.GUID{Data1: 0x0000010B, Data4: [8]byte{0xC0, 7: 0x46}}
)

// comObject is a COM interface pointer; methods are called by their position
// in the interface.
type comObject struct{ vtbl *[32]uintptr }

func (o *comObject) call(method int, args ...uintptr) error {
	r, _, _ := syscall.SyscallN(o.vtbl[method], append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)
	if int32(r) < 0 {
		return windows.Errno(r)
	}
	return nil
}

func (o *comObject) release() { o.call(2) }

// writeShortcut creates or replaces the shortcut at path. It asks Windows
// directly, so no other program is started.
func writeShortcut(path, target, desc string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// An error here means this thread already uses COM in another mode,
	// which is fine too.
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED); err == nil {
		defer windows.CoUninitialize()
	}
	var link *comObject
	const inprocServer = 1
	if r, _, _ := procCoCreateInstance.Call(uintptr(unsafe.Pointer(&clsidShellLink)), 0, inprocServer,
		uintptr(unsafe.Pointer(&iidShellLink)), uintptr(unsafe.Pointer(&link))); int32(r) < 0 {
		return windows.Errno(r)
	}
	defer link.release()

	const setDescription, setWorkingDirectory, setIconLocation, setPath = 7, 9, 17, 20
	for _, set := range []struct {
		method int
		value  string
		extra  []uintptr
	}{
		{setPath, target, nil},
		{setWorkingDirectory, filepath.Dir(target), nil},
		{setDescription, desc, nil},
		{setIconLocation, target, []uintptr{0}},
	} {
		s, err := windows.UTF16PtrFromString(set.value)
		if err != nil {
			return err
		}
		err = link.call(set.method, append([]uintptr{uintptr(unsafe.Pointer(s))}, set.extra...)...)
		runtime.KeepAlive(s)
		if err != nil {
			return err
		}
	}

	var file *comObject
	if err := link.call(0, uintptr(unsafe.Pointer(&iidPersistFile)), uintptr(unsafe.Pointer(&file))); err != nil {
		return err
	}
	defer file.release()
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	const save = 6
	err = file.call(save, uintptr(unsafe.Pointer(p)), 1)
	runtime.KeepAlive(p)
	return err
}
