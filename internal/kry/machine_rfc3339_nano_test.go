package kry

import (
	"encoding/binary"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// Exercise the formatter with fixed dates, including dates before the Unix epoch.
func TestRFC3339NanoFormatter(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("requires Linux amd64")
	}
	var dates []time.Time
	for _, year := range []int{0, 1, 4, 100, 400, 1600, 1900, 1969, 1970, 2000, 2100, 2400, 9999} {
		for _, day := range []int{28, 29, 30, 31} {
			dates = append(dates, time.Date(year, time.February, day, 0, 0, 0, 0, time.UTC))
		}
		for _, month := range []time.Month{time.January, time.February, time.March, time.December} {
			for _, ns := range []int{0, 1, 100, 1000000, 123456789, 999999999} {
				dates = append(dates, time.Date(year, month, 28, 23, 59, 59, ns, time.UTC))
			}
		}
	}
	rng := rand.New(rand.NewSource(42))
	for i := 0; i < 200; i++ {
		dates = append(dates, time.Date(rng.Intn(9999), time.Month(rng.Intn(12)+1), rng.Intn(28)+1, rng.Intn(24), rng.Intn(60), rng.Intn(60), rng.Intn(1000000000), time.UTC))
	}
	var code []byte
	var calls []int
	var expected strings.Builder
	append64 := func(v uint64) { var b [8]byte; binary.LittleEndian.PutUint64(b[:], v); code = append(code, b[:]...) }
	for _, date := range dates {
		code = append(code, 0x48, 0xbf)
		append64(uint64(date.Unix()))
		code = append(code, 0x48, 0xbe)
		append64(uint64(date.Nanosecond()))
		code = append(code, 0xe8, 0, 0, 0, 0)
		calls = append(calls, len(code)-4)
		// The allocator stub returns the source pointer and leaves its length in RDX.
		code = append(code, 0x48, 0x89, 0xc6, 0xb8, 1, 0, 0, 0, 0xbf, 1, 0, 0, 0, 0x0f, 0x05,
			0x6a, 10, 0x48, 0x89, 0xe6, 0xba, 1, 0, 0, 0, 0xb8, 1, 0, 0, 0, 0xbf, 1, 0, 0, 0, 0x0f, 0x05, 0x48, 0x83, 0xc4, 8)
		expected.WriteString(date.Format(time.RFC3339Nano))
		expected.WriteByte('\n')
	}
	code = append(code, 0x31, 0xff, 0xb8, 60, 0, 0, 0, 0x0f, 0x05)
	worker := len(code)
	code = append(code, rfc3339NanoMachineCode[:]...)
	stub := len(code)
	code = append(code, 0x48, 0x89, 0xf2, 0x48, 0x89, 0xf8, 0xc3)
	patch := func(offset, target int) {
		binary.LittleEndian.PutUint32(code[offset:offset+4], uint32(int32(target-offset-4)))
	}
	for _, call := range calls {
		patch(call, worker)
	}
	for _, fixup := range rfc3339NanoFixups {
		patch(worker+fixup.offset, stub)
	}
	path := filepath.Join(t.TempDir(), "formatter")
	if err := os.WriteFile(path, emitELF64CodeData(code, nil), 0o700); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(path).Output()
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != expected.String() {
		got, want := strings.Split(string(out), "\n"), strings.Split(expected.String(), "\n")
		for i := 0; i < len(got) && i < len(want); i++ {
			if got[i] != want[i] {
				t.Fatalf("date %d: got %q, want %q", i, got[i], want[i])
			}
		}
		t.Fatalf("formatter output length %d, want %d", len(out), expected.Len())
	}
}
