package kry

import (
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestRestrictedSandboxStaysInsideDuringSymlinkSwaps(t *testing.T) {
	root := t.TempDir()
	inside := filepath.Join(root, "inside")
	outside := filepath.Join(root, "outside")
	slot := filepath.Join(inside, "slot")
	if err := os.MkdirAll(slot, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(outside, 0o700); err != nil {
		t.Fatal(err)
	}
	for path, data := range map[string]string{
		filepath.Join(slot, "value"):       "inside",
		filepath.Join(outside, "value"):    "outside",
		filepath.Join(outside, "sentinel"): "keep",
	} {
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	probe := filepath.Join(inside, "symlink-probe")
	if err := os.Symlink(outside, probe); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := os.Remove(probe); err != nil {
		t.Fatal(err)
	}
	sandbox := Sandbox{Root: inside, Restricted: true}
	var stop, escaped atomic.Bool
	var workers sync.WaitGroup
	for index := 0; index < 4; index++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for !stop.Load() {
				if data, err := sandbox.ReadLimited("slot/value", 64); err == nil && string(data) == "outside" {
					escaped.Store(true)
					return
				}
				_ = sandbox.Remove("slot/sentinel")
			}
		}()
	}
	parked := filepath.Join(inside, "parked")
	deadline := time.Now().Add(1500 * time.Millisecond)
	swaps := 0
	for time.Now().Before(deadline) && !escaped.Load() {
		if err := os.Rename(slot, parked); err != nil {
			continue
		}
		if err := os.Symlink(outside, slot); err == nil {
			swaps++
			runtime.Gosched()
			_ = os.Remove(slot)
		}
		err := os.Rename(parked, slot)
		for retry := 0; err != nil && retry < 100; retry++ {
			time.Sleep(time.Millisecond)
			err = os.Rename(parked, slot)
		}
		if err != nil {
			stop.Store(true)
			workers.Wait()
			_ = os.Remove(slot)
			if err := os.Rename(parked, slot); err != nil {
				t.Fatal(err)
			}
			break
		}
	}
	stop.Store(true)
	workers.Wait()
	if escaped.Load() {
		t.Fatal("restricted read escaped through a swapped symlink")
	}
	if swaps == 0 {
		t.Skip("the filesystem did not permit a directory swap during this run")
	}
	if data, err := os.ReadFile(filepath.Join(outside, "sentinel")); err != nil || string(data) != "keep" {
		t.Fatalf("outside sentinel changed: %q, %v", data, err)
	}
}
