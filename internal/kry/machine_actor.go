package kry

import "fmt"

func directKIRActorElementType(encoded string) (string, bool) {
	name, arguments, composite := parseKIRContainerType(encoded)
	if !composite || name != "Actor" || len(arguments) != 1 {
		return "", false
	}
	return arguments[0], true
}

func directKIRActorBuiltinSignature(name, result string, arguments []string) bool {
	actorElement := func(encoded string) (string, bool) {
		return directKIRActorElementType(encoded)
	}
	switch name {
	case "actor_channel":
		_, ok := actorElement(result)
		return len(arguments) == 0 && ok
	case "actor_channel_with_capacity":
		_, ok := actorElement(result)
		return len(arguments) == 1 && arguments[0] == "Int" && ok
	case "actor_send":
		if len(arguments) != 2 || result != "Nil" {
			return false
		}
		element, ok := actorElement(arguments[0])
		return ok && element == arguments[1]
	case "actor_try_receive":
		if len(arguments) != 1 {
			return false
		}
		element, ok := actorElement(arguments[0])
		resultName, resultTypes, composite := parseKIRContainerType(result)
		return ok && composite && resultName == "Result" && len(resultTypes) == 2 && resultTypes[0] == element && resultTypes[1] == "String"
	case "actor_receive_timeout":
		if len(arguments) != 2 || arguments[1] != "Int" {
			return false
		}
		element, ok := actorElement(arguments[0])
		return ok && result == element
	case "actor_close":
		if len(arguments) != 1 || result != "Nil" {
			return false
		}
		_, ok := actorElement(arguments[0])
		return ok
	default:
		return false
	}
}

func emitDirectActorChannelInit(machine *directMachine) {
	machine.code = append(machine.code,
		0x48, 0xc7, 0x00, 64, 0, 0, 0, // [rax] = capacity
		0x48, 0xc7, 0x40, 0x08, 0, 0, 0, 0, // [rax+8] = length = 0
		0x48, 0xc7, 0x40, 0x10, 0, 0, 0, 0, // [rax+16] = closed = 0
	)
}

func emitDirectActorChannelInitFromRCX(machine *directMachine) {
	machine.code = append(machine.code,
		0x48, 0x89, 0x08, // [rax] = capacity
		0x48, 0xc7, 0x40, 0x08, 0, 0, 0, 0,
		0x48, 0xc7, 0x40, 0x10, 0, 0, 0, 0,
	)
}

// Expects the channel in RCX and message in RDX.
func emitDirectActorSend(machine *directMachine, closed, full int) error {
	machine.code = append(machine.code, 0x48, 0x83, 0x79, 0x10, 0x00)
	if err := machine.emitConditionalJump(0x85, closed); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x8b, 0x41, 0x08, 0x48, 0x3b, 0x01)
	if err := machine.emitConditionalJump(0x83, full); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x48, 0x89, 0x54, 0xc1, 0x18,
		0x48, 0xff, 0xc0,
		0x48, 0x89, 0x41, 0x08,
		0x48, 0x31, 0xc0,
	)
	return nil
}

// Expects the channel in RCX and a nonzero length at [RCX+8]. Returns the
// oldest message in RAX and shifts the remaining queue down by one slot.
func emitDirectActorShiftPop(machine *directMachine) error {
	loop, done := machine.newLabel(), machine.newLabel()
	machine.code = append(machine.code, 0x48, 0x8b, 0x51, 0x08, 0x41, 0xb8, 1, 0, 0, 0)
	if err := machine.bind(loop); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0x39, 0xd0)
	if err := machine.emitConditionalJump(0x83, done); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x4c, 0x8b, 0x4c, 0xc1, 0x18,
		0x4c, 0x89, 0x4c, 0xc1, 0x10,
		0x49, 0xff, 0xc0,
	)
	if err := machine.emitJump(loop); err != nil {
		return err
	}
	if err := machine.bind(done); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x48, 0xff, 0xca,
		0x48, 0x89, 0x51, 0x08,
		0x48, 0x8b, 0x41, 0x18,
	)
	return nil
}

