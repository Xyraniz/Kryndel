package kry

import (
	"runtime"
	"testing"
)

func TestDirectELFArrayReverseReusesImmutableStorage(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("direct ELF array reversal requires Linux amd64")
	}
	const source = `fn main() -> Nil {
    let values: Array[Int] = [1, 2, 3]
    let mut index: Int = 0
    let mut total: Int = 0
    while index < 1000 {
        let reversed: Array[Int] = array_reverse(values)
        total = total + reversed[0]
        index = index + 1
    }
    let first: Array[Int] = array_reverse(values)
    let other: Array[Int] = [4, 5, 6]
    let second: Array[Int] = array_reverse(other)
    let nested: Array[Int] = array_reverse(first)
    let again: Array[Int] = array_reverse(values)
    println(total)
    println(first[0] + second[0] + nested[0] + again[0] + values[0])
    println(len(array_reverse(array_take(values, 0))))
    println(array_reverse([9])[0])
}
`
	// Without reuse, the repeated reversal exceeds this allocation budget.
	limits := DefaultLimits()
	limits.MaxMemoryBytes = 16 << 10
	native, status, err := buildAndRunNativeDirectWithLimits(t, source, limits)
	if err != nil || status != 0 || native != "3000\n14\n0\n9\n" {
		t.Fatalf("direct ELF reversal with bounded memory = %q, status=%d, err=%v", native, status, err)
	}
}
