package kry

import "fmt"

type nativePolyHandler struct {
	name     string
	label    int
	eligible bool
}

func directPolyFunctionEligible(function *KIRFunction) bool {
	return function != nil && function.Receiver == "" && !function.Worker && len(function.TypeParams) == 0 && function.Return == "String" && len(function.Params) == 1 && function.Params[0] != nil && function.Params[0].Type == "String"
}

func (builder *kirDirectBuilder) recordPolyCallSites(expression *KIRExpr) error {
	if _, exists := builder.polyCallSiteIDs[expression]; exists {
		return nil
	}
	counts := make(map[string]int, len(builder.topFunctions))
	for _, function := range builder.topFunctions {
		if function != nil {
			counts[function.Name]++
		}
	}
	ids := make(map[string]uint32)
	for _, function := range builder.topFunctions {
		if !directPolyFunctionEligible(function) || counts[function.Name] != 1 {
			continue
		}
		if len(builder.callSiteFrames) >= maxKIRDirectNodes {
			return fmt.Errorf("direct KIR ELF has too many static function callsites")
		}
		ids[function.Name] = uint32(len(builder.callSiteFrames) + 1)
		builder.callSiteFrames = append(builder.callSiteFrames, StackFrame{Function: function.Name, Source: expression.Source, Line: expression.Line, Column: expression.Column})
	}
	builder.polyCallSiteIDs[expression] = ids
	return nil
}

func (m *directMachine) setPolyHandlers(candidates []nativePolyHandler) {
	counts := make(map[string]int, len(candidates))
	for _, candidate := range candidates {
		counts[candidate.name]++
	}
	for _, candidate := range candidates {
		if candidate.eligible && counts[candidate.name] == 1 {
			m.polyHandlers = append(m.polyHandlers, candidate)
		}
	}
}

func (builder *kirDirectBuilder) preparePolyHandlers() {
	labels := make(map[*KIRFunction]int, len(builder.functions))
	for _, instance := range builder.functions {
		if _, exists := labels[instance.function]; !exists {
			labels[instance.function] = instance.label
		}
	}
	var candidates []nativePolyHandler
	for _, function := range builder.topFunctions {
		if function == nil {
			continue
		}
		label, exists := labels[function]
		eligible := exists && directPolyFunctionEligible(function)
		candidates = append(candidates, nativePolyHandler{function.Name, label, eligible})
	}
	builder.machine.setPolyHandlers(candidates)
}

func preparePEPolyHandlers(machine *directMachine, arena *KIRArena, functions []*kirPEFunction) error {
	var candidates []nativePolyHandler
	for _, function := range functions {
		view := &function.function
		eligible := view.Receiver == "" && !view.Worker && len(view.TypeParams) == 0 && view.Return == "String" && len(view.Params) == 1
		if eligible {
			parameter, err := kirPEParameterAt(arena, view.Params[0])
			if err != nil {
				return err
			}
			eligible = parameter.Type == "String"
		}
		candidates = append(candidates, nativePolyHandler{view.Name, function.label, eligible})
	}
	machine.setPolyHandlers(candidates)
	return nil
}

// The worker uses the same internal register convention on both targets.
func (m *directMachine) emitPolyCall(operation byte) error {
	m.polyDispatchUsed, m.hostRuntimeUsed, m.heapAllocUsed, m.boxRuntimeUsed = true, true, true, true
	m.code = append(m.code, 0xb9, operation, 0, 0, 0)
	return m.emitLabelCall(m.polyDispatchLabel)
}

func (m *directMachine) emitPolyStatusResult(register bool) error {
	failure, duplicate, done := m.newLabel(), m.newLabel(), m.newLabel()
	m.code = append(m.code, 0x48, 0x85, 0xc0)
	if err := m.emitConditionalJump(0x85, failure); err != nil {
		return err
	}
	if err := m.emitBoxCall(0); err != nil {
		return err
	}
	if err := m.emitJump(done); err != nil {
		return err
	}
	if err := m.bind(failure); err != nil {
		return err
	}
	if register {
		m.code = append(m.code, 0x48, 0x83, 0xf8, 2)
		if err := m.emitConditionalJump(0x84, duplicate); err != nil {
			return err
		}
		m.emitStringAddress("handler must be a top-level fn(String) -> String")
	} else {
		m.emitStringAddress("both handlers must already be registered and distinct")
	}
	if err := m.emitBoxCall(1); err != nil {
		return err
	}
	if err := m.emitJump(done); err != nil {
		return err
	}
	if register {
		if err := m.bind(duplicate); err != nil {
			return err
		}
		m.emitStringAddress("handler already registered in slot")
		if err := m.emitBoxCall(1); err != nil {
			return err
		}
	}
	return m.bind(done)
}

func (m *directMachine) emitPolyMissing() error {
	m.emitStringAddress("dispatch slot has no registered handlers")
	return m.emitBoxCall(1)
}

