package main

import (
	"encoding/binary"
	"fmt"
	"os"
	"strings"
	"syscall"
)

func acquire(path string) (*os.File, error) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	handle, err := syscall.CreateFile(p, syscall.GENERIC_WRITE, 0, nil, syscall.OPEN_ALWAYS, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(handle), path), nil
}

// NTFS junctions work without developer mode. The path buffer contains two
// NUL-terminated UTF-16 strings, with offsets and lengths measured in bytes.
func linkDir(target, path string) error {
	if strings.HasPrefix(target, "\\\\") {
		return fmt.Errorf("目录联接需要本地磁盘：%s", target)
	}
	substitute, err := syscall.UTF16FromString("\\??\\" + target)
	if err != nil {
		return err
	}
	display, err := syscall.UTF16FromString(target)
	if err != nil {
		return err
	}
	size := 16 + 2*(len(substitute)+len(display))
	if size > 16384 {
		return syscall.ENAMETOOLONG
	}
	buf := make([]byte, size)
	binary.LittleEndian.PutUint32(buf, 0xa0000003)
	put := func(offset, value int) { binary.LittleEndian.PutUint16(buf[offset:], uint16(value)) }
	put(4, size-8)
	put(10, 2*len(substitute)-2)
	put(12, 2*len(substitute))
	put(14, 2*len(display)-2)
	for i, c := range append(substitute, display...) {
		put(16+2*i, int(c))
	}
	if err = os.Mkdir(path, 0700); err != nil {
		return err
	}
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	handle, err := syscall.CreateFile(p, syscall.GENERIC_WRITE, 0, nil, syscall.OPEN_EXISTING, syscall.FILE_FLAG_OPEN_REPARSE_POINT|syscall.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return err
	}
	defer syscall.CloseHandle(handle)
	var returned uint32
	const setReparsePoint = 0x900a4
	return syscall.DeviceIoControl(handle, setReparsePoint, &buf[0], uint32(size), nil, 0, &returned, nil)
}
