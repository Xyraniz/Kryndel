package kry

// Allocate a packed Bytes object with the length in RAX.
func (lowerer *kirPEMachine) emitByteBufferFromLength() error {
	machine := lowerer.machine
	frame := 48 + (16-machine.windowsStackDepth%16)%16
	machine.code = append(machine.code, 0x48, 0x83, 0xec, byte(frame), 0x48, 0x89, 0x44, 0x24, 0x20)
	machine.windowsStackDepth += frame
	defer func() { machine.windowsStackDepth -= frame }()
	machine.emitPEImportedCall(peImportGetProcessHeap)
	machine.code = append(machine.code, 0x48, 0x85, 0xc0)
	if err := machine.emitConditionalJump(0x84, machine.trapLabel); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x48, 0x89, 0xc1, 0x31, 0xd2,
		0x4c, 0x8b, 0x44, 0x24, 0x20, 0x49, 0x83, 0xc0, 0x08,
	)
	if err := machine.emitConditionalJump(0x82, machine.trapLabel); err != nil {
		return err
	}
	machine.emitPEImportedCall(peImportHeapAlloc)
	machine.code = append(machine.code, 0x48, 0x85, 0xc0)
	if err := machine.emitConditionalJump(0x84, machine.trapLabel); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x48, 0x8b, 0x4c, 0x24, 0x20, 0x48, 0x89, 0x08,
		0x48, 0x83, 0xc4, byte(frame),
	)
	return nil
}

func (lowerer *kirPEMachine) emitBytesFromArray(argument MIRRef, checkRange bool) error {
	if err := lowerer.emitExpr(argument); err != nil {
		return err
	}
	machine := lowerer.machine
	machine.code = append(machine.code, 0x50, 0x48, 0x8b, 0x00) // source, length
	machine.windowsStackDepth += 8
	defer func() { machine.windowsStackDepth -= 8 }()
	if err := lowerer.emitByteBufferFromLength(); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x8b, 0x04, 0x24, 0x49, 0x8b, 0x08) // source, length
	loop, done := machine.newLabel(), machine.newLabel()
	if err := machine.bind(loop); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x85, 0xc9)
	if err := machine.emitConditionalJump(0x84, done); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0xff, 0xc9, 0x49, 0x8b, 0x54, 0xc8, 0x08)
	if checkRange {
		machine.code = append(machine.code, 0x48, 0x81, 0xfa, 0xff, 0, 0, 0)
		if err := machine.emitConditionalJump(0x87, lowerer.runtimeFailureLabel("bytes element must be in range 0..255")); err != nil {
			return err
		}
	}
	machine.code = append(machine.code, 0x88, 0x54, 0x08, 0x08) // packed byte
	if err := machine.emitJump(loop); err != nil {
		return err
	}
	if err := machine.bind(done); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x83, 0xc4, 0x08)
	return nil
}

func (lowerer *kirPEMachine) emitBytesToArray(argument MIRRef) error {
	if err := lowerer.emitExpr(argument); err != nil {
		return err
	}
	machine := lowerer.machine
	machine.code = append(machine.code, 0x50, 0x48, 0x8b, 0x00)
	machine.windowsStackDepth += 8
	defer func() { machine.windowsStackDepth -= 8 }()
	if err := lowerer.emitArrayAllocFromLength(); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x8b, 0x04, 0x24, 0x49, 0x8b, 0x08)
	loop, done := machine.newLabel(), machine.newLabel()
	if err := machine.bind(loop); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x85, 0xc9)
	if err := machine.emitConditionalJump(0x84, done); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0xff, 0xc9, 0x41, 0x0f, 0xb6, 0x54, 0x08, 0x08, 0x48, 0x89, 0x54, 0xc8, 0x08)
	if err := machine.emitJump(loop); err != nil {
		return err
	}
	if err := machine.bind(done); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x83, 0xc4, 0x08)
	return nil
}
