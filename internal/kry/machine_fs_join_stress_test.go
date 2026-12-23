package kry

import (
	"fmt"
	"math/rand"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

func TestDirectPEFSJoinPathStress(t *testing.T) {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		t.Skip("generated PE execution requires Windows/amd64")
	}
	rng := rand.New(rand.NewSource(1977))
	segments := []string{"", ".", "..", "?", "??", "C:", "x:y", "UNC", "unc", "host", "share", "é", "/", "\\", "a", "b"}
	for batch := 0; batch < 20; batch++ {
		var source strings.Builder
		var cases [][]string
		for i := 0; i < 250; i++ {
			var parts []string
			for j, count := 0, 1+rng.Intn(4); j < count; j++ {
				var part strings.Builder
				for k, n := 0, rng.Intn(7); k < n; k++ {
					part.WriteString(segments[rng.Intn(len(segments))])
					if rng.Intn(2) == 0 {
						part.WriteByte("/\\"[rng.Intn(2)])
					}
				}
				parts = append(parts, part.String())
			}
			cases = append(cases, parts)
			fmt.Fprintf(&source, "println(fs_join_path(%s, [", strconv.Quote(parts[0]))
			for j, part := range parts[1:] {
				if j > 0 {
					source.WriteByte(',')
				}
				source.WriteString(strconv.Quote(part))
			}
			source.WriteString("]))\n")
		}
		limits := DefaultLimits()
		limits.MaxOutputBytes = 1 << 20
		want, diagnostic, got, stderr, status := runDirectPEBuiltinOutcome(t, source.String(), limits)
		if diagnostic != nil || stderr != "" || status != 0 {
			t.Fatalf("batch %d: status %d stderr %q interpreter %v", batch, status, stderr, diagnostic)
		}
		a, b := strings.Split(want, "\n"), strings.Split(got, "\n")
		if len(a) != len(b) {
			t.Fatalf("batch %d: line counts %d and %d", batch, len(a), len(b))
		}
		for i := range a {
			if a[i] != b[i] {
				t.Fatalf("batch %d case %d %q: got %q, want %q", batch, i, cases[i], b[i], a[i])
			}
		}
	}
}
