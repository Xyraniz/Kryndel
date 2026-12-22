//go:build linux && amd64

package kry

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
	"unsafe"
)

func TestDirectELFStringAndArrayAllocationFallback(t *testing.T) {
	const executableEnv = "KRY_TEST_ELF_NO_BRK_PATH"
	if executable := os.Getenv(executableEnv); executable != "" {
		// Restrict only this subprocess and its exec'd ELF. Deny brk while
		// allowing mmap so the generated runtime must use its fallback.
		runtime.LockOSThread()
		filters := []syscall.SockFilter{
			{Code: 0x20, K: 0},                      // load syscall number
			{Code: 0x15, Jf: 1, K: syscall.SYS_BRK}, // brk?
			{Code: 0x06, K: 0x00050000 | uint32(syscall.EPERM)},
			{Code: 0x06, K: 0x7fff0000}, // allow other syscalls
		}
		program := syscall.SockFprog{Len: uint16(len(filters)), Filter: &filters[0]}
		if _, _, err := syscall.RawSyscall6(syscall.SYS_PRCTL, 38, 1, 0, 0, 0, 0); err != 0 {
			os.Exit(77)
		}
		if _, _, err := syscall.RawSyscall6(syscall.SYS_PRCTL, 22, 2, uintptr(unsafe.Pointer(&program)), 0, 0, 0); err != 0 {
			os.Exit(77)
		}
		runtime.KeepAlive(filters)
		if err := syscall.Exec(executable, []string{executable}, os.Environ()); err != nil {
			t.Fatal(err)
		}
		return
	}
	for _, fixture := range []struct{ name, source, output string }{
		{"string", `let mut value: Int = 120
while value < 123 { value = value + 1 }
			println("value-" + str(value))`, "value-123\n"},
		{"array", `let values: Array[Int] = [4, -2, 7]
let reversed: Array[Int] = array_reverse(values)
println(reversed[0])
println(values[0])
println("sum-" + str(array_sum(reversed)))`, "7\n4\nsum-9\n"},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			program, checker := testProgram(t, fixture.source)
			image, err := BuildDirectELF(program, checker, NativeTarget{OS: "linux", Arch: "amd64"})
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Contains(image, []byte{0xb8, 0x0c, 0, 0, 0, 0x0f, 0x05}) {
				t.Fatal("test image does not contain the brk allocation path")
			}
			executable := filepath.Join(t.TempDir(), "direct-allocator")
			if err := os.WriteFile(executable, image, 0o700); err != nil {
				t.Fatal(err)
			}
			testExecutable, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			command := exec.Command(testExecutable, "-test.run=^TestDirectELFStringAndArrayAllocationFallback$")
			command.Env = append(os.Environ(), executableEnv+"="+executable)
			output, err := command.CombinedOutput()
			var exitErr *exec.ExitError
			if errors.As(err, &exitErr) && exitErr.ExitCode() == 77 {
				t.Skip("seccomp filtering is unavailable")
			}
			if err != nil || string(output) != fixture.output {
				t.Fatalf("ELF with brk denied: output=%q error=%v", output, err)
			}
		})
	}
}
