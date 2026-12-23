package kry

import "fmt"

func (lowerer *kirPEMachine) emitResultBuiltin(expression *kirPEExpression) error {
	if len(expression.Args) != 1 {
		return fmt.Errorf("direct PE Result builtin requires one argument")
	}
	if err := lowerer.emitExpr(expression.Args[0]); err != nil {
		return err
	}
	machine := lowerer.machine
	switch expression.CallTarget {
	case "builtin:ok":
		return lowerer.emitBox(0)
	case "builtin:err":
		return lowerer.emitBox(1)
	case "builtin:is_ok", "builtin:is_err", "builtin:result_error", "builtin:result_unwrap":
		machine.code = append(machine.code, 0x48, 0x85, 0xc0)
		if err := machine.emitConditionalJump(0x84, machine.trapLabel); err != nil {
			return err
		}
	default:
		return fmt.Errorf("direct PE does not lower Result builtin %q", expression.CallTarget)
	}
	if expression.CallTarget == "builtin:is_ok" || expression.CallTarget == "builtin:is_err" {
		condition := byte(0x94)
		if expression.CallTarget == "builtin:is_err" {
			condition = 0x95
		}
		machine.code = append(machine.code, 0x48, 0x83, 0x38, 0, 0x0f, condition, 0xc0, 0x48, 0x0f, 0xb6, 0xc0)
		return nil
	}
	done := machine.newLabel()
	if expression.CallTarget == "builtin:result_error" {
		machine.code = append(machine.code, 0x48, 0x83, 0x38, 0)
		if err := machine.emitConditionalJump(0x85, done); err != nil {
			return err
		}
		machine.emitMoveImmediate(0)
		return machine.bind(done)
	}
	machine.code = append(machine.code, 0x48, 0x83, 0x38, 0)
	if err := machine.emitConditionalJump(0x84, done); err != nil {
		return err
	}
	argument, err := kirPEExpressionAt(lowerer.arena, expression.Args[0])
	if err != nil || argument == nil {
		return fmt.Errorf("direct PE result_unwrap is missing its argument")
	}
	_, errorType, ok := directPEResultElementTypes(argument.Type)
	if !ok {
		return fmt.Errorf("direct PE result_unwrap requires a scalar error")
	}
	machine.code = append(machine.code, 0x48, 0x8b, 0x40, 0x08) // error payload
	switch errorType {
	case "String":
	case "Bool":
		falseLabel, ready := machine.newLabel(), machine.newLabel()
		machine.code = append(machine.code, 0x48, 0x85, 0xc0)
		if err := machine.emitConditionalJump(0x84, falseLabel); err != nil {
			return err
		}
		machine.emitStringAddress("true")
		if err := machine.emitJump(ready); err != nil {
			return err
		}
		if err := machine.bind(falseLabel); err != nil {
			return err
		}
		machine.emitStringAddress("false")
		if err := machine.bind(ready); err != nil {
			return err
		}
	default:
		if err := machine.emitPEStringFromInteger(errorType != "Int"); err != nil {
			return err
		}
	}
	if err := lowerer.emitResultErrorExit(); err != nil {
		return err
	}
	if err := machine.bind(done); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x8b, 0x40, 0x08)
	return nil
}

// Write the error String in RAX without losing it across Win32 calls.
func (lowerer *kirPEMachine) emitResultErrorExit() error {
	machine := lowerer.machine
	frame := 16 + (16-machine.windowsStackDepth%16)%16
	machine.code = append(machine.code, 0x48, 0x83, 0xec, byte(frame), 0x48, 0x89, 0x04, 0x24)
	machine.windowsStackDepth += frame
	defer func() { machine.windowsStackDepth -= frame }()
	writeString := func() error {
		machine.code = append(machine.code, 0x4c, 0x8b, 0x00, 0x48, 0x8d, 0x50, 0x08)
		return machine.emitPEWriteRDXR8To(0xfffffff4, machine.trapLabel)
	}
	machine.emitStringAddress("kryndel: cannot unwrap error Result: ")
	if err := writeString(); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x8b, 0x04, 0x24)
	if err := writeString(); err != nil {
		return err
	}
	machine.emitStringAddress("\n")
	if err := writeString(); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x83, 0xc4, byte(frame))
	return machine.emitExit(1)
}
