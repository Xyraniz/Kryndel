package kry

import (
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestDirectUnixMilliseconds(t *testing.T) {
	source := `fn timestamp() -> Int { return datetime_unix_ms() }
let first = timestamp()
let second = datetime_unix_ms()
println(first)
println(second)
println(second - first)
`
	before := time.Now().UnixMilli()
	out, err := runDirectFloatProgram(t, source)
	after := time.Now().UnixMilli()
	if err != nil {
		t.Fatalf("native clock failed: %v, %s", err, out)
	}
	lines := strings.Fields(string(out))
	if len(lines) != 3 {
		t.Fatalf("unexpected clock output %q", out)
	}
	values := make([]int64, 3)
	for i, line := range lines {
		values[i], err = strconv.ParseInt(line, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, value := range values[:2] {
		if value < before-1000 || value > after+1000 {
			t.Fatalf("timestamp %d outside host range [%d,%d]", value, before, after)
		}
	}
	if values[2] != values[1]-values[0] {
		t.Fatalf("timestamp difference mismatch: %v", values)
	}
}

func TestDirectDateTimeNow(t *testing.T) {
	source := `fn timestamp() -> String { return datetime_now() }
println(timestamp())
println(datetime_now())
`
	before := time.Now().UTC()
	out, err := runDirectFloatProgram(t, source)
	after := time.Now().UTC()
	if err != nil {
		t.Fatalf("native clock failed: %v, %s", err, out)
	}
	lines := strings.Fields(string(out))
	if len(lines) != 2 {
		t.Fatalf("unexpected clock output %q", out)
	}
	for _, line := range lines {
		parsed, err := time.Parse(time.RFC3339Nano, line)
		if err != nil {
			t.Fatalf("invalid RFC3339Nano %q: %v", line, err)
		}
		if parsed.Before(before.Add(-time.Second)) || parsed.After(after.Add(time.Second)) {
			t.Fatalf("timestamp %q outside host range", line)
		}
		if parsed.UTC().Format(time.RFC3339Nano) != line {
			t.Fatalf("noncanonical timestamp %q", line)
		}
	}
}
