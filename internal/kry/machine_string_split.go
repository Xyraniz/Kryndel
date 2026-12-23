package kry

// Match the nonempty separator in R10/R11 at byte offset RCX of the String in
// R8/R9. The caller chooses the two destinations and preserves RAX/RDX if needed.
func (machine *directMachine) emitStringSplitMatch(matched, missed int) error {
	loop := machine.newLabel()
	machine.code = append(machine.code, 0x4c, 0x89, 0xc8, 0x48, 0x29, 0xc8, 0x4c, 0x39, 0xd8)
	if err := machine.emitConditionalJump(0x82, missed); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x31, 0xc0)
	if err := machine.bind(loop); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x39, 0xd8)
	if err := machine.emitConditionalJump(0x84, matched); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x8d, 0x14, 0x01, 0x41, 0x0f, 0xb6, 0x54, 0x10, 0x08, 0x41, 0x3a, 0x54, 0x02, 0x08)
	if err := machine.emitConditionalJump(0x85, missed); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0xff, 0xc0)
	return machine.emitJump(loop)
}

// Count output parts and calculate the packed allocation size excluding the
// array header. RDX receives the count and RAX the size.
func (machine *directMachine) emitStringSplitSize() error {
	empty, matched, missed, done := machine.newLabel(), machine.newLabel(), machine.newLabel(), machine.newLabel()
	emptyLoop, emptyNext, loop := machine.newLabel(), machine.newLabel(), machine.newLabel()
	machine.code = append(machine.code, 0x4c, 0x8b, 0x44, 0x24, 0x08, 0x4c, 0x8b, 0x14, 0x24, 0x4d, 0x8b, 0x08, 0x4d, 0x8b, 0x1a, 0x31, 0xc9, 0x4d, 0x85, 0xdb)
	if err := machine.emitConditionalJump(0x84, empty); err != nil {
		return err
	}
	machine.code = append(machine.code, 0xbe, 1, 0, 0, 0)
	if err := machine.bind(loop); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x39, 0xc9)
	if err := machine.emitConditionalJump(0x83, done); err != nil {
		return err
	}
	if err := machine.emitStringSplitMatch(matched, missed); err != nil {
		return err
	}
	if err := machine.bind(matched); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0xff, 0xc6, 0x4c, 0x01, 0xd9)
	if err := machine.emitJump(loop); err != nil {
		return err
	}
	if err := machine.bind(missed); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0xff, 0xc1)
	if err := machine.emitJump(loop); err != nil {
		return err
	}
	if err := machine.bind(empty); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x31, 0xf6)
	if err := machine.bind(emptyLoop); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x39, 0xc9)
	if err := machine.emitConditionalJump(0x83, done); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x41, 0x0f, 0xb6, 0x54, 0x08, 0x08, 0x83, 0xe2, 0xc0, 0x80, 0xfa, 0x80)
	if err := machine.emitConditionalJump(0x84, emptyNext); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0xff, 0xc6)
	if err := machine.bind(emptyNext); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0xff, 0xc1)
	if err := machine.emitJump(emptyLoop); err != nil {
		return err
	}
	if err := machine.bind(done); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x89, 0xf2, 0x48, 0x89, 0xf0, 0x48, 0x6b, 0xc0, 0x10)
	if err := machine.emitConditionalJump(0x80, machine.trapLabel); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x01, 0xc8)
	return machine.emitConditionalJump(0x82, machine.trapLabel)
}

// Fill the packed array in RAX using RCX parts, R8 source, and R10 separator.
func (machine *directMachine) emitStringSplitContents() error {
	loop, copyByte, boundary, finish, done := machine.newLabel(), machine.newLabel(), machine.newLabel(), machine.newLabel(), machine.newLabel()
	empty, matched, missed := machine.newLabel(), machine.newLabel(), machine.newLabel()
	machine.code = append(machine.code, 0x48, 0x89, 0x08, 0x48, 0x85, 0xc9)
	if err := machine.emitConditionalJump(0x84, done); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4d, 0x8b, 0x08, 0x4d, 0x8b, 0x1a, 0x48, 0x8d, 0x7c, 0xc8, 0x08, 0x48, 0x8d, 0x77, 0x08, 0x31, 0xc9, 0x31, 0xd2, 0x48, 0x89, 0x7c, 0xd0, 0x08)
	if err := machine.bind(loop); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x39, 0xc9)
	if err := machine.emitConditionalJump(0x83, finish); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4d, 0x85, 0xdb)
	if err := machine.emitConditionalJump(0x84, empty); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x50, 0x52)
	if err := machine.emitStringSplitMatch(matched, missed); err != nil {
		return err
	}
	if err := machine.bind(matched); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x5a, 0x58, 0x4c, 0x01, 0xd9)
	if err := machine.emitJump(boundary); err != nil {
		return err
	}
	if err := machine.bind(missed); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x5a, 0x58)
	if err := machine.emitJump(copyByte); err != nil {
		return err
	}
	if err := machine.bind(empty); err != nil {
		return err
	}
	// An empty separator splits between UTF-8 scalars.
	machine.code = append(machine.code, 0x48, 0x85, 0xc9)
	if err := machine.emitConditionalJump(0x84, copyByte); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x52, 0x41, 0x0f, 0xb6, 0x54, 0x08, 0x08, 0x83, 0xe2, 0xc0, 0x80, 0xfa, 0x80, 0x5a)
	if err := machine.emitConditionalJump(0x84, copyByte); err != nil {
		return err
	}
	if err := machine.bind(boundary); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x50, 0x48, 0x89, 0xf0, 0x48, 0x29, 0xf8, 0x48, 0x83, 0xe8, 0x08, 0x48, 0x89, 0x07, 0x58,
		0x48, 0x89, 0xf7, 0x48, 0x83, 0xc6, 0x08, 0x48, 0xff, 0xc2, 0x48, 0x89, 0x7c, 0xd0, 0x08)
	machine.code = append(machine.code, 0x4d, 0x85, 0xdb)
	if err := machine.emitConditionalJump(0x84, copyByte); err != nil {
		return err
	}
	if err := machine.emitJump(loop); err != nil {
		return err
	}
	if err := machine.bind(copyByte); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x50, 0x41, 0x8a, 0x44, 0x08, 0x08, 0x88, 0x06, 0x58, 0x48, 0xff, 0xc6, 0x48, 0xff, 0xc1)
	if err := machine.emitJump(loop); err != nil {
		return err
	}
	if err := machine.bind(finish); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x50, 0x48, 0x89, 0xf0, 0x48, 0x29, 0xf8, 0x48, 0x83, 0xe8, 0x08, 0x48, 0x89, 0x07, 0x58)
	return machine.bind(done)
}

func (builder *kirDirectBuilder) emitStringSplit(args []*KIRExpr) error {
	machine := builder.machine
	for _, argument := range args {
		if err := builder.emitExpr(argument); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50)
	}
	if err := machine.emitStringSplitSize(); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x52, 0x48, 0x83, 0xc0, 0x08)
	if err := machine.emitConditionalJump(0x82, machine.trapLabel); err != nil {
		return err
	}
	if err := machine.emitELFHeapAllocCall(); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x59, 0x41, 0x5a, 0x41, 0x58)
	return machine.emitStringSplitContents()
}

func (lowerer *kirPEMachine) emitStringSplit(args []MIRRef) error {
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
	if err := machine.emitStringSplitSize(); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x52)
	machine.windowsStackDepth += 8
	if err := lowerer.emitByteBufferFromLength(); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x59, 0x41, 0x5a, 0x41, 0x58)
	return machine.emitStringSplitContents()
}
