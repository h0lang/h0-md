package main

import (
	"context"
	"encoding/binary"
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

func replaceDestinationPOSIX(source, target string) error {
	return replaceDestinationVia(source, target, false)
}
func replaceDestinationNT(source, target string) error {
	return replaceDestinationVia(source, target, true)
}
func replaceDestinationVia(source, target string, native bool) error {
	name, e := syscall.UTF16PtrFromString(source)
	if e != nil {
		return e
	}
	h, e := syscall.CreateFile(name, 0x00010000, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE|syscall.FILE_SHARE_DELETE, nil, syscall.OPEN_EXISTING, 0, 0)
	if e != nil {
		return e
	}
	defer syscall.CloseHandle(h)
	if native {
		target = `\??\` + target
	}
	wide, e := syscall.UTF16FromString(target)
	if e != nil {
		return e
	}
	wide = wide[:len(wide)-1]
	data := make([]byte, 20+2*len(wide))        // x64 FILE_RENAME_INFO: flags, aligned HANDLE, length, UTF-16 path
	binary.LittleEndian.PutUint32(data[0:4], 3) // REPLACE_IF_EXISTS | POSIX_SEMANTICS
	binary.LittleEndian.PutUint32(data[16:20], uint32(2*len(wide)))
	for i, c := range wide {
		binary.LittleEndian.PutUint16(data[20+2*i:], c)
	}
	if native {
		dll := syscall.NewLazyDLL("ntdll.dll")
		var statusBlock [2]uintptr
		status, _, _ := dll.NewProc("NtSetInformationFile").Call(uintptr(h), uintptr(unsafe.Pointer(&statusBlock[0])), uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)), 65)
		if uint32(status) != 0 {
			if int32(status) < 0 {
				code, _, _ := dll.NewProc("RtlNtStatusToDosError").Call(uintptr(uint32(status)))
				return syscall.Errno(code)
			}
			return fmt.Errorf("unexpected rename NTSTATUS %#x", uint32(status))
		}
		return nil
	}
	ok, _, e := windowsKernel32.NewProc("SetFileInformationByHandle").Call(uintptr(h), 22, uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)))
	if ok == 0 {
		return e
	}
	return nil
}

func destinationReplacementControl(t *testing.T, replace func(string, string) error) {
	dir, path := nativeFixture(t)
	original, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	replacement := filepath.Join(dir, "replacement.exe")
	writeReplacement := func() {
		if e := os.WriteFile(replacement, []byte("replacement target"), 0600); e != nil {
			t.Fatal(e)
		}
	}
	assertReplaced := func() {
		data, err := os.ReadFile(path)
		if err != nil || string(data) != "replacement target" {
			t.Fatalf("destination was not actually replaced: %v", err)
		}
		if _, err = os.Stat(replacement); !os.IsNotExist(err) {
			t.Fatalf("source entry was not moved: %v", err)
		}
	}
	writeReplacement()
	if e = replace(replacement, path); e != nil {
		t.Fatalf("unlocked destination control: %v", e)
	}
	assertReplaced()
	if e = os.WriteFile(path, original, 0600); e != nil {
		t.Fatal(e)
	}
	// Establish that the operation supports replacing a destination with an existing permissive handle.
	name, e := syscall.UTF16PtrFromString(path)
	if e != nil {
		t.Fatal(e)
	}
	permissive, e := syscall.CreateFile(name, syscall.GENERIC_READ, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE|syscall.FILE_SHARE_DELETE, nil, syscall.OPEN_EXISTING, 0, 0)
	if e != nil {
		t.Fatal(e)
	}
	writeReplacement()
	e = replace(replacement, path)
	oldBytes := make([]byte, len(original))
	var readCount uint32
	readErr := syscall.ReadFile(permissive, oldBytes, &readCount, nil)
	syscall.CloseHandle(permissive)
	if e != nil {
		t.Fatalf("POSIX replacement with delete-shared target control: %v", e)
	}
	assertReplaced()
	if readErr != nil || int(readCount) != len(original) || string(oldBytes) != string(original) {
		t.Fatalf("replaced open handle no longer reads original bytes: %v", readErr)
	}
	if e = os.WriteFile(path, original, 0600); e != nil {
		t.Fatal(e)
	}
	locked, e := lockNative(path)
	if e != nil {
		t.Fatal(e)
	}
	defer locked.Close()
	writeReplacement()
	e = replace(replacement, path)
	if e == nil {
		t.Fatal("POSIX destination replacement bypassed the verified handle")
	}
	t.Logf("POSIX target replacement controls succeeded unlocked and with a delete-shared handle; verified handle rejected replacement with Windows error %d", e)
	if e != syscall.Errno(32) && e != syscall.Errno(5) {
		t.Fatalf("unexpected locked replacement rejection: %v", e)
	}
	data, e := os.ReadFile(path)
	if e != nil || string(data) != string(original) {
		t.Fatalf("verified destination changed: %v", e)
	}
	locked.Close()
	if e = replace(replacement, path); e != nil {
		t.Fatalf("destination replacement remained blocked after close: %v", e)
	}
}

func TestPOSIXDestinationReplacement(t *testing.T) {
	t.Run("Win32", func(t *testing.T) { destinationReplacementControl(t, replaceDestinationPOSIX) })
	t.Run("NativeNT", func(t *testing.T) { destinationReplacementControl(t, replaceDestinationNT) })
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
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, locked.Path)
	cmd.Stdin = strings.NewReader("# stable\n")
	cmd.Env = []string{"SystemRoot=" + os.Getenv("SystemRoot"), "WINDIR=" + os.Getenv("WINDIR"), "TEMP=" + os.Getenv("TEMP"), "TMP=" + os.Getenv("TMP")}
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, e := cmd.CombinedOutput()
	if e != nil || string(out) != "<h1>stable</h1>\n" {
		t.Fatalf("verified launch after drive remap: %v; context=%v; output=%q", e, ctx.Err(), out)
	}
	// No child defer owns the mapping: run.py cleans it after this entire command tree exits.
}

// Exercise changing a previously checked ancestor in place, before its child is locked.
func junctionControl(path, target string, remove bool) error {
	name, e := syscall.UTF16PtrFromString(path)
	if e != nil {
		return e
	}
	h, e := syscall.CreateFile(name, syscall.GENERIC_WRITE, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE|syscall.FILE_SHARE_DELETE, nil, syscall.OPEN_EXISTING, syscall.FILE_FLAG_BACKUP_SEMANTICS|syscall.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if e != nil {
		return e
	}
	defer syscall.CloseHandle(h)
	data := make([]byte, 8)
	binary.LittleEndian.PutUint32(data, 0xA0000003)
	code := uint32(0x000900AC)
	if !remove {
		code = 0x000900A4
		sub, e := syscall.UTF16FromString(`\??\` + target)
		if e != nil {
			return e
		}
		display, e := syscall.UTF16FromString(target)
		if e != nil {
			return e
		}
		data = make([]byte, 16+2*(len(sub)+len(display)))
		binary.LittleEndian.PutUint32(data, 0xA0000003)
		binary.LittleEndian.PutUint16(data[4:], uint16(len(data)-8))
		binary.LittleEndian.PutUint16(data[10:], uint16(2*(len(sub)-1)))
		binary.LittleEndian.PutUint16(data[12:], uint16(2*len(sub)))
		binary.LittleEndian.PutUint16(data[14:], uint16(2*(len(display)-1)))
		for i, v := range append(sub, display...) {
			binary.LittleEndian.PutUint16(data[16+2*i:], v)
		}
	}
	var returned uint32
	return syscall.DeviceIoControl(h, code, &data[0], uint32(len(data)), nil, 0, &returned, nil)
}
func TestCheckedAncestorCannotBecomeJunction(t *testing.T) {
	root := t.TempDir()
	ancestor := filepath.Join(root, "checked")
	child := filepath.Join(ancestor, "child")
	moved := filepath.Join(root, "moved")
	target := filepath.Join(root, "alternate")
	for _, dir := range []string{child, target} {
		if e := os.MkdirAll(dir, 0700); e != nil {
			t.Fatal(e)
		}
	}
	if e := os.WriteFile(filepath.Join(target, "marker"), []byte("alternate"), 0600); e != nil {
		t.Fatal(e)
	}
	transition := func() {
		if e := os.Rename(child, moved); e != nil {
			t.Fatal(e)
		}
		if e := junctionControl(ancestor, target, false); e != nil {
			t.Fatal("unlocked junction transition failed", e)
		}
		if b, e := os.ReadFile(filepath.Join(ancestor, "marker")); e != nil || string(b) != "alternate" {
			t.Fatal("junction did not retarget traversal", e)
		}
		if e := junctionControl(ancestor, "", true); e != nil {
			t.Fatal(e)
		}
		if e := os.Rename(moved, child); e != nil {
			t.Fatal(e)
		}
	}
	transition()
	// Stop exactly after checking this ancestor, before any child-directory handle exists.
	locked, e := reserveAncestors(filepath.Join(child, "h0-md.exe"), ancestor+`\`, []string{"child"})
	if e != nil {
		t.Fatal(e)
	}
	defer locked.Close()
	if e = os.Rename(child, moved); e != nil {
		t.Fatal("child move control failed", e)
	}
	e = junctionControl(ancestor, target, false)
	if e == nil {
		junctionControl(ancestor, "", true)
		t.Fatal("checked ancestor accepted in-place junction mutation")
	}
	if e != syscall.Errno(32) && e != syscall.Errno(5) {
		t.Fatal("unexpected mutation rejection", e)
	}
	t.Logf("in-place junction mutation denied with Windows error %d after child moved out", e)
	locked.Close()
	if e = os.Rename(moved, child); e != nil {
		t.Fatal(e)
	}
	transition()
}
