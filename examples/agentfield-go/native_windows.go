package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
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
	parts := strings.Split(strings.TrimPrefix(clean, volume+`\`), `\`)
	for _, part := range parts {
		if part == "" || strings.Contains(part, ":") || strings.HasSuffix(part, ".") || strings.HasSuffix(part, " ") {
			return nil, errors.New("native path contains an unsupported component")
		}
	}
	v := &verifiedNative{Path: clean}
	defer func() {
		if err != nil {
			v.Close()
		}
	}()
	current := volume + `\`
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
			current = filepath.Join(current, parts[i])
		}
	}
	return v, nil
}

func lockNative(path string) (result *verifiedNative, err error) {
	v, err := lockNativeAncestors(path)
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
