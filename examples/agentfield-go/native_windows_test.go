package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func nativeFixture(t *testing.T) (string, string) {
	t.Helper()
	data, err := os.ReadFile(os.Getenv("H0_NATIVE_PATH"))
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "native tools 한글")
	if err = os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "h0-md.exe")
	if err = os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	return dir, path
}

func TestVerifiedNativeLocksFileAndPath(t *testing.T) {
	dir, path := nativeFixture(t)
	f, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal("unlocked fixture must permit write-open", err)
	}
	f.Close()
	moved := dir + "-moved"
	if err = os.Rename(dir, moved); err != nil {
		t.Fatal("unlocked directory rename must work", err)
	}
	if err = os.Rename(moved, dir); err != nil {
		t.Fatal(err)
	}
	locked, err := lockNative(path)
	if err != nil {
		t.Fatal(err)
	}
	defer locked.Close()
	f, err = os.OpenFile(path, os.O_WRONLY, 0)
	if err == nil {
		f.Close()
		t.Fatal("verified executable allowed a write handle")
	}
	if err = os.Rename(path, path+".moved"); err == nil {
		t.Fatal("verified executable was renamed")
	}
	if err = os.Rename(dir, moved); err == nil {
		t.Fatal("verified parent directory was renamed")
	}
	locked.Close()
	f, err = os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal("write-open remained blocked after close", err)
	}
	f.Close()
	if err = os.Rename(dir, moved); err != nil {
		t.Fatal("directory remained locked after close", err)
	}
	if err = os.Rename(moved, dir); err != nil {
		t.Fatal(err)
	}
}

func TestAncestorLockBeforeExecutableOpen(t *testing.T) {
	dir, path := nativeFixture(t)
	moved := dir + "-moved"
	if err := os.Rename(dir, moved); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(moved, dir); err != nil {
		t.Fatal(err)
	}
	locked, err := lockNativeAncestors(path)
	if err != nil {
		t.Fatal(err)
	}
	defer locked.Close()
	if locked.file != nil {
		t.Fatal("test must run before opening the executable")
	}
	f, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal("no executable lock should exist yet", err)
	}
	f.Close()
	if err := os.Rename(dir, moved); err == nil {
		t.Fatal("ancestor rename succeeded before executable open")
	}
	locked.Close()
	if err := os.Rename(dir, moved); err != nil {
		t.Fatal("ancestor stayed locked after close", err)
	}
	if err := os.Rename(moved, dir); err != nil {
		t.Fatal(err)
	}
}

func TestReparseAncestorRejected(t *testing.T) {
	dir, _ := nativeFixture(t)
	junction := filepath.Join(filepath.Dir(dir), "junction")
	quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
	ps := filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	cmd := exec.Command(ps, "-NoProfile", "-NonInteractive", "-Command", "$ErrorActionPreference='Stop'; New-Item -ItemType Junction -Path "+quote(junction)+" -Target "+quote(dir)+" | Out-Null")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("create disposable junction: %v: %s", err, out)
	}
	locked, err := lockNative(filepath.Join(junction, "h0-md.exe"))
	if err == nil {
		locked.Close()
		t.Fatal("junction ancestor was followed")
	}
	if !strings.Contains(err.Error(), "reparse points") {
		t.Fatalf("unexpected junction error: %v", err)
	}
}

func TestWrongNativeChecksumRejected(t *testing.T) {
	_, path := nativeFixture(t)
	f, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.WriteAt([]byte{0}, 0)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	locked, err := lockNative(path)
	if err == nil {
		locked.Close()
		t.Fatal("modified executable accepted")
	}
}

func TestAmbiguousNativePathsRejected(t *testing.T) {
	for _, path := range []string{"relative.exe", `D:\native\extensionless`, `\\server\share\h0-md.exe`, `D:\native\h0-md.exe:other.exe`} {
		locked, err := lockNative(path)
		if err == nil {
			locked.Close()
			t.Fatalf("ambiguous path accepted: %q", path)
		}
	}
}
