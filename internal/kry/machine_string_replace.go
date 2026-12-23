package kry

// Count non-overlapping matches, then compute the output length. The stack
// contains replacement, old, and source in that order.
func (machine *directMachine) emitStringReplaceSize() error {
	empty, loop, matched, missed, done := machine.newLabel(), machine.newLabel(), machine.newLabel(), machine.newLabel(), machine.newLabel()
	emptyLoop, next := machine.newLabel(), machine.newLabel()
	machine.code = append(machine.code, 0x4c, 0x8b, 0x44, 0x24, 0x10, 0x4c, 0x8b, 0x54, 0x24, 0x08,
		0x4d, 0x8b, 0x08, 0x4d, 0x8b, 0x1a, 0x31, 0xc9, 0x31, 0xf6, 0x4d, 0x85, 0xdb)
	if err := machine.emitConditionalJump(0x84, empty); err != nil {
		return err
	}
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
	// An empty pattern matches at every Unicode scalar boundary, including
	// both ends. Count leading bytes and the final boundary.
	machine.code = append(machine.code, 0xbe, 1, 0, 0, 0)
	if err := machine.bind(emptyLoop); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x39, 0xc9)
	if err := machine.emitConditionalJump(0x83, done); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x41, 0x0f, 0xb6, 0x54, 0x08, 0x08, 0x83, 0xe2, 0xc0, 0x80, 0xfa, 0x80)
	if err := machine.emitConditionalJump(0x84, next); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0xff, 0xc6)
	if err := machine.bind(next); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0xff, 0xc1)
	if err := machine.emitJump(emptyLoop); err != nil {
		return err
	}
	if err := machine.bind(done); err != nil {
		return err
	}
	// sourceLen - count*oldLen + count*replacementLen
	machine.code = append(machine.code, 0x4c, 0x89, 0xd8, 0x48, 0x0f, 0xaf, 0xc6)
	if err := machine.emitConditionalJump(0x80, machine.trapLabel); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x89, 0xca, 0x48, 0x29, 0xc2, 0x48, 0x8b, 0x04, 0x24, 0x48, 0x8b, 0x00, 0x48, 0x0f, 0xaf, 0xc6)
	if err := machine.emitConditionalJump(0x80, machine.trapLabel); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x01, 0xd0)
	if err := machine.emitConditionalJump(0x80, machine.trapLabel); err != nil {
		return err
	}
	return nil
}

// Fill the allocated String in RAX. The three input pointers remain on the
// stack. No allocation or external call occurs during the copy.
func (machine *directMachine) emitStringReplaceContents() error {
	loop, matched, missed, empty := machine.newLabel(), machine.newLabel(), machine.newLabel(), machine.newLabel()
	copySource, insert, copyNew, inserted, done := machine.newLabel(), machine.newLabel(), machine.newLabel(), machine.newLabel(), machine.newLabel()
	machine.code = append(machine.code, 0x50, 0x48, 0x8d, 0x70, 0x08, 0x4c, 0x8b, 0x44, 0x24, 0x18,
		0x4c, 0x8b, 0x54, 0x24, 0x10, 0x4d, 0x8b, 0x08, 0x4d, 0x8b, 0x1a, 0x31, 0xc9)
	if err := machine.bind(loop); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4d, 0x85, 0xdb)
	if err := machine.emitConditionalJump(0x84, empty); err != nil {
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
	machine.code = append(machine.code, 0x4c, 0x01, 0xd9)
	if err := machine.emitJump(insert); err != nil {
		return err
	}
	if err := machine.bind(empty); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x39, 0xc9)
	if err := machine.emitConditionalJump(0x84, insert); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x41, 0x0f, 0xb6, 0x44, 0x08, 0x08, 0x83, 0xe0, 0xc0, 0x3c, 0x80)
	if err := machine.emitConditionalJump(0x84, copySource); err != nil {
		return err
	}
	if err := machine.bind(insert); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x8b, 0x7c, 0x24, 0x08, 0x48, 0x8b, 0x17, 0x48, 0x83, 0xc7, 0x08)
	if err := machine.bind(copyNew); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x85, 0xd2)
	if err := machine.emitConditionalJump(0x84, inserted); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x8a, 0x07, 0x88, 0x06, 0x48, 0xff, 0xc7, 0x48, 0xff, 0xc6, 0x48, 0xff, 0xca)
	if err := machine.emitJump(copyNew); err != nil {
		return err
	}
	if err := machine.bind(inserted); err != nil {
		return err
	}
	// For the empty pattern, the final insertion ends the output.
	machine.code = append(machine.code, 0x4c, 0x39, 0xc9)
	if err := machine.emitConditionalJump(0x84, done); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4d, 0x85, 0xdb)
	if err := machine.emitConditionalJump(0x85, loop); err != nil {
		return err
	}
	if err := machine.emitJump(copySource); err != nil {
		return err
	}
	if err := machine.bind(missed); err != nil {
		return err
	}
	if err := machine.bind(copySource); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x41, 0x8a, 0x44, 0x08, 0x08, 0x88, 0x06, 0x48, 0xff, 0xc6, 0x48, 0xff, 0xc1)
	if err := machine.emitJump(loop); err != nil {
		return err
	}
	if err := machine.bind(done); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x58, 0x48, 0x83, 0xc4, 0x18)
	return nil
}

func (builder *kirDirectBuilder) emitStringReplace(args []*KIRExpr) error {
	machine := builder.machine
	for _, argument := range args {
		if err := builder.emitExpr(argument); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50)
	}
	if err := machine.emitStringReplaceSize(); err != nil {
		return err
	}
	// Preserve the length across the allocator.
	machine.code = append(machine.code, 0x50, 0x48, 0x83, 0xc0, 0x08)
	if err := machine.emitConditionalJump(0x82, machine.trapLabel); err != nil {
		return err
	}
	if err := machine.emitELFHeapAllocCall(); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x59, 0x48, 0x89, 0x08)
	return machine.emitStringReplaceContents()
}

func (lowerer *kirPEMachine) emitStringReplace(args []MIRRef) error {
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
	if err := machine.emitStringReplaceSize(); err != nil {
		return err
	}
	if err := lowerer.emitByteBufferFromLength(); err != nil {
		return err
	}
	return machine.emitStringReplaceContents()
}
