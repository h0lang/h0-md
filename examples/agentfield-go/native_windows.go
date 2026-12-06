package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

// Deny replacement of the file and each directory in its path until the child exits.
// Reparse points and UNC/device paths are rejected rather than followed.
type verifiedNative struct {
	Path        string
	file        *os.File
	directories []syscall.Handle
}

// FILE_LIST_DIRECTORY participates in Windows sharing checks; attribute-only access does not.
const fileListDirectory = 0x0001

func (v *verifiedNative) Close() {
	if v.file != nil {
		v.file.Close()
		v.file = nil
	}
	for i := len(v.directories) - 1; i >= 0; i-- {
		syscall.CloseHandle(v.directories[i])
	}
	v.directories = nil
}

func parseNativeDrive(path string) (string, string, error) {
	clean := filepath.Clean(path)
	volume := filepath.VolumeName(clean)
	if !filepath.IsAbs(path) || !strings.EqualFold(filepath.Ext(clean), ".exe") || len(volume) != 2 || volume[1] != ':' || !((volume[0] >= 'A' && volume[0] <= 'Z') || (volume[0] >= 'a' && volume[0] <= 'z')) {
		return "", "", errors.New("native path must be an absolute Windows drive path ending in .exe")
	}
	suffix := strings.TrimPrefix(clean, volume+`\`)
	for _, part := range strings.Split(suffix, `\`) {
		if part == "" || strings.Contains(part, ":") || strings.HasSuffix(part, ".") || strings.HasSuffix(part, " ") {
			return "", "", errors.New("native path contains an unsupported component")
		}
	}
	return volume, suffix, nil
}

func lockNativeAncestors(path string) (*verifiedNative, error) {
	stable, err := resolveNativeVolumePath(path)
	if err != nil {
		return nil, err
	}
	return lockVolumeAncestors(stable)
}

func reserveAncestors(clean, root string, parts []string) (result *verifiedNative, err error) {
	v := &verifiedNative{Path: clean}
	defer func() {
		if err != nil {
			v.Close()
		}
	}()
	current := root
	for i := 0; i < len(parts); i++ {
		name, e := syscall.UTF16PtrFromString(current)
		if e != nil {
			return nil, e
		}
		h, e := syscall.CreateFile(name, fileListDirectory, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE, nil, syscall.OPEN_EXISTING, syscall.FILE_FLAG_BACKUP_SEMANTICS|syscall.FILE_FLAG_OPEN_REPARSE_POINT, 0)
		if e != nil {
			return nil, e
		}
		v.directories = append(v.directories, h)
		var info syscall.ByHandleFileInformation
		if e = syscall.GetFileInformationByHandle(h, &info); e != nil {
			return nil, e
		}
		if info.FileAttributes&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0 || info.FileAttributes&syscall.FILE_ATTRIBUTE_DIRECTORY == 0 {
			return nil, errors.New("native ancestors must be ordinary directories, not reparse points")
		}
		if i < len(parts)-1 {
			current += parts[i] + `\`
		}
	}
	return v, nil
}

var windowsKernel32 = syscall.NewLazyDLL("kernel32.dll")

// Namespace queries and local volume enumeration occur before any pathname traversal.
func queryDeviceTarget(device string) (string, error) {
	name, err := syscall.UTF16PtrFromString(device)
	if err != nil {
		return "", err
	}
	buf := make([]uint16, 32768)
	n, _, e := windowsKernel32.NewProc("QueryDosDeviceW").Call(uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return "", fmt.Errorf("query device mapping: %w", e)
	}
	return syscall.UTF16ToString(buf), nil
}

func resolveNativeVolumePath(path string) (string, error) {
	device, suffix, err := parseNativeDrive(path)
	if err != nil {
		return "", err
	}
	seen := map[string]bool{}
	for depth := 0; depth < 32; depth++ {
		key := strings.ToUpper(device)
		if seen[key] {
			return "", errors.New("cyclic native drive alias")
		}
		seen[key] = true
		target, e := queryDeviceTarget(device)
		if e != nil {
			return "", e
		}
		if strings.HasPrefix(target, `\??\`) {
			alias := strings.TrimPrefix(target, `\??\`)
			cut := strings.Index(alias, `\`)
			if cut < 0 {
				return "", errors.New("unsupported native drive alias")
			}
			next := alias[:cut]
			driveName := len(next) == 2 && next[1] == ':' && ((next[0] >= 'A' && next[0] <= 'Z') || (next[0] >= 'a' && next[0] <= 'z'))
			volumeName := strings.HasPrefix(next, "Volume{") && strings.HasSuffix(next, "}")
			if !driveName && !volumeName {
				return "", errors.New("native alias does not name a local drive or volume")
			}
			suffix = nativeRelativeJoin(alias[cut+1:], suffix)
			device = next
			continue
		}
		return localVolumePath(target, suffix)
	}
	return "", errors.New("native drive alias chain is too deep")
}

func nativeRelativeJoin(parts ...string) string {
	nonempty := []string{}
	for _, part := range parts {
		part = strings.Trim(part, `\`)
		if part != "" {
			nonempty = append(nonempty, part)
		}
	}
	return strings.TrimPrefix(filepath.Clean(`\`+strings.Join(nonempty, `\`)), `\`)
}

func localVolumePath(target, suffix string) (string, error) {
	buf := make([]uint16, 1024)
	h, _, e := windowsKernel32.NewProc("FindFirstVolumeW").Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if h == ^uintptr(0) {
		return "", fmt.Errorf("enumerate local volumes: %w", e)
	}
	defer windowsKernel32.NewProc("FindVolumeClose").Call(h)
	for {
		root := syscall.UTF16ToString(buf)
		if strings.HasPrefix(root, `\\?\Volume{`) && strings.HasSuffix(root, `\`) {
			name := strings.TrimSuffix(strings.TrimPrefix(root, `\\?\`), `\`)
			physical, err := queryDeviceTarget(name)
			if err == nil && (target == physical || strings.HasPrefix(target, physical+`\`)) {
				rootName, err := syscall.UTF16PtrFromString(root)
				if err != nil {
					return "", err
				}
				kind, _, _ := windowsKernel32.NewProc("GetDriveTypeW").Call(uintptr(unsafe.Pointer(rootName)))
				if kind != 2 && kind != 3 && kind != 5 && kind != 6 {
					return "", errors.New("native volume is not an available local volume")
				}
				extra := strings.TrimPrefix(target[len(physical):], `\`)
				relative := nativeRelativeJoin(extra, suffix)
				return root + relative, nil
			}
		}
		ok, _, nextErr := windowsKernel32.NewProc("FindNextVolumeW").Call(h, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		if ok == 0 {
			if nextErr != syscall.ERROR_NO_MORE_FILES {
				return "", fmt.Errorf("enumerate next local volume: %w", nextErr)
			}
			break
		}
	}
	return "", errors.New("native mapping is not an enumerated local volume; no drive path was traversed")
}

func lockVolumeAncestors(path string) (*verifiedNative, error) {
	const prefix = `\\?\Volume{`
	end := strings.Index(path, `}\`)
	if !strings.HasPrefix(strings.ToLower(path), strings.ToLower(prefix)) || end != len(prefix)+36 || !strings.HasSuffix(strings.ToLower(path), ".exe") {
		return nil, errors.New("native must resolve to a local volume GUID path")
	}
	guid := strings.ReplaceAll(path[len(prefix):end], "-", "")
	bytes, e := hex.DecodeString(guid)
	if e != nil || len(bytes) != 16 {
		return nil, errors.New("invalid native volume GUID")
	}
	parts := strings.Split(path[end+2:], `\`)
	for _, part := range parts {
		if part == "" || strings.Contains(part, ":") || part == "." || part == ".." {
			return nil, errors.New("invalid stable native path")
		}
	}
	return reserveAncestors(path, path[:end+2], parts)
}

func lockNative(path string) (*verifiedNative, error) {
	stable, err := resolveNativeVolumePath(path)
	if err != nil {
		return nil, err
	}
	return lockResolvedNative(stable)
}

func lockResolvedNative(stable string) (result *verifiedNative, err error) {
	v, err := lockVolumeAncestors(stable)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			v.Close()
		}
	}()
	clean := v.Path
	name, e := syscall.UTF16PtrFromString(clean)
	if e != nil {
		return nil, e
	}
	h, e := syscall.CreateFile(name, syscall.GENERIC_READ, syscall.FILE_SHARE_READ, nil, syscall.OPEN_EXISTING, syscall.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if e != nil {
		return nil, e
	}
	v.file = os.NewFile(uintptr(h), clean)
	if v.file == nil {
		syscall.CloseHandle(h)
		return nil, errors.New("cannot retain native file handle")
	}
	var info syscall.ByHandleFileInformation
	if e = syscall.GetFileInformationByHandle(h, &info); e != nil {
		return nil, e
	}
	if info.FileAttributes&(syscall.FILE_ATTRIBUTE_REPARSE_POINT|syscall.FILE_ATTRIBUTE_DIRECTORY) != 0 || info.FileSizeHigh != 0 || info.FileSizeLow != 160256 {
		return nil, errors.New("native must be the pinned regular executable")
	}
	data, e := io.ReadAll(io.LimitReader(v.file, 160257))
	if e != nil {
		return nil, e
	}
	sum := sha256.Sum256(data)
	if len(data) != 160256 || hex.EncodeToString(sum[:]) != nativeSHA {
		return nil, errors.New("native size or checksum differs")
	}
	return v, nil
}
