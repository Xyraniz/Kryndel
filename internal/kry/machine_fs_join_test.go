package kry

import (
	"fmt"
	"math/rand"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

func TestDirectELFFSJoinPathMatchesInterpreter(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("generated ELF execution requires Linux/amd64")
	}
	var source strings.Builder
	cases := [][]string{
		{"", ""}, {"/"}, {"///", "..", "a"}, {"a", "/b", "..", "c"},
		{"a/../..", "..", "x"}, {".", ".", ".."}, {"a//b/", "./c", "../d"},
		{"../../a", "../..", "b"}, {"é/中", "../🙂"}, {"a\x00b", "c"},
	}
	rng := rand.New(rand.NewSource(42))
	parts := []string{"", ".", "..", "/", "//", "a", "b/", "/c", "é", "中", "x/../y", "../", "./", "..."}
	for i := 0; i < 150; i++ {
		c := make([]string, 1+rng.Intn(6))
		for j := range c {
			c[j] = parts[rng.Intn(len(parts))]
		}
		cases = append(cases, c)
	}
	for _, c := range cases {
		fmt.Fprintf(&source, "println(fs_join_path(%s, [", strconv.Quote(c[0]))
		for i, p := range c[1:] {
			if i > 0 {
				source.WriteByte(',')
			}
			source.WriteString(strconv.Quote(p))
		}
		source.WriteString("]))\n")
	}
	limits := DefaultLimits()
	limits.MaxOutputBytes = 1 << 20
	assertDirectKIRMatchesInterpreter(t, source.String(), "fs-join-path", limits)
}

func TestDirectPEFSJoinPathMatchesInterpreter(t *testing.T) {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		t.Skip("generated PE execution requires Windows/amd64")
	}
	cases := [][]string{
		{"", ""}, {"/"}, {"C:"}, {"C:", "file"}, {"C:", "/file"},
		{"/\\", "\\éshare", "", ""},
		{"C:/a", "../b"}, {"C:foo", "..", "bar"}, {"//host/share", "..", "x"},
		{`\\?\C:\a\..\b`}, {`\\?\UNC\host\share\a`, "..", "b"},
		{`\\?`}, {`\\.`}, {`\??`}, {`\\?\`}, {`\\?\UNC`}, {`\\?\UNC\`},
		{`\??\C:\x`}, {"/", "??", "C:", "x"}, {"a/../c:", "x"},
		{"foo:bar"}, {"foo:bar/", "."}, {"é/中", "../🙂"}, {"a\x00b", "c"},
	}
	rng := rand.New(rand.NewSource(91))
	parts := []string{"", ".", "..", "/", "//", `\`, `\\`, "a", "b/", "/c", "é", "中", "x/../y", "../", "./", "...", "C:", "d:foo", "foo:bar", "??", "UNC", "host", "share"}
	for i := 0; i < 180; i++ {
		c := make([]string, 1+rng.Intn(6))
		for j := range c {
			c[j] = parts[rng.Intn(len(parts))]
		}
		cases = append(cases, c)
	}
	alphabet := []byte("ab.:?/\\\\")
	for i := 0; i < 500; i++ {
		var c []string
		for j, count := 0, 1+rng.Intn(4); j < count; j++ {
			p := make([]byte, rng.Intn(15))
			for k := range p {
				p[k] = alphabet[rng.Intn(len(alphabet))]
			}
			c = append(c, string(p))
		}
		cases = append(cases, c)
	}
	var source strings.Builder
	for _, c := range cases {
		fmt.Fprintf(&source, "println(fs_join_path(%s, [", strconv.Quote(c[0]))
		for i, p := range c[1:] {
			if i > 0 {
				source.WriteByte(',')
			}
			source.WriteString(strconv.Quote(p))
		}
		source.WriteString("]))\n")
	}
	limits := DefaultLimits()
	limits.MaxOutputBytes = 1 << 20
	want, diagnostic, got, stderr, status := runDirectPEBuiltinOutcome(t, source.String(), limits)
	if diagnostic != nil || stderr != "" || status != 0 {
		t.Fatalf("PE execution status %d stderr %q interpreter %v", status, stderr, diagnostic)
	}
	wantLines, gotLines := strings.Split(want, "\n"), strings.Split(got, "\n")
	if len(wantLines) != len(gotLines) {
		t.Fatalf("line counts %d and %d", len(wantLines), len(gotLines))
	}
	for i := range wantLines {
		if wantLines[i] != gotLines[i] {
			t.Fatalf("case %d %q: got %q, want %q", i, cases[i], gotLines[i], wantLines[i])
		}
	}
}
