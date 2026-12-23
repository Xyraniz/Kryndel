package kry

import "fmt"

// Add the value on the stack to the set beneath it if it is absent.
func (machine *directMachine) emitSetLiteralItem(stringKey bool) error {
	done := machine.newLabel()
	machine.code = append(machine.code, 0x4c, 0x8b, 0x04, 0x24, 0x4c, 0x8b, 0x44, 0x24, 0x08,
		0x4c, 0x8b, 0x14, 0x24)
	if err := machine.emitWordFind(stringKey, 1); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x85, 0xc0)
	if err := machine.emitConditionalJump(0x89, done); err != nil {
		return err
	}
	// RCX is the number of initialized elements.
	machine.code = append(machine.code, 0x4d, 0x89, 0x54, 0xc8, 0x08, 0x49, 0xff, 0x00)
	if err := machine.bind(done); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x83, 0xc4, 0x08)
	return nil
}

func (builder *kirDirectBuilder) emitSetLiteral(expression *KIRExpr) error {
	_, types, ok := parseKIRContainerType(expression.Type)
	if !ok || len(types) != 1 {
		return fmt.Errorf("direct ELF set literal has an invalid type")
	}
	items := builder.exprItems(expression)
	machine := builder.machine
	machine.emitMoveImmediate(uint64(len(items)))
	if err := machine.emitArrayAllocCall(); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0xc7, 0x00, 0, 0, 0, 0, 0x50)
	for _, item := range items {
		if err := builder.emitExpr(item); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50)
		if err := machine.emitSetLiteralItem(types[0] == "String"); err != nil {
			return err
		}
	}
	machine.code = append(machine.code, 0x58)
	return nil
}

func (lowerer *kirPEMachine) emitSetLiteral(expression *kirPEExpression) error {
	element, ok := directPESetElementType(expression.Type)
	if !ok {
		return fmt.Errorf("direct PE set literal has an invalid type")
	}
	machine := lowerer.machine
	depth := machine.windowsStackDepth
	defer func() { machine.windowsStackDepth = depth }()
	if err := lowerer.emitArrayAlloc(len(expression.Items)); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0xc7, 0x00, 0, 0, 0, 0, 0x50)
	machine.windowsStackDepth += 8
	for _, item := range expression.Items {
		if err := lowerer.emitExpr(item); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50)
		if err := machine.emitSetLiteralItem(element == "String"); err != nil {
			return err
		}
	}
	machine.code = append(machine.code, 0x58)
	return nil
}

// The set and the searched value are on the stack. Return a Boolean or a
// persistent updated set. The index is retained across allocation.
func (machine *directMachine) emitSetOperation(name string, stringKey bool, allocate func() error) error {
	machine.code = append(machine.code, 0x4c, 0x8b, 0x44, 0x24, 0x08, 0x4c, 0x8b, 0x14, 0x24)
	if err := machine.emitWordFind(stringKey, 1); err != nil {
		return err
	}
	if name == "set_contains" {
		machine.code = append(machine.code, 0x48, 0x85, 0xc0, 0x0f, 0x99, 0xc0, 0x48, 0x0f, 0xb6, 0xc0,
			0x48, 0x83, 0xc4, 0x10)
		return nil
	}
	insert := name == "set_insert"
	unchanged, done := machine.newLabel(), machine.newLabel()
	machine.code = append(machine.code, 0x50, 0x48, 0x85, 0xc0)
	condition := byte(0x88) // remove leaves an absent value unchanged
	if insert {
		condition = 0x89
	}
	if err := machine.emitConditionalJump(condition, unchanged); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x8b, 0x44, 0x24, 0x10, 0x48, 0x8b, 0x00)
	if insert {
		machine.code = append(machine.code, 0x48, 0xff, 0xc0)
		if err := machine.emitConditionalJump(0x80, machine.trapLabel); err != nil {
			return err
		}
	} else {
		machine.code = append(machine.code, 0x48, 0xff, 0xc8)
	}
	if err := allocate(); err != nil {
		return err
	}
	loop, skip, copied := machine.newLabel(), machine.newLabel(), machine.newLabel()
	machine.code = append(machine.code, 0x4c, 0x8b, 0x44, 0x24, 0x10, 0x4c, 0x8b, 0x0c, 0x24, 0x31, 0xc9, 0x31, 0xd2)
	if err := machine.bind(loop); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0x3b, 0x08)
	if err := machine.emitConditionalJump(0x83, copied); err != nil {
		return err
	}
	if !insert {
		machine.code = append(machine.code, 0x4c, 0x39, 0xc9)
		if err := machine.emitConditionalJump(0x84, skip); err != nil {
			return err
		}
	}
	machine.code = append(machine.code, 0x4d, 0x8b, 0x54, 0xc8, 0x08, 0x4c, 0x89, 0x54, 0xd0, 0x08, 0x48, 0xff, 0xc2)
	if err := machine.bind(skip); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0xff, 0xc1)
	if err := machine.emitJump(loop); err != nil {
		return err
	}
	if err := machine.bind(copied); err != nil {
		return err
	}
	if insert {
		machine.code = append(machine.code, 0x4c, 0x8b, 0x54, 0x24, 0x08, 0x4c, 0x89, 0x54, 0xd0, 0x08)
	}
	if err := machine.emitJump(done); err != nil {
		return err
	}
	if err := machine.bind(unchanged); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x8b, 0x44, 0x24, 0x10)
	if err := machine.bind(done); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x83, 0xc4, 0x18)
	return nil
}

func (builder *kirDirectBuilder) emitSetBuiltin(name string, args []*KIRExpr) error {
	machine := builder.machine
	if err := builder.emitExpr(args[0]); err != nil {
		return err
	}
	switch name {
	case "set_len":
		machine.code = append(machine.code, 0x48, 0x8b, 0x00)
		return nil
	case "set_to_array":
		return nil // Both values use immutable word arrays.
	}
	machine.code = append(machine.code, 0x50)
	if err := builder.emitExpr(args[1]); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x50)
	_, types, _ := parseKIRContainerType(args[0].Type)
	return machine.emitSetOperation(name, types[0] == "String", machine.emitArrayAllocCall)
}

func (lowerer *kirPEMachine) emitSetBuiltin(expression *kirPEExpression) error {
	machine := lowerer.machine
	depth := machine.windowsStackDepth
	defer func() { machine.windowsStackDepth = depth }()
	if err := lowerer.emitExpr(expression.Args[0]); err != nil {
		return err
	}
	switch expression.CallTarget {
	case "builtin:set_len":
		machine.code = append(machine.code, 0x48, 0x8b, 0x00)
		return nil
	case "builtin:set_to_array":
		return nil
	}
	machine.code = append(machine.code, 0x50)
	machine.windowsStackDepth += 8
	if err := lowerer.emitExpr(expression.Args[1]); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x50)
	machine.windowsStackDepth += 16 // value and search index
	set, err := kirPEExpressionAt(lowerer.arena, expression.Args[0])
	if err != nil || set == nil {
		return fmt.Errorf("direct PE set operation is missing its set")
	}
	element, _ := directPESetElementType(set.Type)
	name := map[string]string{"builtin:set_contains": "set_contains", "builtin:set_insert": "set_insert", "builtin:set_remove": "set_remove"}[expression.CallTarget]
	return machine.emitSetOperation(name, element == "String", lowerer.emitArrayAllocFromLength)
}
