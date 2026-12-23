package kry

// The stack contains the separator followed by the Array[String] pointer.
// Return the total byte length in RAX.
func (machine *directMachine) emitArrayJoinLength() error {
	loop, element, done := machine.newLabel(), machine.newLabel(), machine.newLabel()
	machine.code = append(machine.code, 0x4c, 0x8b, 0x44, 0x24, 0x08, 0x4c, 0x8b, 0x0c, 0x24, 0x4d, 0x8b, 0x18, 0x31, 0xc9, 0x31, 0xc0)
	if err := machine.bind(loop); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0x3b, 0x08) // compare index to [r8]
	if err := machine.emitConditionalJump(0x83, done); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x85, 0xc9)
	if err := machine.emitConditionalJump(0x84, element); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0x03, 0x01) // add rax, [r9] (separator length)
	if err := machine.emitConditionalJump(0x82, machine.trapLabel); err != nil {
		return err
	}
	if err := machine.bind(element); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0x8b, 0x54, 0xc8, 0x08, 0x48, 0x03, 0x02)
	if err := machine.emitConditionalJump(0x82, machine.trapLabel); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0xff, 0xc1)
	if err := machine.emitJump(loop); err != nil {
		return err
	}
	return machine.bind(done)
}

// Copy the String in RSI into the destination at RAX+8+RDX.
func (machine *directMachine) emitArrayJoinCopy() error {
	loop, done := machine.newLabel(), machine.newLabel()
	machine.code = append(machine.code, 0x48, 0x8b, 0x0e, 0x31, 0xff)
	if err := machine.bind(loop); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x39, 0xcf)
	if err := machine.emitConditionalJump(0x83, done); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x44, 0x8a, 0x4c, 0x3e, 0x08, 0x44, 0x88, 0x4c, 0x10, 0x08, 0x48, 0xff, 0xc7, 0x48, 0xff, 0xc2)
	if err := machine.emitJump(loop); err != nil {
		return err
	}
	return machine.bind(done)
}

// Fill the allocated String at RAX and discard the two arguments.
func (machine *directMachine) emitArrayJoinContents() error {
	loop, element, done := machine.newLabel(), machine.newLabel(), machine.newLabel()
	machine.code = append(machine.code, 0x4c, 0x8b, 0x44, 0x24, 0x08, 0x4d, 0x8b, 0x18, 0x45, 0x31, 0xd2, 0x31, 0xd2)
	if err := machine.bind(loop); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4d, 0x39, 0xda)
	if err := machine.emitConditionalJump(0x83, done); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4d, 0x85, 0xd2)
	if err := machine.emitConditionalJump(0x84, element); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x8b, 0x34, 0x24)
	if err := machine.emitArrayJoinCopy(); err != nil {
		return err
	}
	if err := machine.bind(element); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4b, 0x8b, 0x74, 0xd0, 0x08)
	if err := machine.emitArrayJoinCopy(); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc2)
	if err := machine.emitJump(loop); err != nil {
		return err
	}
	if err := machine.bind(done); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x83, 0xc4, 0x10)
	return nil
}

func (builder *kirDirectBuilder) emitArrayJoin(args []*KIRExpr) error {
	machine := builder.machine
	if err := builder.emitExpr(args[0]); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x50)
	if err := builder.emitExpr(args[1]); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x50)
	if err := machine.emitArrayJoinLength(); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x50, 0x48, 0x83, 0xc0, 0x08)
	if err := machine.emitConditionalJump(0x82, machine.trapLabel); err != nil {
		return err
	}
	if err := machine.emitELFHeapAllocCall(); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x59, 0x48, 0x89, 0x08)
	return machine.emitArrayJoinContents()
}

func (lowerer *kirPEMachine) emitArrayJoin(args []MIRRef) error {
	machine := lowerer.machine
	if err := lowerer.emitExpr(args[0]); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x50)
	machine.windowsStackDepth += 8
	defer func() { machine.windowsStackDepth -= 8 }()
	if err := lowerer.emitExpr(args[1]); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x50)
	machine.windowsStackDepth += 8
	defer func() { machine.windowsStackDepth -= 8 }()
	if err := machine.emitArrayJoinLength(); err != nil {
		return err
	}
	if err := lowerer.emitByteBufferFromLength(); err != nil {
		return err
	}
	return machine.emitArrayJoinContents()
}
