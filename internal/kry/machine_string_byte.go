package kry

// Read a byte using the byte offset, preserving the checked Result error.
func (machine *directMachine) emitStringByteRead() (int, int, error) {
	invalid, done := machine.newLabel(), machine.newLabel()
	machine.code = append(machine.code, 0x59, 0x48, 0x8b, 0x11, 0x48, 0x85, 0xc0)
	if err := machine.emitConditionalJump(0x88, invalid); err != nil {
		return 0, 0, err
	}
	machine.code = append(machine.code, 0x48, 0x39, 0xd0)
	if err := machine.emitConditionalJump(0x83, invalid); err != nil {
		return 0, 0, err
	}
	machine.code = append(machine.code, 0x48, 0x0f, 0xb6, 0x44, 0x01, 0x08)
	return invalid, done, nil
}

func (machine *directMachine) finishStringByteRead(invalid, done int, boxError func() error) error {
	if err := machine.emitJump(done); err != nil {
		return err
	}
	if err := machine.bind(invalid); err != nil {
		return err
	}
	machine.emitStringAddress("index out of range")
	if err := boxError(); err != nil {
		return err
	}
	return machine.bind(done)
}

func (builder *kirDirectBuilder) emitStringByteAt(args []*KIRExpr) error {
	machine := builder.machine
	for index, arg := range args {
		if err := builder.emitExpr(arg); err != nil {
			return err
		}
		if index == 0 {
			machine.code = append(machine.code, 0x50)
		}
	}
	invalid, done, err := machine.emitStringByteRead()
	if err != nil {
		return err
	}
	if err := machine.emitBoxCall(0); err != nil {
		return err
	}
	return machine.finishStringByteRead(invalid, done, func() error { return machine.emitBoxCall(1) })
}

func (lowerer *kirPEMachine) emitStringByteAt(args []MIRRef) error {
	machine := lowerer.machine
	if err := lowerer.emitExpr(args[0]); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x50)
	machine.windowsStackDepth += 8
	err := lowerer.emitExpr(args[1])
	machine.windowsStackDepth -= 8
	if err != nil {
		return err
	}
	invalid, done, err := machine.emitStringByteRead()
	if err != nil {
		return err
	}
	if err := lowerer.emitBox(0); err != nil {
		return err
	}
	return machine.finishStringByteRead(invalid, done, func() error { return lowerer.emitBox(1) })
}
