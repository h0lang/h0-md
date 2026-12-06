package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

func nativeFixture(t *testing.T) (string, string) {
	t.Helper()
	f, err := os.Open(os.Getenv("H0_NATIVE_PATH"))
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(io.LimitReader(f, 160257))
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	if len(data) != 160256 {
		t.Fatal("native fixture size differs from pin")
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
	ps := filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	cmd := exec.Command(ps, "-NoProfile", "-NonInteractive", "-Command", "$ErrorActionPreference='Stop'; $parent=[System.IO.Path]::GetDirectoryName($env:H0_TEST_JUNCTION); $name=[System.IO.Path]::GetFileName($env:H0_TEST_JUNCTION); $target=[System.Management.Automation.WildcardPattern]::Escape($env:H0_TEST_TARGET); Set-Location -LiteralPath $parent; New-Item -ItemType Junction -Path . -Name $name -Target $target | Out-Null")
	cmd.Env = append(os.Environ(), "H0_TEST_JUNCTION="+junction, "H0_TEST_TARGET="+dir)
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

func TestDriveRemapCannotRetargetVerifiedLaunch(t *testing.T) {
	drive, dir, other := os.Getenv("H0_TEST_DRIVE"), os.Getenv("H0_TEST_ORIGINAL"), os.Getenv("H0_TEST_REPLACEMENT")
	if len(drive) != 2 || drive[1] != ':' || !filepath.IsAbs(dir) || !filepath.IsAbs(other) {
		t.Fatal("use run.py: the parent owns the disposable drive fixture and cleanup")
	}
	query := func() (string, error) {
		name, e := syscall.UTF16PtrFromString(drive)
		if e != nil {
			return "", e
		}
		buf := make([]uint16, 32768)
		n, _, e := windowsKernel32.NewProc("QueryDosDeviceW").Call(uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		if n == 0 {
			return "", e
		}
		return syscall.UTF16ToString(buf), nil
	}
	define := func(flags uintptr, raw string) error {
		name, e := syscall.UTF16PtrFromString(drive)
		if e != nil {
			return e
		}
		target, e := syscall.UTF16PtrFromString(raw)
		if e != nil {
			return e
		}
		ok, _, e := windowsKernel32.NewProc("DefineDosDeviceW").Call(flags, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(target)))
		if ok == 0 {
			return fmt.Errorf("change owned test mapping: %w", e)
		}
		return nil
	}
	original, e := query()
	if e != nil || original != `\??\`+dir {
		t.Fatalf("parent-owned original mapping not established: %v %q", e, original)
	}
	stable, e := resolveNativeVolumePath(drive + `\h0-md.exe`)
	if e != nil {
		t.Fatal(e)
	}
	// Remap after namespace resolution but before any stable-path directory/file is opened.
	if e = define(15, original); e != nil {
		t.Fatal(e)
	}
	if e = define(9, `\??\`+other); e != nil {
		t.Fatal(e)
	}
	locked, e := lockResolvedNative(stable)
	if e != nil {
		t.Fatal(e)
	}
	defer locked.Close()
	if !strings.HasPrefix(strings.ToLower(locked.Path), `\\?\volume{`) {
		t.Fatalf("launch path is not volume-stable: %q", locked.Path)
	}
	// Remap again after hashing while the verified file and all ancestors remain locked.
	if e = define(15, `\??\`+other); e != nil {
		t.Fatal(e)
	}
	if e = define(9, original); e != nil {
		t.Fatal(e)
	}
	if e = define(15, original); e != nil {
		t.Fatal(e)
	}
	if e = define(9, `\??\`+other); e != nil {
		t.Fatal(e)
	}
	actual, e := os.ReadFile(drive + `\h0-md.exe`)
	if e != nil || string(actual) != "unverified replacement" {
		t.Fatalf("drive remap not established: %v", e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, locked.Path)
	cmd.Stdin = strings.NewReader("# stable\n")
	cmd.Env = []string{"SystemRoot=" + os.Getenv("SystemRoot"), "WINDIR=" + os.Getenv("WINDIR"), "TEMP=" + os.Getenv("TEMP"), "TMP=" + os.Getenv("TMP")}
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, e := cmd.CombinedOutput()
	if e != nil || string(out) != "<h1>stable</h1>\n" {
		t.Fatalf("verified launch after drive remap: %v: %q", e, out)
	}
	// No child defer owns the mapping: run.py cleans it after this entire command tree exits.
}
