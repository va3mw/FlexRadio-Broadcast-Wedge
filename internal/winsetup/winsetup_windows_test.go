package winsetup

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestInstallTo(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "tool-9.exe"), filepath.Join(dir, "Program Files", "Tool", "Tool.exe")
	read := func(p string) string { b, _ := os.ReadFile(p); return string(b) }
	for i, body := range []string{"one", "two"} { // a first install, then over the top
		_ = os.WriteFile(src, []byte(body), 0o644)
		if err := installTo(src, dst); err != nil {
			t.Fatal(err)
		}
		if read(dst) != body || i == 1 && read(dst+".old") != "one" {
			t.Fatalf("installed %q, old %q", read(dst), read(dst+".old"))
		}
	}
	if err := installTo(dst, dst); err == nil {
		t.Fatal("installed onto itself")
	}
	if err := installTo(filepath.Join(dir, "missing.exe"), dst); err == nil || read(dst) != "two" {
		t.Fatalf("a failed install changed the program: %v", err)
	}
	res := filepath.Join(dir, "result.txt")
	if c := elevatedCopy([]string{src, src, res}); c != 1 || !strings.Contains(read(res), "already running") {
		t.Fatalf("elevated copy: code %d, %q", c, read(res))
	}
}

func TestPaths(t *testing.T) {
	p := Program{Name: "Tool"}
	if e := p.Exe(); !strings.HasSuffix(e, `\Program Files\Tool\Tool.exe`) {
		t.Fatal(e)
	}
	p.PerUser = true
	if e := p.Exe(); !strings.HasSuffix(e, `\AppData\Local\Programs\Tool\Tool.exe`) {
		t.Fatal(e)
	}
	if l, err := p.link(folderPrograms); err != nil || !strings.HasSuffix(l, `\Programs\VA3MW Tools\Tool.lnk`) {
		t.Fatal(l, err)
	}
	if l, err := p.link(folderDesktop); err != nil || filepath.Base(l) != "Tool.lnk" {
		t.Fatal(l, err)
	}
}

func TestShortcut(t *testing.T) {
	dir := t.TempDir()
	link := filepath.Join(dir, "VA3MW Tools", "Tool.lnk")
	for _, name := range []string{"it's old.exe", "new $x é.exe"} { // the second replaces the first
		target := filepath.Join(dir, name)
		_ = os.WriteFile(target, nil, 0o644)
		if err := writeShortcut(link, target, "A tool"); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command("powershell.exe", "-NoProfile", "-Command", `[Console]::OutputEncoding=[Text.Encoding]::UTF8
$s=(New-Object -ComObject WScript.Shell).CreateShortcut($env:T_PATH); [IO.Path]::GetFileName($s.TargetPath)+'|'+$s.Description+'|'+[IO.Path]::GetFileName($s.IconLocation)+'|'+[bool]$s.WorkingDirectory`)
		cmd.Env = append(os.Environ(), "T_PATH="+link)
		out, err := cmd.Output()
		if got, want := strings.TrimSpace(string(out)), name+"|A tool|"+name+",0|True"; err != nil || got != want {
			t.Fatalf("shortcut holds %q, want %q (%v)", got, want, err)
		}
	}
}

func TestStartupWaitsAndTidiesArgs(t *testing.T) {
	cmd := exec.Command("ping", "-n", "3", "127.0.0.1")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	old := os.Args
	defer func() { os.Args = old }()
	os.Args = []string{"tool", waitFlag, strconv.Itoa(cmd.Process.Pid), "-config", "x"}
	start := time.Now()
	Startup()
	if d := time.Since(start); d < time.Second || d > 10*time.Second {
		t.Fatalf("waited %v", d)
	}
	if strings.Join(os.Args, " ") != "tool -config x" {
		t.Fatal(os.Args)
	}
	_ = cmd.Wait()
}
