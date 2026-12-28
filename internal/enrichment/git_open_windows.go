package enrichment

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Query the DOS mapping without opening a potentially remote path. Only allow
// a local disk volume, then use its NT name directly so drive remapping cannot
// redirect the open. Reject UNC, devices, stream names and reserved components.
func diskPath(path string) (string, error) {
	path = filepath.Clean(path)
	if len(path) < 4 || path[1] != ':' || path[2] != '\\' || !filepath.IsLocal(path[3:]) {
		return "", os.ErrInvalid
	}
	drive, err := windows.UTF16PtrFromString(path[:2])
	if err != nil {
		return "", err
	}
	var mapping [1024]uint16
	if _, err := windows.QueryDosDevice(drive, &mapping[0], uint32(len(mapping))); err != nil {
		return "", os.ErrInvalid
	}
	device := windows.UTF16ToString(mapping[:])
	if !localDevice(device) {
		return "", os.ErrInvalid
	}
	return device + path[2:], nil
}

func localDevice(device string) bool {
	id, ok := strings.CutPrefix(device, `\Device\HarddiskVolume`)
	return ok && id != "" && strings.Trim(id, "0123456789") == ""
}

func openGitPath(path string) (*os.File, error) {
	name, err := diskPath(path)
	if err != nil {
		return nil, err
	}
	nt, err := windows.NewNTUnicodeString(name)
	if err != nil {
		return nil, err
	}
	// Fail closed on any intermediate reparse point. Open the leaf itself
	// without resolving it, and reject reparse points and offline placeholders.
	attrs := windows.OBJECT_ATTRIBUTES{ObjectName: nt, Attributes: windows.OBJ_CASE_INSENSITIVE | windows.OBJ_DONT_REPARSE}
	attrs.Length = uint32(unsafe.Sizeof(attrs))
	const share = windows.FILE_SHARE_READ | windows.FILE_SHARE_WRITE | windows.FILE_SHARE_DELETE
	const flags = windows.FILE_SYNCHRONOUS_IO_NONALERT | windows.FILE_OPEN_REPARSE_POINT | windows.FILE_OPEN_NO_RECALL
	var h windows.Handle
	err = windows.NtCreateFile(&h, windows.FILE_GENERIC_READ, &attrs, &windows.IO_STATUS_BLOCK{}, nil, windows.FILE_ATTRIBUTE_NORMAL, share, windows.FILE_OPEN, flags, 0, 0)
	if errors.Is(err, windows.STATUS_OBJECT_NAME_NOT_FOUND) {
		return nil, os.ErrNotExist
	}
	if err != nil {
		return nil, err
	}
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &info); err != nil || info.FileAttributes&(windows.FILE_ATTRIBUTE_REPARSE_POINT|windows.FILE_ATTRIBUTE_OFFLINE) != 0 {
		_ = windows.CloseHandle(h)
		return nil, os.ErrInvalid
	}
	return os.NewFile(uintptr(h), path), nil
}
