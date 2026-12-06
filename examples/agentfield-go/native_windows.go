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

func lockNativeAncestors(path string) (result *verifiedNative, err error) {
	clean := filepath.Clean(path)
	volume := filepath.VolumeName(clean)
	if !filepath.IsAbs(path) || !strings.EqualFold(filepath.Ext(clean), ".exe") || len(volume) != 2 || volume[1] != ':' || !((volume[0] >= 'A' && volume[0] <= 'Z') || (volume[0] >= 'a' && volume[0] <= 'z')) {
		return nil, errors.New("native path must be an absolute Windows drive path ending in .exe")
	}
	rootName, e := syscall.UTF16PtrFromString(volume + `\`)
	if e != nil {
		return nil, e
	}
	driveType, _, _ := windowsKernel32.NewProc("GetDriveTypeW").Call(uintptr(unsafe.Pointer(rootName)))
	switch driveType {
	case 2, 3, 5, 6: // removable, fixed, CD-ROM, RAM disk; stable local GUID resolution is still required
	default:
		return nil, errors.New("native path must use an available local drive; remote mappings are rejected before verification")
	}
	parts := strings.Split(strings.TrimPrefix(clean, volume+`\`), `\`)
	for _, part := range parts {
		if part == "" || strings.Contains(part, ":") || strings.HasSuffix(part, ".") || strings.HasSuffix(part, " ") {
			return nil, errors.New("native path contains an unsupported component")
		}
	}
	return reserveAncestors(clean, volume+`\`, parts)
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
var finalPathName = windowsKernel32.NewProc("GetFinalPathNameByHandleW")

func resolveStableNativePath(path string) (string, error) {
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return "", err
	}
	// This attribute-only handle resolves identity; stable-path locks are acquired separately.
	h, err := syscall.CreateFile(name, 0x0080, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE|syscall.FILE_SHARE_DELETE, nil, syscall.OPEN_EXISTING, syscall.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return "", err
	}
	defer syscall.CloseHandle(h)
	var info syscall.ByHandleFileInformation
	if err = syscall.GetFileInformationByHandle(h, &info); err != nil {
		return "", err
	}
	if info.FileAttributes&(syscall.FILE_ATTRIBUTE_REPARSE_POINT|syscall.FILE_ATTRIBUTE_DIRECTORY) != 0 {
		return "", errors.New("native must be a regular executable")
	}
	buf := make([]uint16, 512)
	for {
		n, _, e := finalPathName.Call(uintptr(h), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 1) // VOLUME_NAME_GUID
		if n == 0 {
			return "", fmt.Errorf("resolve stable volume path: %w", e)
		}
		if n < uintptr(len(buf)) {
			return syscall.UTF16ToString(buf[:n]), nil
		}
		if n >= 32768 {
			return "", errors.New("stable native path is too long")
		}
		buf = make([]uint16, int(n)+1)
	}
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

func lockNative(path string) (result *verifiedNative, err error) {
	original, err := lockNativeAncestors(path)
	if err != nil {
		return nil, err
	}
	defer original.Close()
	stable, err := resolveStableNativePath(original.Path)
	if err != nil {
		return nil, err
	}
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
