package kry

// Compare every byte of the left operand. Length differences force false and
// compare the left operand with itself, matching the interpreter's behavior.
func (machine *directMachine) emitConstantTimeBytesEqual() error {
	matched, loop, done := machine.newLabel(), machine.newLabel(), machine.newLabel()
	machine.code = append(machine.code, 0x4c, 0x8b, 0x44, 0x24, 0x08, 0x4c, 0x8b, 0x0c, 0x24, 0x4d, 0x8b, 0x10, 0x31, 0xd2, 0x4d, 0x3b, 0x11)
	if err := machine.emitConditionalJump(0x84, matched); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4d, 0x89, 0xc1, 0xba, 1, 0, 0, 0) // compare left with itself
	if err := machine.bind(matched); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x31, 0xc9)
	if err := machine.bind(loop); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x39, 0xd1)
	if err := machine.emitConditionalJump(0x83, done); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x41, 0x0f, 0xb6, 0x74, 0x08, 0x08, 0x41, 0x32, 0x74, 0x09, 0x08, 0x09, 0xf2, 0x48, 0xff, 0xc1)
	if err := machine.emitJump(loop); err != nil {
		return err
	}
	if err := machine.bind(done); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x85, 0xd2, 0x0f, 0x94, 0xc0, 0x48, 0x0f, 0xb6, 0xc0, 0x48, 0x83, 0xc4, 0x10)
	return nil
}

// Copy the XOR of two equal-length Bytes objects into the buffer at RAX.
func (machine *directMachine) emitBytesXORContents() error {
	loop, done := machine.newLabel(), machine.newLabel()
	machine.code = append(machine.code, 0x4c, 0x8b, 0x4c, 0x24, 0x08, 0x4c, 0x8b, 0x04, 0x24, 0x4d, 0x8b, 0x11, 0x31, 0xc9)
	if err := machine.bind(loop); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x39, 0xd1)
	if err := machine.emitConditionalJump(0x83, done); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x41, 0x0f, 0xb6, 0x54, 0x09, 0x08, 0x41, 0x32, 0x54, 0x08, 0x08, 0x88, 0x54, 0x08, 0x08, 0x48, 0xff, 0xc1)
	if err := machine.emitJump(loop); err != nil {
		return err
	}
	if err := machine.bind(done); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x83, 0xc4, 0x10)
	return nil
}

// Compare the lengths of the two Bytes objects on the stack. Leave the
// common length in RAX when they match.
func (machine *directMachine) emitBytesXORLength(invalid int) error {
	machine.code = append(machine.code, 0x48, 0x8b, 0x04, 0x24, 0x48, 0x8b, 0x00, 0x48, 0x8b, 0x4c, 0x24, 0x08, 0x48, 0x3b, 0x01)
	return machine.emitConditionalJump(0x85, invalid)
}

func (builder *kirDirectBuilder) emitByteCrypto(args []*KIRExpr, xor bool) error {
	machine := builder.machine
	for _, argument := range args {
		if err := builder.emitExpr(argument); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50)
	}
	if !xor {
		return machine.emitConstantTimeBytesEqual()
	}
	invalid, done := machine.newLabel(), machine.newLabel()
	if err := machine.emitBytesXORLength(invalid); err != nil {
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
	if err := machine.emitBytesXORContents(); err != nil {
		return err
	}
	if err := machine.emitBoxCall(0); err != nil {
		return err
	}
	if err := machine.emitJump(done); err != nil {
		return err
	}
	if err := machine.bind(invalid); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x83, 0xc4, 0x10)
	machine.emitStringAddress("xor requires equal-length byte sequences")
	if err := machine.emitBoxCall(1); err != nil {
		return err
	}
	return machine.bind(done)
}

func (lowerer *kirPEMachine) emitByteCrypto(args []MIRRef, xor bool) error {
	machine := lowerer.machine
	for _, argument := range args {
		if err := lowerer.emitExpr(argument); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50)
		machine.windowsStackDepth += 8
	}
	defer func() { machine.windowsStackDepth -= len(args) * 8 }()
	if !xor {
		return machine.emitConstantTimeBytesEqual()
	}
	invalid, done := machine.newLabel(), machine.newLabel()
	if err := machine.emitBytesXORLength(invalid); err != nil {
		return err
	}
	if err := lowerer.emitByteBufferFromLength(); err != nil {
		return err
	}
	if err := machine.emitBytesXORContents(); err != nil {
		return err
	}
	machine.windowsStackDepth -= 16
	err := lowerer.emitBox(0)
	machine.windowsStackDepth += 16
	if err != nil {
		return err
	}
	if err := machine.emitJump(done); err != nil {
		return err
	}
	if err := machine.bind(invalid); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x83, 0xc4, 0x10)
	machine.emitStringAddress("xor requires equal-length byte sequences")
	machine.windowsStackDepth -= 16
	err = lowerer.emitBox(1)
	machine.windowsStackDepth += 16
	if err != nil {
		return err
	}
	return machine.bind(done)
}
