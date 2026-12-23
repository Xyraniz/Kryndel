package kry

import "testing"

func TestKIRExecScopePromotesBindingsAndPreservesCaptureCells(t *testing.T) {
	binding := func(name string, line int) *KIRBinding {
		return &KIRBinding{Name: name, Type: "Int", Mutable: true, Source: "scope.kry", Line: line, Column: 1}
	}
	original := binding("counter", 1)
	outer := newKIRExecScope(nil)
	if err := outer.define(original, intVal(1)); err != nil {
		t.Fatal(err)
	}
	cell, ok := outer.find(original)
	if !ok || outer.values != nil || len(outer.bindings()) != 1 {
		t.Fatal("a single binding should be stored without tables")
	}

	captureKey := *original
	closure := newKIRExecScope(nil)
	closure.addBinding(&captureKey, cell)
	other := binding("other", 2)
	if err := closure.define(other, intVal(2)); err != nil {
		t.Fatal(err)
	}
	if closure.values == nil || len(closure.bindings()) != 2 {
		t.Fatal("adding a second binding should promote the scope")
	}
	captured, ok := closure.find(&captureKey)
	if !ok || captured != cell {
		t.Fatal("promotion lost the shared capture cell")
	}
	captured.value = intVal(3)
	if found, ok := outer.find(original); !ok || found.value.I != 3 {
		t.Fatal("mutation through the capture did not reach the original")
	}
	if err := closure.define(&captureKey, intVal(4)); err == nil {
		t.Fatal("duplicate local name was accepted")
	}

	child := newKIRExecScope(outer)
	shadow := binding("counter", 3)
	if err := child.define(shadow, intVal(5)); err != nil {
		t.Fatal(err)
	}
	if found, owner, ok := child.findScope(original); !ok || owner != outer || found != cell {
		t.Fatal("lookup by binding identity did not reach the outer scope")
	}
	if found, owner, ok := child.findScope(shadow); !ok || owner != child || found.value.I != 5 {
		t.Fatal("lookup did not find the shadowing binding")
	}
}

func TestRuntimeExportsSingleAndMultipleKIRGlobals(t *testing.T) {
	for _, tc := range []struct {
		name   string
		source string
		want   map[string]int64
	}{
		{"single", "let first: Int = 1\n", map[string]int64{"first": 1}},
		{"multiple", "let first: Int = 1\nlet second: Int = 2\n", map[string]int64{"first": 1, "second": 2}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			program, checker := testProgram(t, tc.source)
			runtime, diagnostic := NewRuntime(program, checker, DefaultLimits(), Sandbox{})
			if diagnostic != nil {
				t.Fatal(diagnostic)
			}
			if diagnostic = runtime.run(); diagnostic != nil {
				t.Fatal(diagnostic)
			}
			for name, want := range tc.want {
				binding, ok := runtime.Global.get(name)
				if !ok || binding.Value.Kind != VInt || binding.Value.I != want {
					t.Fatalf("global %q = %#v, want Int %d", name, binding, want)
				}
			}
		})
	}
}