func (builder *kirDirectBuilder) emitPolyDispatch(expression *KIRExpr) error {
	m := builder.machine
	for _, argument := range builder.exprArgs(expression) {
		if err := builder.emitExpr(argument); err != nil {
			return err
		}
		m.code = append(m.code, 0x50)
	}
	m.code = append(m.code, 0x5e, 0x5f, 0x56, 0x31, 0xd2) // save input; slot in rdi
	if err := m.emitPolyCall(2); err != nil {
		return err
	}
	m.code = append(m.code, 0x5f, 0x48, 0x85, 0xc0)
	missing, done := m.newLabel(), m.newLabel()
	if err := m.emitConditionalJump(0x84, missing); err != nil {
		return err
	}
	m.code = append(m.code, 0x50)
	if err := builder.emitCallDepthGuard(expression); err != nil {
		return err
	}
	m.code = append(m.code, 0x58) // resolved function in rax
	selected := m.newLabel()
	for _, handler := range m.polyHandlers {
		id, exists := builder.polyCallSiteIDs[expression][handler.name]
		if !exists {
			return fmt.Errorf("missing polymorphic callsite for %q", handler.name)
		}
		next := m.newLabel()
		m.code = append(m.code, 0x4c, 0x8d, 0x05) // lea r8,[rip+function]
		if err := m.emitLabelDisplacement(handler.label); err != nil {
			return err
		}
		m.code = append(m.code, 0x4c, 0x39, 0xc0)
		if err := m.emitConditionalJump(0x85, next); err != nil {
			return err
		}
		m.code = append(m.code, 0x41, 0xbb, byte(id), byte(id>>8), byte(id>>16), byte(id>>24))
		if err := m.emitJump(selected); err != nil {
			return err
		}
		if err := m.bind(next); err != nil {
			return err
		}
	}
	if err := m.emitJump(m.trapLabel); err != nil {
		return err
	}
	if err := m.bind(selected); err != nil {
		return err
	}
	m.code = append(m.code, 0x49, 0xff, 0x47, 0xb8, 0xff, 0xd0) // increment call depth, then call
	if err := m.emitBoxCall(0); err != nil {
		return err
	}
	if err := m.emitJump(done); err != nil {
		return err
	}
	if err := m.bind(missing); err != nil {
		return err
	}
	if err := m.emitPolyMissing(); err != nil {
		return err
	}
	return m.bind(done)
}

func (lowerer *kirPEMachine) emitPolyBuiltin(expression *kirPEExpression) error {
	m := lowerer.machine
	for _, argument := range expression.Args {
		if err := lowerer.emitExpr(argument); err != nil {
			return err
		}
		m.code = append(m.code, 0x50)
		m.windowsStackDepth += 8
	}
	operation := byte(0)
	if expression.CallTarget == "builtin:poly_reorder" {
		operation = 1
	}
	if expression.CallTarget == "builtin:poly_dispatch" {
		operation = 2
	}
	if operation != 2 {
		m.code = append(m.code, 0x5a, 0x5e, 0x5f)
		m.windowsStackDepth -= 24
		if err := m.emitPolyCall(operation); err != nil {
			return err
		}
		return m.emitPolyStatusResult(operation == 0)
	}
	m.code = append(m.code, 0x5e, 0x5f, 0x56, 0x31, 0xd2)
	m.windowsStackDepth -= 8 // one input remains saved
	if err := m.emitPolyCall(2); err != nil {
		return err
	}
	m.code = append(m.code, 0x59, 0x48, 0x85, 0xc0) // input in rcx
	m.windowsStackDepth -= 8
	missing, done := m.newLabel(), m.newLabel()
	if err := m.emitConditionalJump(0x84, missing); err != nil {
		return err
	}
	frame := 32 + (16-m.windowsStackDepth%16)%16
	m.code = append(m.code, 0x48, 0x83, 0xec, byte(frame), 0x41, 0xba, 1, 0, 0, 0, 0xff, 0xd0, 0x48, 0x83, 0xc4, byte(frame))
	if err := m.emitBoxCall(0); err != nil {
		return err
	}
	if err := m.emitJump(done); err != nil {
		return err
	}
	if err := m.bind(missing); err != nil {
		return err
	}
	if err := m.emitPolyMissing(); err != nil {
		return err
	}
	return m.bind(done)
}

func (m *directMachine) emitPolyDispatchRuntime() error {
	if err := m.bind(m.polyResolveLabel); err != nil {
		return err
	}
	// Resolve a runtime string against the unique, statically typed functions.
	m.code = append(m.code, 0x41, 0x54, 0x49, 0x89, 0xfc) // push r12; mov r12,rdi
	for _, handler := range m.polyHandlers {
		next := m.newLabel()
		m.emitStringAddress(handler.name)
		m.code = append(m.code, 0x48, 0x89, 0xc1, 0x4c, 0x89, 0xe0) // rcx=name, rax=input
		if err := m.emitStringEqualInline(false); err != nil {
			return err
		}
		m.code = append(m.code, 0x48, 0x85, 0xc0)
		if err := m.emitConditionalJump(0x84, next); err != nil {
			return err
		}
		m.code = append(m.code, 0x48, 0x8d, 0x05) // lea rax,[rip+function]
		if err := m.emitLabelDisplacement(handler.label); err != nil {
			return err
		}
		m.code = append(m.code, 0x41, 0x5c, 0xc3)
		if err := m.bind(next); err != nil {
			return err
		}
	}
	m.code = append(m.code, 0x31, 0xc0, 0x41, 0x5c, 0xc3)
	if err := m.bind(m.polyDispatchLabel); err != nil {
		return err
	}
	position := 0
	for _, fixup := range polyDispatchFixups {
		if fixup.offset < position || fixup.offset+4 > len(polyDispatchMachineCode) {
			return fmt.Errorf("invalid dispatch relocation")
		}
		label := m.polyResolveLabel
		if fixup.symbol == "heap_alloc" {
			label = m.heapAllocLabel
		} else if fixup.symbol != "resolve_handler" {
			return fmt.Errorf("unknown dispatch relocation %q", fixup.symbol)
		}
		m.code = append(m.code, polyDispatchMachineCode[position:fixup.offset]...)
		if err := m.emitLabelDisplacement(label); err != nil {
			return err
		}
		position = fixup.offset + 4
	}
	m.code = append(m.code, polyDispatchMachineCode[position:]...)
	return nil
}
