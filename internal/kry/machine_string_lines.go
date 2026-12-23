package kry

// Count lines and compute the packed allocation size excluding the array header.
// Each line has one pointer and one String header. Newlines need no payload space.
func (machine *directMachine) emitStringLinesSize() error {
	loop, next, done := machine.newLabel(), machine.newLabel(), machine.newLabel()
	machine.code = append(machine.code, 0x49, 0x89, 0xc0, 0x4d, 0x8b, 0x08, 0x31, 0xc9, 0xba, 1, 0, 0, 0)
	if err := machine.bind(loop); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x39, 0xc9)
	if err := machine.emitConditionalJump(0x83, done); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x41, 0x80, 0x7c, 0x08, 0x08, 0x0a)
	if err := machine.emitConditionalJump(0x85, next); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0xff, 0xc2)
	if err := machine.bind(next); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0xff, 0xc1)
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

// Fill the packed Array[String] at RAX. R8 is the source and RCX is the line
// count. The source is split on LF, preserving CR and trailing empty lines.
func (machine *directMachine) emitStringLinesContents() error {
	loop, newline, finish := machine.newLabel(), machine.newLabel(), machine.newLabel()
	machine.code = append(machine.code, 0x48, 0x89, 0x08, 0x4d, 0x8b, 0x08, 0x4c, 0x8d, 0x5c, 0xc8, 0x08, 0x4d, 0x8d, 0x53, 0x08, 0x31, 0xc9, 0x31, 0xd2, 0x4c, 0x89, 0x5c, 0xd0, 0x08)
	if err := machine.bind(loop); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x39, 0xc9)
	if err := machine.emitConditionalJump(0x83, finish); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x41, 0x0f, 0xb6, 0x74, 0x08, 0x08, 0x40, 0x80, 0xfe, 0x0a)
	if err := machine.emitConditionalJump(0x84, newline); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x41, 0x88, 0x32, 0x49, 0xff, 0xc2, 0x48, 0xff, 0xc1)
	if err := machine.emitJump(loop); err != nil {
		return err
	}
	if err := machine.bind(newline); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x89, 0xd6, 0x4c, 0x29, 0xde, 0x48, 0x83, 0xee, 0x08, 0x49, 0x89, 0x33,
		0x4d, 0x89, 0xd3, 0x49, 0x83, 0xc2, 0x08, 0x48, 0xff, 0xc2, 0x48, 0xff, 0xc1, 0x4c, 0x89, 0x5c, 0xd0, 0x08)
	if err := machine.emitJump(loop); err != nil {
		return err
	}
	if err := machine.bind(finish); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x89, 0xd6, 0x4c, 0x29, 0xde, 0x48, 0x83, 0xee, 0x08, 0x49, 0x89, 0x33)
	return nil
}

func (builder *kirDirectBuilder) emitStringLines(argument *KIRExpr) error {
	if err := builder.emitExpr(argument); err != nil {
		return err
	}
	machine := builder.machine
	machine.code = append(machine.code, 0x50)
	if err := machine.emitStringLinesSize(); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x52, 0x48, 0x83, 0xc0, 0x08)
	if err := machine.emitConditionalJump(0x82, machine.trapLabel); err != nil {
		return err
	}
	if err := machine.emitELFHeapAllocCall(); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x59, 0x41, 0x58)
	return machine.emitStringLinesContents()
}

func (lowerer *kirPEMachine) emitStringLines(argument MIRRef) error {
	if err := lowerer.emitExpr(argument); err != nil {
		return err
	}
	machine := lowerer.machine
	machine.code = append(machine.code, 0x50)
	machine.windowsStackDepth += 8
	if err := machine.emitStringLinesSize(); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x52)
	machine.windowsStackDepth += 8
	defer func() { machine.windowsStackDepth -= 16 }()
	if err := lowerer.emitByteBufferFromLength(); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x59, 0x41, 0x58)
	return machine.emitStringLinesContents()
}