func emitDirectActorTryReceive(machine *directMachine) error {
	empty, closed, done := machine.newLabel(), machine.newLabel(), machine.newLabel()
	machine.code = append(machine.code, 0x48, 0x89, 0xc1, 0x48, 0x83, 0x79, 0x08, 0x00)
	if err := machine.emitConditionalJump(0x84, empty); err != nil {
		return err
	}
	if err := emitDirectActorShiftPop(machine); err != nil {
		return err
	}
	if err := machine.emitBoxCall(0); err != nil {
		return err
	}
	if err := machine.emitJump(done); err != nil {
		return err
	}
	if err := machine.bind(empty); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x83, 0x79, 0x10, 0x00)
	if err := machine.emitConditionalJump(0x85, closed); err != nil {
		return err
	}
	machine.emitStringAddress("empty")
	if err := machine.emitBoxCall(1); err != nil {
		return err
	}
	if err := machine.emitJump(done); err != nil {
		return err
	}
	if err := machine.bind(closed); err != nil {
		return err
	}
	machine.emitStringAddress("closed")
	if err := machine.emitBoxCall(1); err != nil {
		return err
	}
	return machine.bind(done)
}

// Expects the channel in RCX and selects timeout diagnostics when empty.
func emitDirectActorReceiveTimeout(machine *directMachine, timeout, closed int) error {
	empty, done := machine.newLabel(), machine.newLabel()
	machine.code = append(machine.code, 0x48, 0x83, 0x79, 0x08, 0x00)
	if err := machine.emitConditionalJump(0x84, empty); err != nil {
		return err
	}
	if err := emitDirectActorShiftPop(machine); err != nil {
		return err
	}
	if err := machine.emitJump(done); err != nil {
		return err
	}
	if err := machine.bind(empty); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x83, 0x79, 0x10, 0x00)
	if err := machine.emitConditionalJump(0x85, closed); err != nil {
		return err
	}
	if err := machine.emitJump(timeout); err != nil {
		return err
	}
	return machine.bind(done)
}

func (builder *kirDirectBuilder) emitActorBuiltin(expression *KIRExpr) error {
	machine := builder.machine
	arguments := builder.exprArgs(expression)
	switch expression.Name {
	case "actor_channel":
		machine.emitMoveImmediate(66)
		if err := machine.emitArrayAllocCall(); err != nil {
			return err
		}
		emitDirectActorChannelInit(machine)
		return nil
	case "actor_channel_with_capacity":
		if err := builder.emitExpr(arguments[0]); err != nil {
			return err
		}
		failure := builder.diag(expression, CatRuntime, "actor mailbox capacity is outside configured limits")
		machine.code = append(machine.code, 0x48, 0x83, 0xf8, 1)
		if err := machine.emitConditionalJump(0x8c, failure); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x3d, 0, 4, 0, 0)
		if err := machine.emitConditionalJump(0x8f, failure); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50, 0x48, 0x83, 0xc0, 2)
		if err := machine.emitArrayAllocCall(); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x59)
		emitDirectActorChannelInitFromRCX(machine)
		return nil
	case "actor_send":
		if err := builder.emitExpr(arguments[0]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50)
		if err := builder.emitExpr(arguments[1]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50, 0x5a, 0x59)
		closed := builder.diag(expression, CatRuntime, "closed actor mailbox")
		full := builder.diag(expression, CatRuntime, "actor mailbox is full")
		return emitDirectActorSend(machine, closed, full)
	case "actor_try_receive":
		if err := builder.emitExpr(arguments[0]); err != nil {
			return err
		}
		return emitDirectActorTryReceive(machine)
	case "actor_receive_timeout":
		if err := builder.emitExpr(arguments[0]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50)
		if err := builder.emitExpr(arguments[1]); err != nil {
			return err
		}
		duration := builder.diag(expression, CatRuntime, "timeout duration cannot be negative")
		negative, continueLabel := machine.newLabel(), machine.newLabel()
		machine.code = append(machine.code, 0x48, 0x85, 0xc0)
		if err := machine.emitConditionalJump(0x88, negative); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x59)
		if err := machine.emitJump(continueLabel); err != nil {
			return err
		}
		if err := machine.bind(negative); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x59)
		if err := machine.emitJump(duration); err != nil {
			return err
		}
		if err := machine.bind(continueLabel); err != nil {
			return err
		}
		timeout := builder.diag(expression, CatRuntime, "actor receive timed out")
		closed := builder.diag(expression, CatRuntime, "closed actor mailbox")
		return emitDirectActorReceiveTimeout(machine, timeout, closed)
	case "actor_close":
		if err := builder.emitExpr(arguments[0]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0xc7, 0x40, 0x10, 1, 0, 0, 0, 0x48, 0x31, 0xc0)
		return nil
	default:
		return fmt.Errorf("direct KIR ELF cannot lower builtin %q", expression.Name)
	}
}

