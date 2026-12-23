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
