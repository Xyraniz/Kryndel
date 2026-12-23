package kry

// array_set evaluates all arguments, then returns a new array or an error.
func (lowerer *kirPEMachine) emitArraySet(expression *kirPEExpression) error {
	machine := lowerer.machine
	initialDepth := machine.windowsStackDepth
	defer func() { machine.windowsStackDepth = initialDepth }()
	machine.code = append(machine.code, 0x48, 0x83, 0xec, 0x20)
	machine.windowsStackDepth += 32
	for index, argument := range expression.Args {
		if err := lowerer.emitExpr(argument); err != nil {
			return err
		}
		switch index {
		case 0:
			machine.code = append(machine.code, 0x48, 0x89, 0x04, 0x24)
		case 1:
			machine.code = append(machine.code, 0x48, 0x89, 0x44, 0x24, 0x08)
		case 2:
			machine.code = append(machine.code, 0x48, 0x89, 0x44, 0x24, 0x10)
		}
	}
	invalid, done := machine.newLabel(), machine.newLabel()
	machine.code = append(machine.code, 0x48, 0x8b, 0x4c, 0x24, 0x08, 0x48, 0x85, 0xc9)
	if err := machine.emitConditionalJump(0x88, invalid); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x8b, 0x04, 0x24, 0x48, 0x3b, 0x08)
	if err := machine.emitConditionalJump(0x83, invalid); err != nil {
		return err
	}
	// Allocate a matching array while the source pointer is on top of the stack.
	machine.code = append(machine.code, 0x50)
	machine.windowsStackDepth += 8
	if err := lowerer.emitArrayCopyFromStack(); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x48, 0x83, 0xc4, 0x08, // discard source
		0x48, 0x8b, 0x4c, 0x24, 0x08, // index
		0x48, 0x8b, 0x54, 0x24, 0x10, // replacement
		0x48, 0x89, 0x54, 0xc8, 0x08, // destination[index] = replacement
		0x48, 0x83, 0xc4, 0x20,
	)
	machine.windowsStackDepth = initialDepth
	if err := lowerer.emitBox(0); err != nil {
		return err
	}
	if err := machine.emitJump(done); err != nil {
		return err
	}
	if err := machine.bind(invalid); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x83, 0xc4, 0x20)
	machine.emitStringAddress("array index out of range")
	if err := lowerer.emitBox(1); err != nil {
		return err
	}
	return machine.bind(done)
}

// Copy the array at the top of the stack, leaving the source pointer in place.
func (lowerer *kirPEMachine) emitArrayCopyFromStack() error {
	machine := lowerer.machine
	if err := lowerer.emitArrayAllocFromSource(); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x4c, 0x8b, 0x04, 0x24, // r8 = source
		0x49, 0x8b, 0x08, 0x49, 0x83, 0xc0, 0x08, // length, source data
		0x4c, 0x8d, 0x48, 0x08, // r9 = destination data
	)
	loop, copied := machine.newLabel(), machine.newLabel()
	if err := machine.bind(loop); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x85, 0xc9)
	if err := machine.emitConditionalJump(0x84, copied); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x4d, 0x8b, 0x10, 0x4d, 0x89, 0x11,
		0x49, 0x83, 0xc0, 0x08, 0x49, 0x83, 0xc1, 0x08, 0x48, 0xff, 0xc9,
	)
	if err := machine.emitJump(loop); err != nil {
		return err
	}
	return machine.bind(copied)
}
