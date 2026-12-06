package main

import (
	"context"
	"fmt"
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

func TestDriveRemapCannotRetargetVerifiedLaunch(t *testing.T) {
	dir, _ := nativeFixture(t)
	other := filepath.Join(t.TempDir(), "replacement")
	if err := os.Mkdir(other, 0700); err != nil {
		t.Fatal(err)
	}
	replacement := []byte("unverified replacement")
	if err := os.WriteFile(filepath.Join(other, "h0-md.exe"), replacement, 0600); err != nil {
		t.Fatal(err)
	}
	mask, _, err := windowsKernel32.NewProc("GetLogicalDrives").Call()
	if mask == 0 {
		t.Fatal(err)
	}
	drive := ""
	for letter := byte('Z'); letter >= 'T'; letter-- {
		if mask&(1<<uint(letter-'A')) == 0 {
			drive = fmt.Sprintf("%c:", letter)
			break
		}
	}
	if drive == "" {
		t.Fatal("no unused test drive letter")
	}
	subst := filepath.Join(os.Getenv("SystemRoot"), "System32", "subst.exe")
	call := func(args ...string) error {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, subst, args...)
		if out, e := cmd.CombinedOutput(); e != nil {
			return fmt.Errorf("subst %v: %w: %s", args, e, out)
		}
		return nil
	}
	removeMapping := func() error {
		name, e := syscall.UTF16PtrFromString(drive)
		if e != nil {
			return e
		}
		buf := make([]uint16, 32768)
		n, _, e := windowsKernel32.NewProc("QueryDosDeviceW").Call(uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		if n == 0 {
			if e == syscall.ERROR_FILE_NOT_FOUND {
				return nil
			}
			return e
		}
		raw := syscall.UTF16ToString(buf)
		target := strings.TrimPrefix(raw, `\??\`)
		if !strings.EqualFold(filepath.Clean(target), filepath.Clean(dir)) && !strings.EqualFold(filepath.Clean(target), filepath.Clean(other)) {
			return fmt.Errorf("test drive mapping changed outside owned fixtures; left untouched")
		}
		rawName, e := syscall.UTF16PtrFromString(raw)
		if e != nil {
			return e
		}
		// Remove only this exact raw target, even if another mapping races the cleanup.
		ok, _, e := windowsKernel32.NewProc("DefineDosDeviceW").Call(15, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(rawName)))
		if ok == 0 {
			return fmt.Errorf("remove exact owned mapping: %w", e)
		}
		return nil
	}
	defer func() {
		if e := removeMapping(); e != nil {
			t.Error(e)
		}
	}()
	// Cleanup is installed before the first mapping attempt, including timeout failures.
	if err := removeMapping(); err != nil {
		t.Fatal(err)
	} // absent-mapping control
	if err := call(drive, dir); err != nil {
		t.Fatal(err)
	}
	locked, e := lockNative(drive + `\h0-md.exe`)
	if e != nil {
		t.Fatal(e)
	}
	defer locked.Close()
	if !strings.HasPrefix(strings.ToLower(locked.Path), `\\?\volume{`) {
		t.Fatalf("launch path is not volume-stable: %q", locked.Path)
	}
	if e = removeMapping(); e != nil {
		t.Fatal(e)
	}
	if e = call(drive, other); e != nil {
		t.Fatal(e)
	}
	actual, e := os.ReadFile(drive + `\h0-md.exe`)
	if e != nil || string(actual) != string(replacement) {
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
}
