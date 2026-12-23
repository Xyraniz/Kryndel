package kry

// Compute the sign of the signed Int in RAX.
func (machine *directMachine) emitIntegerSign() {
	machine.code = append(machine.code, 0x48, 0x85, 0xc0, 0x0f, 0x9f, 0xc0, 0x0f, 0x9c, 0xc2,
		0x48, 0x0f, 0xb6, 0xc0, 0x48, 0x0f, 0xb6, 0xd2, 0x48, 0x29, 0xd0)
}

// The stack contains upper, lower, value. Evaluate the bounds before clamping.
func (machine *directMachine) emitIntegerClamp(failure int) error {
	machine.code = append(machine.code, 0x5a, 0x59, 0x58, 0x48, 0x39, 0xd1)
	if err := machine.emitConditionalJump(0x8f, failure); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x39, 0xc8, 0x48, 0x0f, 0x4c, 0xc1,
		0x48, 0x39, 0xd0, 0x48, 0x0f, 0x4f, 0xc2)
	return nil
}

func (builder *kirDirectBuilder) emitIntegerClampCall(expression *KIRExpr, args []*KIRExpr) error {
	machine := builder.machine
	for _, argument := range args {
		if err := builder.emitExpr(argument); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50)
	}
	return machine.emitIntegerClamp(builder.diag(expression, CatRuntime, "clamp lower bound exceeds upper bound"))
}

func (lowerer *kirPEMachine) emitIntegerClampCall(args []MIRRef) error {
	machine := lowerer.machine
	depth := machine.windowsStackDepth
	defer func() { machine.windowsStackDepth = depth }()
	for _, argument := range args {
		if err := lowerer.emitExpr(argument); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50)
		machine.windowsStackDepth += 8
	}
	machine.windowsStackDepth = depth
	return machine.emitIntegerClamp(lowerer.runtimeFailureLabel("clamp lower bound exceeds upper bound"))
}
