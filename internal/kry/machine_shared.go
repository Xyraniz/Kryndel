package kry

import "fmt"

func directKIRSharedElementType(encoded string) (string, bool) {
	name, arguments, composite := parseKIRContainerType(encoded)
	if !composite || name != "Shared" || len(arguments) != 1 {
		return "", false
	}
	return arguments[0], true
}

func directKIRSharedBuiltinSignature(name, result string, arguments []string) bool {
	switch name {
	case "shared_new":
		if len(arguments) != 1 {
			return false
		}
		element, ok := directKIRSharedElementType(result)
		return ok && element == arguments[0]
	case "shared_read":
		if len(arguments) != 1 {
			return false
		}
		element, ok := directKIRSharedElementType(arguments[0])
		return ok && result == element
	case "shared_write":
		if len(arguments) != 2 || result != "Nil" {
			return false
		}
		element, ok := directKIRSharedElementType(arguments[0])
		return ok && element == arguments[1]
	case "shared_swap":
		if len(arguments) != 2 {
			return false
		}
		element, ok := directKIRSharedElementType(arguments[0])
		return ok && element == arguments[1] && result == element
	default:
		return false
	}
}

// Direct values fit in one word, so Shared[T] stores its value in one aligned
// qword. The zero-length array allocator is reused only to reserve that word;
// the allocator's length header becomes the shared value.
func (builder *kirDirectBuilder) emitSharedBuiltin(expression *KIRExpr) error {
	machine := builder.machine
	arguments := builder.exprArgs(expression)
	switch expression.Name {
	case "shared_new":
		if err := builder.emitExpr(arguments[0]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50) // preserve value
		machine.emitMoveImmediate(0) // allocate one qword; its zero header becomes the cell
		if err := machine.emitArrayAllocCall(); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x59, 0x48, 0x89, 0x08) // pop rcx; [rax] = value
		return nil
	case "shared_read":
		if err := builder.emitExpr(arguments[0]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x8b, 0x00) // mov rax, [rax]
		return nil
	case "shared_write", "shared_swap":
		if err := builder.emitExpr(arguments[0]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50) // preserve cell
		if err := builder.emitExpr(arguments[1]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x59, 0xf0, 0x48, 0x87, 0x01) // atomic xchg [rcx], rax
		if expression.Name == "shared_write" {
			machine.code = append(machine.code, 0x48, 0x31, 0xc0) // Nil
		}
		return nil
	default:
		return fmt.Errorf("direct KIR ELF cannot lower builtin %q", expression.Name)
	}
}

func (lowerer *kirPEMachine) emitSharedBuiltin(expression *kirPEExpression) error {
	machine := lowerer.machine
	switch expression.CallTarget {
	case "builtin:shared_new":
		if err := lowerer.emitExpr(expression.Args[0]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50) // preserve value
		machine.windowsStackDepth += 8
		if err := lowerer.emitArrayAlloc(0); err != nil {
			return err
		}
		machine.windowsStackDepth -= 8
		machine.code = append(machine.code, 0x59, 0x48, 0x89, 0x08) // pop rcx; [rax] = value
		return nil
	case "builtin:shared_read":
		if err := lowerer.emitExpr(expression.Args[0]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x8b, 0x00) // mov rax, [rax]
		return nil
	case "builtin:shared_write", "builtin:shared_swap":
		if err := lowerer.emitExpr(expression.Args[0]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50) // preserve cell
		machine.windowsStackDepth += 8
		if err := lowerer.emitExpr(expression.Args[1]); err != nil {
			return err
		}
		machine.windowsStackDepth -= 8
		machine.code = append(machine.code, 0x59, 0xf0, 0x48, 0x87, 0x01) // atomic xchg [rcx], rax
		if expression.CallTarget == "builtin:shared_write" {
			machine.code = append(machine.code, 0x48, 0x31, 0xc0) // Nil
		}
		return nil
	default:
		return fmt.Errorf("direct PE cannot lower builtin %q", expression.CallTarget)
	}
}
