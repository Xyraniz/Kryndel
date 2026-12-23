package kry

// Write lowercase hexadecimal into the newly allocated String at RAX.
// The source Bytes pointer is on the stack and is removed before returning.
func (machine *directMachine) emitHexEncodeContents() error {
	loop, highReady, lowReady, done := machine.newLabel(), machine.newLabel(), machine.newLabel(), machine.newLabel()
	machine.code = append(machine.code, 0x4c, 0x8b, 0x04, 0x24, 0x4d, 0x8b, 0x08, 0x31, 0xc9) // r8=source, r9=length, rcx=index
	if err := machine.bind(loop); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x39, 0xc9)
	if err := machine.emitConditionalJump(0x83, done); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x41, 0x0f, 0xb6, 0x54, 0x08, 0x08, 0x41, 0x89, 0xd2, 0x41, 0xc1, 0xea, 0x04, 0x83, 0xe2, 0x0f, 0x41, 0x89, 0xd3)
	for _, digit := range []struct {
		register byte
		ready    int
	}{{0xc2, highReady}, {0xc3, lowReady}} {
		machine.code = append(machine.code, 0x41, 0x80, digit.register, 0x30, 0x41, 0x80, digit.register+0x38, 0x39)
		if err := machine.emitConditionalJump(0x86, digit.ready); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x41, 0x80, digit.register, 0x27)
		if err := machine.bind(digit.ready); err != nil {
			return err
		}
	}
	machine.code = append(machine.code, 0x44, 0x88, 0x54, 0x48, 0x08, 0x44, 0x88, 0x5c, 0x48, 0x09, 0x48, 0xff, 0xc1)
	if err := machine.emitJump(loop); err != nil {
		return err
	}
	if err := machine.bind(done); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x83, 0xc4, 0x08)
	return nil
}

// RAX contains the source Bytes object.
func (machine *directMachine) emitHexEncodeELF() error {
	machine.code = append(machine.code, 0x50, 0x48, 0x8b, 0x00, 0x48, 0x01, 0xc0)
	if err := machine.emitConditionalJump(0x82, machine.trapLabel); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x83, 0xc0, 0x08)
	if err := machine.emitConditionalJump(0x82, machine.trapLabel); err != nil {
		return err
	}
	if err := machine.emitELFHeapAllocCall(); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x8b, 0x04, 0x24, 0x4d, 0x8b, 0x08, 0x4d, 0x01, 0xc9, 0x4c, 0x89, 0x08)
	return machine.emitHexEncodeContents()
}

func (lowerer *kirPEMachine) emitHexEncode(argument MIRRef) error {
	if err := lowerer.emitExpr(argument); err != nil {
		return err
	}
	machine := lowerer.machine
	machine.code = append(machine.code, 0x50, 0x48, 0x8b, 0x00, 0x48, 0x01, 0xc0)
	machine.windowsStackDepth += 8
	defer func() { machine.windowsStackDepth -= 8 }()
	if err := machine.emitConditionalJump(0x82, machine.trapLabel); err != nil {
		return err
	}
	if err := lowerer.emitByteBufferFromLength(); err != nil {
		return err
	}
	return machine.emitHexEncodeContents()
}

// Convert the ASCII character in EDX to a nibble, or branch to invalid.
func (machine *directMachine) emitHexNibble(invalid int) error {
	digit, upper, done := machine.newLabel(), machine.newLabel(), machine.newLabel()
	machine.code = append(machine.code, 0x83, 0xfa, '0')
	if err := machine.emitConditionalJump(0x82, invalid); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x83, 0xfa, '9')
	if err := machine.emitConditionalJump(0x86, digit); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x83, 0xfa, 'A')
	if err := machine.emitConditionalJump(0x82, invalid); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x83, 0xfa, 'F')
	if err := machine.emitConditionalJump(0x86, upper); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x83, 0xfa, 'a')
	if err := machine.emitConditionalJump(0x82, invalid); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x83, 0xfa, 'f')
	if err := machine.emitConditionalJump(0x87, invalid); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x83, 0xea, 87)
	if err := machine.emitJump(done); err != nil {
		return err
	}
	if err := machine.bind(upper); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x83, 0xea, 55)
	if err := machine.emitJump(done); err != nil {
		return err
	}
	if err := machine.bind(digit); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x83, 0xea, 48)
	return machine.bind(done)
}

