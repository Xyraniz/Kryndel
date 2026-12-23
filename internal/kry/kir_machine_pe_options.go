package kry

import "fmt"

// Allocate the same {tag, payload} layout used by the direct ELF backend.
func (lowerer *kirPEMachine) emitSome() error {
	return lowerer.emitBox(1)
}

func (lowerer *kirPEMachine) emitBox(tag byte) error {
	machine := lowerer.machine
	machine.code = append(machine.code, 0x50)
	machine.windowsStackDepth += 8
	err := lowerer.emitArrayAlloc(1)
	machine.windowsStackDepth -= 8
	if err != nil {
		return err
	}
	machine.code = append(machine.code, 0x59, 0x48, 0x89, 0x48, 0x08) // pop rcx; store payload
	if tag == 0 {
		machine.code = append(machine.code, 0x48, 0xc7, 0x00, 0, 0, 0, 0) // success tag
	}
	return nil
}

func (lowerer *kirPEMachine) emitOptionBuiltin(expression *kirPEExpression) error {
	machine := lowerer.machine
	switch expression.CallTarget {
	case "builtin:none":
		machine.emitMoveImmediate(0)
		return nil
	case "builtin:some":
		if err := lowerer.emitExpr(expression.Args[0]); err != nil {
			return err
		}
		return lowerer.emitSome()
	case "builtin:is_some", "builtin:is_none":
		if err := lowerer.emitExpr(expression.Args[0]); err != nil {
			return err
		}
		condition := byte(0x95) // setne
		if expression.CallTarget == "builtin:is_none" {
			condition = 0x94 // sete
		}
		machine.code = append(machine.code, 0x48, 0x85, 0xc0, 0x0f, condition, 0xc0, 0x48, 0x0f, 0xb6, 0xc0)
		return nil
	case "builtin:unwrap_or":
		if err := lowerer.emitExpr(expression.Args[0]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50)
		machine.windowsStackDepth += 8
		err := lowerer.emitExpr(expression.Args[1])
		machine.windowsStackDepth -= 8
		if err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x89, 0xc1, 0x58, 0x48, 0x85, 0xc0)
		none, done := machine.newLabel(), machine.newLabel()
		if err := machine.emitConditionalJump(0x84, none); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x8b, 0x40, 0x08)
		if err := machine.emitJump(done); err != nil {
			return err
		}
		if err := machine.bind(none); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x89, 0xc8)
		return machine.bind(done)
	case "builtin:array_get":
		if err := lowerer.emitExpr(expression.Args[0]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50)
		machine.windowsStackDepth += 8
		err := lowerer.emitExpr(expression.Args[1])
		machine.windowsStackDepth -= 8
		if err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x89, 0xc1, 0x58, 0x48, 0x85, 0xc9)
		none, done := machine.newLabel(), machine.newLabel()
		if err := machine.emitConditionalJump(0x88, none); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x3b, 0x08) // cmp index, length
		if err := machine.emitConditionalJump(0x83, none); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x8b, 0x44, 0xc8, 0x08)
		if err := lowerer.emitSome(); err != nil {
			return err
		}
		if err := machine.emitJump(done); err != nil {
			return err
		}
		if err := machine.bind(none); err != nil {
			return err
		}
		machine.emitMoveImmediate(0)
		return machine.bind(done)
	case "builtin:array_min", "builtin:array_max":
		if err := lowerer.emitExpr(expression.Args[0]); err != nil {
			return err
		}
		empty, done := machine.newLabel(), machine.newLabel()
		if err := machine.emitIntegerArrayExtremum(expression.CallTarget == "builtin:array_max", empty); err != nil {
			return err
		}
		if err := lowerer.emitSome(); err != nil {
			return err
		}
		if err := machine.emitJump(done); err != nil {
			return err
		}
		if err := machine.bind(empty); err != nil {
			return err
		}
		machine.emitMoveImmediate(0)
		return machine.bind(done)
	default:
		return fmt.Errorf("direct PE does not lower Option builtin %q", expression.CallTarget)
	}
}
