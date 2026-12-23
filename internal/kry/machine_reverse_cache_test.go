package kry

import "testing"

func TestDirectELFArrayReverseReuseMatchesInterpreter(t *testing.T) {
	source := `fn reverse(values: Array[Int]) -> Array[Int] {
    return array_reverse(values)
}
let first = [1, 2, 3]
let second = [4, 5, 6]
let a = reverse(first)
let b = reverse(first)
let changed = result_unwrap(array_set(a, 0, 99))
println(a[0])
println(b[0])
println(changed[0])
println(reverse(first)[0])
println(reverse(second)[0])
println(reverse(first)[0])
println(reverse(reverse(first))[0])
let empty: Array[Int] = []
println(len(reverse(empty)))
println(reverse([7])[0])
`
	assertDirectKIRMatchesInterpreter(t, source, "reverse-cache")
}