func (lowerer *kirPEMachine) emitActorBuiltin(expression *kirPEExpression) error {
	machine := lowerer.machine
	switch expression.CallTarget {
	case "builtin:actor_channel":
		if err := lowerer.emitArrayAlloc(66); err != nil {
			return err
		}
		emitDirectActorChannelInit(machine)
		return nil
	case "builtin:actor_channel_with_capacity":
		if err := lowerer.emitExpr(expression.Args[0]); err != nil {
			return err
		}
		failure := lowerer.runtimeFailureLabel("actor mailbox capacity is outside configured limits")
		machine.code = append(machine.code, 0x48, 0x83, 0xf8, 1)
		if err := machine.emitConditionalJump(0x8c, failure); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x3d, 0, 4, 0, 0)
		if err := machine.emitConditionalJump(0x8f, failure); err != nil {
			return err
		}
		initialDepth := machine.windowsStackDepth
		defer func() { machine.windowsStackDepth = initialDepth }()
		machine.code = append(machine.code, 0x50, 0x48, 0x83, 0xc0, 2)
		machine.windowsStackDepth += 8
		if err := lowerer.emitArrayAllocFromLength(); err != nil {
			return err
		}
		machine.windowsStackDepth -= 8
		machine.code = append(machine.code, 0x59)
		emitDirectActorChannelInitFromRCX(machine)
		return nil
	case "builtin:actor_send":
		initialDepth := machine.windowsStackDepth
		defer func() { machine.windowsStackDepth = initialDepth }()
		if err := lowerer.emitExpr(expression.Args[0]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50)
		machine.windowsStackDepth += 8
		if err := lowerer.emitExpr(expression.Args[1]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50)
		machine.windowsStackDepth += 8
		machine.code = append(machine.code, 0x5a, 0x59)
		machine.windowsStackDepth -= 16
		closed := lowerer.runtimeFailureLabel("closed actor mailbox")
		full := lowerer.runtimeFailureLabel("actor mailbox is full")
		return emitDirectActorSend(machine, closed, full)
	case "builtin:actor_try_receive":
		if err := lowerer.emitExpr(expression.Args[0]); err != nil {
			return err
		}
		return emitDirectActorTryReceive(machine)
	case "builtin:actor_receive_timeout":
		initialDepth := machine.windowsStackDepth
		defer func() { machine.windowsStackDepth = initialDepth }()
		if err := lowerer.emitExpr(expression.Args[0]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50)
		machine.windowsStackDepth += 8
		if err := lowerer.emitExpr(expression.Args[1]); err != nil {
			return err
		}
		duration := lowerer.runtimeFailureLabel("timeout duration cannot be negative")
		negative, continueLabel := machine.newLabel(), machine.newLabel()
		machine.code = append(machine.code, 0x48, 0x85, 0xc0)
		if err := machine.emitConditionalJump(0x88, negative); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x59)
		machine.windowsStackDepth -= 8
		if err := machine.emitJump(continueLabel); err != nil {
			return err
		}
		if err := machine.bind(negative); err != nil {
			return err
		}
		machine.windowsStackDepth = initialDepth + 8
		machine.code = append(machine.code, 0x59)
		machine.windowsStackDepth -= 8
		if err := machine.emitJump(duration); err != nil {
			return err
		}
		if err := machine.bind(continueLabel); err != nil {
			return err
		}
		machine.windowsStackDepth = initialDepth
		timeout := lowerer.runtimeFailureLabel("actor receive timed out")
		closed := lowerer.runtimeFailureLabel("closed actor mailbox")
		return emitDirectActorReceiveTimeout(machine, timeout, closed)
	case "builtin:actor_close":
		if err := lowerer.emitExpr(expression.Args[0]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0xc7, 0x40, 0x10, 1, 0, 0, 0, 0x48, 0x31, 0xc0)
		return nil
	default:
		return fmt.Errorf("direct PE cannot lower builtin %q", expression.CallTarget)
	}
}