// Decode the source String on the stack into the Bytes buffer at RAX.
// On failure the source remains on the stack for the caller to discard.
func (machine *directMachine) emitHexDecodeContents(invalid int) error {
	loop, done := machine.newLabel(), machine.newLabel()
	machine.code = append(machine.code, 0x4c, 0x8b, 0x04, 0x24, 0x4d, 0x8b, 0x08, 0x49, 0xd1, 0xe9, 0x31, 0xc9)
	if err := machine.bind(loop); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x39, 0xc9)
	if err := machine.emitConditionalJump(0x83, done); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x41, 0x0f, 0xb6, 0x54, 0x48, 0x08)
	if err := machine.emitHexNibble(invalid); err != nil {
		return err
	}
	machine.code = append(machine.code, 0xc1, 0xe2, 0x04, 0x41, 0x89, 0xd3, 0x41, 0x0f, 0xb6, 0x54, 0x48, 0x09)
	if err := machine.emitHexNibble(invalid); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x44, 0x09, 0xda, 0x88, 0x54, 0x08, 0x08, 0x48, 0xff, 0xc1)
	if err := machine.emitJump(loop); err != nil {
		return err
	}
	if err := machine.bind(done); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x83, 0xc4, 0x08)
	return nil
}

func (machine *directMachine) emitHexDecodeELF() error {
	invalid, done := machine.newLabel(), machine.newLabel()
	machine.code = append(machine.code, 0x50, 0x48, 0x8b, 0x00, 0xa8, 0x01)
	if err := machine.emitConditionalJump(0x85, invalid); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0xd1, 0xe8, 0x48, 0x83, 0xc0, 0x08)
	if err := machine.emitConditionalJump(0x82, machine.trapLabel); err != nil {
		return err
	}
	if err := machine.emitELFHeapAllocCall(); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x8b, 0x04, 0x24, 0x4d, 0x8b, 0x08, 0x49, 0xd1, 0xe9, 0x4c, 0x89, 0x08)
	if err := machine.emitHexDecodeContents(invalid); err != nil {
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
	machine.code = append(machine.code, 0x48, 0x83, 0xc4, 0x08)
	machine.emitStringAddress("invalid hex")
	if err := machine.emitBoxCall(1); err != nil {
		return err
	}
	return machine.bind(done)
}

func (lowerer *kirPEMachine) emitHexDecode(argument MIRRef) error {
	if err := lowerer.emitExpr(argument); err != nil {
		return err
	}
	machine := lowerer.machine
	invalid, done := machine.newLabel(), machine.newLabel()
	machine.code = append(machine.code, 0x50, 0x48, 0x8b, 0x00, 0xa8, 0x01)
	machine.windowsStackDepth += 8
	defer func() { machine.windowsStackDepth -= 8 }()
	if err := machine.emitConditionalJump(0x85, invalid); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0xd1, 0xe8)
	if err := lowerer.emitByteBufferFromLength(); err != nil {
		return err
	}
	if err := machine.emitHexDecodeContents(invalid); err != nil {
		return err
	}
	// The source has been popped on this path before the box allocation.
	machine.windowsStackDepth -= 8
	err := lowerer.emitBox(0)
	machine.windowsStackDepth += 8
	if err != nil {
		return err
	}
	if err := machine.emitJump(done); err != nil {
		return err
	}
	if err := machine.bind(invalid); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x83, 0xc4, 0x08)
	machine.emitStringAddress("invalid hex")
	machine.windowsStackDepth -= 8
	err = lowerer.emitBox(1)
	machine.windowsStackDepth += 8
	if err != nil {
		return err
	}
	return machine.bind(done)
}
