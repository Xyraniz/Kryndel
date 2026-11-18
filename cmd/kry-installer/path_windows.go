package main

import (
	"errors"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func addToUserPath(entry string) error {
	key, _, err := registry.CreateKey(registry.CURRENT_USER, `Environment`, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	changed, err := addPathToRegistry(key, entry)
	if err != nil || !changed {
		return err
	}
	environment, err := windows.UTF16PtrFromString("Environment")
	if err == nil {
		var result uintptr
		windows.NewLazySystemDLL("user32.dll").NewProc("SendMessageTimeoutW").Call(
			0xffff, 0x001a, 0, uintptr(unsafe.Pointer(environment)), 0x0002, 5000, uintptr(unsafe.Pointer(&result)),
		)
	}
	return nil
}

func addPathToRegistry(key registry.Key, entry string) (bool, error) {
	path, valueType, err := key.GetStringValue("Path")
	if errors.Is(err, registry.ErrNotExist) {
		valueType = registry.EXPAND_SZ
	} else if err != nil {
		return false, err
	}
	if pathContains(path, entry) {
		return false, nil
	}
	if path != "" && !strings.HasSuffix(path, ";") {
		path += ";"
	}
	path += entry
	if valueType == registry.SZ {
		err = key.SetStringValue("Path", path)
	} else {
		err = key.SetExpandStringValue("Path", path)
	}
	return err == nil, err
}
