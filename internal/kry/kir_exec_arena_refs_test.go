package kry

import (
	"math"
	"testing"
)

func TestKIRExecArenaReferenceListsReuseResolvedNodes(t *testing.T) {
	program, checker := testProgram(t, `fn add(value: Int) -> Int { return value + 1 }
let mut total: Int = 0
while total < 3 { total = add(total) }
println(total)`)
	mir, err := CompileMIR(program, checker, NativeTarget{OS: "linux", Arch: "amd64"})
	if err != nil {
		t.Fatal(err)
	}
	view, err := newKIRExecArenaView(mir.arena)
	if err != nil {
		t.Fatal(err)
	}
	for index, ref := range mir.arena.ExpressionRefs {
		list := MIRNodeRefList{Start: uint32(index), Count: 1}
		first, second := view.expressionList(list), view.expressionList(list)
		if len(first) != 1 || first[0] != view.expression(MIRRef{Index: ref, Present: true}) || &first[0] != &second[0] {
			t.Fatalf("expression reference %d was not reused", index)
		}
	}
	for index, ref := range mir.arena.StatementRefs {
		list := MIRNodeRefList{Start: uint32(index), Count: 1}
		first, second := view.statementList(list), view.statementList(list)
		if len(first) != 1 || first[0] != view.statement(MIRRef{Index: ref, Present: true}) || &first[0] != &second[0] {
			t.Fatalf("statement reference %d was not reused", index)
		}
	}
	invalid := MIRNodeRefList{Start: math.MaxUint32, Count: 2}
	if view.expressionList(invalid) != nil || view.statementList(invalid) != nil {
		t.Fatal("out-of-range reference list was accepted")
	}
}
