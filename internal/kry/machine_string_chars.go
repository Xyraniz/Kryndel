package kry

// Count UTF-8 code points and the bytes needed for a packed Array[String].
// RAX receives the size excluding the array header, RDX the element count.
func (machine *directMachine) emitStringCharsSize() error {
	loop, next, done := machine.newLabel(), machine.newLabel(), machine.newLabel()
	machine.code = append(machine.code, 0x49, 0x89, 0xc0, 0x4d, 0x8b, 0x08, 0x45, 0x31, 0xd2, 0x31, 0xd2)
	if err := machine.bind(loop); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4d, 0x39, 0xca)
	if err := machine.emitConditionalJump(0x83, done); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x43, 0x0f, 0xb6, 0x74, 0x10, 0x08, 0x83, 0xe6, 0xc0, 0x81, 0xfe, 0x80, 0, 0, 0)
	if err := machine.emitConditionalJump(0x84, next); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0xff, 0xc2)
	if err := machine.bind(next); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc2)
	if err := machine.emitJump(loop); err != nil {
		return err
	}
	if err := machine.bind(done); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x89, 0xd0, 0x48, 0x6b, 0xc0, 0x10)
	if err := machine.emitConditionalJump(0x80, machine.trapLabel); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x01, 0xc8)
	return machine.emitConditionalJump(0x82, machine.trapLabel)
}

// RAX is the allocation, RCX the count and R8 the original string.
func (machine *directMachine) emitStringCharsContents() error {
	loop, width2, width3, width4, ready := machine.newLabel(), machine.newLabel(), machine.newLabel(), machine.newLabel(), machine.newLabel()
	copyLoop, done := machine.newLabel(), machine.newLabel()
	machine.code = append(machine.code, 0x48, 0x89, 0x08, 0x49, 0x8b, 0x10, 0x4c, 0x8d, 0x54, 0xc8, 0x08, 0x45, 0x31, 0xc9, 0x45, 0x31, 0xdb)
	if err := machine.bind(loop); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0x39, 0xd1)
	if err := machine.emitConditionalJump(0x83, done); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x43, 0x0f, 0xb6, 0x74, 0x08, 0x08, 0xb9, 1, 0, 0, 0, 0x81, 0xfe, 0xc0, 0, 0, 0)
	if err := machine.emitConditionalJump(0x83, width2); err != nil {
		return err
	}
	if err := machine.emitJump(ready); err != nil {
		return err
	}
	if err := machine.bind(width2); err != nil {
		return err
	}
	machine.code = append(machine.code, 0xb9, 2, 0, 0, 0, 0x81, 0xfe, 0xe0, 0, 0, 0)
	if err := machine.emitConditionalJump(0x83, width3); err != nil {
		return err
	}
	if err := machine.emitJump(ready); err != nil {
		return err
	}
	if err := machine.bind(width3); err != nil {
		return err
	}
	machine.code = append(machine.code, 0xb9, 3, 0, 0, 0, 0x81, 0xfe, 0xf0, 0, 0, 0)
	if err := machine.emitConditionalJump(0x83, width4); err != nil {
		return err
	}
	if err := machine.emitJump(ready); err != nil {
		return err
	}
	if err := machine.bind(width4); err != nil {
		return err
	}
	machine.code = append(machine.code, 0xb9, 4, 0, 0, 0)
	if err := machine.bind(ready); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0x89, 0x0a, 0x4e, 0x89, 0x54, 0xd8, 0x08, 0x49, 0x83, 0xc2, 0x08, 0x49, 0xff, 0xc3)
	if err := machine.bind(copyLoop); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x43, 0x8a, 0x74, 0x08, 0x08, 0x41, 0x88, 0x32, 0x49, 0xff, 0xc1, 0x49, 0xff, 0xc2, 0x48, 0xff, 0xc9)
	if err := machine.emitConditionalJump(0x85, copyLoop); err != nil {
		return err
	}
	if err := machine.emitJump(loop); err != nil {
		return err
	}
	return machine.bind(done)
}

func (lowerer *kirPEMachine) emitStringChars(argument MIRRef) error {
	if err := lowerer.emitExpr(argument); err != nil {
		return err
	}
	machine := lowerer.machine
	machine.code = append(machine.code, 0x50)
	machine.windowsStackDepth += 8
	defer func() { machine.windowsStackDepth -= 16 }()
	if err := machine.emitStringCharsSize(); err != nil {
		machine.windowsStackDepth += 8
		return err
	}
	machine.code = append(machine.code, 0x52)
	machine.windowsStackDepth += 8
	if err := lowerer.emitByteBufferFromLength(); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x59, 0x41, 0x58)
	return machine.emitStringCharsContents()
}
