package kry

// Compute the padding byte count from the requested Unicode width. Inputs
// remain on the stack as fill, width, source. RDX receives the padding size
// and RAX the total output size when padding is needed.
func (machine *directMachine) emitStringPadSize(badWidth, badFill, unchanged int) error {
	loop, advance, count, done := machine.newLabel(), machine.newLabel(), machine.newLabel(), machine.newLabel()
	machine.code = append(machine.code, 0x48, 0x8b, 0x44, 0x24, 0x08, 0x48, 0x3d, 0x40, 0x42, 0x0f, 0x00)
	if err := machine.emitConditionalJump(0x87, badWidth); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x8b, 0x04, 0x24, 0x48, 0x83, 0x38, 0x00)
	if err := machine.emitConditionalJump(0x84, badFill); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x8b, 0x44, 0x24, 0x10)
	if err := machine.emitStringCodepointCount(); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x8b, 0x5c, 0x24, 0x08, 0x49, 0x29, 0xc3)
	if err := machine.emitConditionalJump(0x8e, unchanged); err != nil {
		return err
	}
	// Scan the cyclic fill, stopping at the next scalar boundary once the
	// required number of scalars has been included.
	machine.code = append(machine.code, 0x4c, 0x8b, 0x04, 0x24, 0x4d, 0x8b, 0x08, 0x31, 0xc9, 0x31, 0xd2)
	if err := machine.bind(loop); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x39, 0xc9)
	if err := machine.emitConditionalJump(0x85, advance); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x31, 0xc9)
	if err := machine.bind(advance); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x45, 0x0f, 0xb6, 0x54, 0x08, 0x08, 0x41, 0x83, 0xe2, 0xc0, 0x41, 0x80, 0xfa, 0x80)
	if err := machine.emitConditionalJump(0x84, count); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4d, 0x85, 0xdb)
	if err := machine.emitConditionalJump(0x84, done); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xcb)
	if err := machine.bind(count); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0xff, 0xc1, 0x48, 0xff, 0xc2)
	if err := machine.emitJump(loop); err != nil {
		return err
	}
	if err := machine.bind(done); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x8b, 0x44, 0x24, 0x10, 0x48, 0x8b, 0x00, 0x48, 0x01, 0xd0)
	return machine.emitConditionalJump(0x82, machine.trapLabel)
}

// Copy R9 bytes cyclically from the String in R8 to the cursor in RDI.
func (machine *directMachine) emitPadCopy() error {
	loop, next, done := machine.newLabel(), machine.newLabel(), machine.newLabel()
	machine.code = append(machine.code, 0x4d, 0x8b, 0x18, 0x31, 0xc9, 0x31, 0xd2)
	if err := machine.bind(loop); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x39, 0xc9)
	if err := machine.emitConditionalJump(0x83, done); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x39, 0xda)
	if err := machine.emitConditionalJump(0x85, next); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x31, 0xd2)
	if err := machine.bind(next); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x41, 0x8a, 0x44, 0x10, 0x08, 0x88, 0x07,
		0x48, 0xff, 0xc7, 0x48, 0xff, 0xc1, 0x48, 0xff, 0xc2)
	if err := machine.emitJump(loop); err != nil {
		return err
	}
	return machine.bind(done)
}

// RAX is the allocated output. The stack holds padding size, fill, width,
// and source. Copy the two pieces in the requested order.
func (machine *directMachine) emitStringPadContents(start bool) error {
	machine.code = append(machine.code, 0x50, 0x48, 0x8d, 0x78, 0x08)
	for index := 0; index < 2; index++ {
		fill := (index == 0) == start
		if fill {
			machine.code = append(machine.code, 0x4c, 0x8b, 0x44, 0x24, 0x10, 0x4c, 0x8b, 0x4c, 0x24, 0x08)
		} else {
			machine.code = append(machine.code, 0x4c, 0x8b, 0x44, 0x24, 0x20, 0x4d, 0x8b, 0x08)
		}
		if err := machine.emitPadCopy(); err != nil {
			return err
		}
	}
	machine.code = append(machine.code, 0x58, 0x48, 0x83, 0xc4, 0x20)
	return nil
}

func (machine *directMachine) emitStringPad(start bool, allocate func() error, box func(byte) error) error {
	badWidth, badFill, unchanged, done := machine.newLabel(), machine.newLabel(), machine.newLabel(), machine.newLabel()
	if err := machine.emitStringPadSize(badWidth, badFill, unchanged); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x52) // padding byte count
	if err := allocate(); err != nil {
		return err
	}
	if err := machine.emitStringPadContents(start); err != nil {
		return err
	}
	if err := box(0); err != nil {
		return err
	}
	if err := machine.emitJump(done); err != nil {
		return err
	}
	if err := machine.bind(unchanged); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x8b, 0x44, 0x24, 0x10, 0x48, 0x83, 0xc4, 0x18)
	if err := box(0); err != nil {
		return err
	}
	if err := machine.emitJump(done); err != nil {
		return err
	}
	for _, failure := range []struct {
		label int
		text  string
	}{{badWidth, "pad width out of range"}, {badFill, "pad fill must not be empty"}} {
		if err := machine.bind(failure.label); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x83, 0xc4, 0x18)
		machine.emitStringAddress(failure.text)
		if err := box(1); err != nil {
			return err
		}
		if err := machine.emitJump(done); err != nil {
			return err
		}
	}
	return machine.bind(done)
}

func (builder *kirDirectBuilder) emitStringPad(args []*KIRExpr, start bool) error {
	machine := builder.machine
	for _, argument := range args {
		if err := builder.emitExpr(argument); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50)
	}
	allocate := func() error {
		machine.code = append(machine.code, 0x50, 0x48, 0x83, 0xc0, 0x08)
		if err := machine.emitConditionalJump(0x82, machine.trapLabel); err != nil {
			return err
		}
		if err := machine.emitELFHeapAllocCall(); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x59, 0x48, 0x89, 0x08)
		return nil
	}
	return machine.emitStringPad(start, allocate, func(tag byte) error { return machine.emitBoxCall(uint64(tag)) })
}

func (lowerer *kirPEMachine) emitStringPad(args []MIRRef, start bool) error {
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
	allocate := func() error {
		machine.windowsStackDepth += 8
		return lowerer.emitByteBufferFromLength()
	}
	box := func(tag byte) error {
		machine.windowsStackDepth = depth
		return lowerer.emitBox(tag)
	}
	return machine.emitStringPad(start, allocate, box)
}
