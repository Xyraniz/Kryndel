package main

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows/registry"
)

func TestAddPathToRegistryPreservesLongUnexpandedValue(t *testing.T) {
	name := fmt.Sprintf(`Software\KryndelInstallerTest-%d-%d`, os.Getpid(), time.Now().UnixNano())
	key, _, err := registry.CreateKey(registry.CURRENT_USER, name, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	defer registry.DeleteKey(registry.CURRENT_USER, name)
	defer key.Close()
	initial := `%LOCALAPPDATA%\Programs;` + strings.Repeat(`C:\tools;`, 180)
	if err := key.SetExpandStringValue("Path", initial); err != nil {
		t.Fatal(err)
	}
	entry := `C:\Kryndel\bin`
	if changed, err := addPathToRegistry(key, entry); err != nil || !changed {
		t.Fatalf("add PATH entry: changed=%t err=%v", changed, err)
	}
	got, valueType, err := key.GetStringValue("Path")
	if err != nil || valueType != registry.EXPAND_SZ || got != initial+entry {
		t.Fatalf("PATH was altered or truncated: type=%d length=%d err=%v", valueType, len(got), err)
	}
	if changed, err := addPathToRegistry(key, strings.ToLower(entry)); err != nil || changed {
		t.Fatalf("duplicate PATH entry: changed=%t err=%v", changed, err)
	}
}
