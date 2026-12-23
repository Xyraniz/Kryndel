package kry

import (
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func BenchmarkKIRArenaValidateReferences(b *testing.B) {
	corpus := loadPhaseBenchmarkCorpus(b)
	mir, err := CompileMIR(corpus.program, corpus.checker, NativeTarget{OS: runtime.GOOS, Arch: runtime.GOARCH})
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := mir.arena.validateReferences(); err != nil {
			b.Fatal(err)
		}
	}
}

func TestKIRArenaValidateReferenceEdges(t *testing.T) {
	for _, group := range []struct {
		name   string
		fields map[string]string
		list   bool
	}{
		{"expression", map[string]string{"Left": "left", "Right": "right", "Operand": "operand", "Base": "base", "Receiver": "receiver", "Callee": "callee", "Lambda": "lambda", "Binding": "binding", "Const": "constant"}, false},
		{"statement", map[string]string{"Init": "init", "Expr": "expression", "Target": "target", "ValueExpr": "value", "Cond": "condition", "Iter": "iterator", "Return": "return", "Scrutinee": "scrutinee"}, false},
		{"expression", map[string]string{"Args": "arguments", "Items": "items", "MapKeys": "map keys", "Values": "values"}, true},
		{"statement", map[string]string{"Then": "then", "Else": "else", "Body": "body"}, true},
	} {
		for field, label := range group.fields {
			t.Run(group.name+"/"+field, func(t *testing.T) {
				arena := &KIRArena{Expressions: make([]MIRExpression, 1), Statements: make([]MIRStatement, 1)}
				node := reflect.ValueOf(&arena.Expressions[0]).Elem()
				if group.name == "statement" {
					node = reflect.ValueOf(&arena.Statements[0]).Elem()
				}
				edge := node.FieldByName(field)
				if group.list {
					edge.Set(reflect.ValueOf(MIRNodeRefList{Start: 1, Count: 1}))
				} else {
					edge.Set(reflect.ValueOf(MIRRef{Index: 1, Present: true}))
				}
				if err := arena.validateReferences(); err == nil || !strings.Contains(err.Error(), label) {
					t.Fatalf("expected invalid %s reference, got %v", label, err)
				}
			})
		}
	}
}
