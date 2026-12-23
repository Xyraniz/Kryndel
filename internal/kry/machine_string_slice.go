package kry

// Normalize a signed slice index in RAX to the range 0..R10.
func (machine *directMachine) emitNormalizeSliceIndex() error {
	nonnegative, bounded := machine.newLabel(), machine.newLabel()
	machine.code = append(machine.code, 0x48, 0x85, 0xc0)
	if err := machine.emitConditionalJump(0x89, nonnegative); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x01, 0xd0, 0x48, 0x85, 0xc0)
	if err := machine.emitConditionalJump(0x89, nonnegative); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x31, 0xc0)
	if err := machine.bind(nonnegative); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x39, 0xd0)
	if err := machine.emitConditionalJump(0x8e, bounded); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x89, 0xd0)
	return machine.bind(bounded)
}

// The stack holds end, start and source. Count code points and find the byte
// offsets for the clamped indices. R10 receives the start byte and RAX the
// result byte length. Strings have already been validated as UTF-8.
func (machine *directMachine) emitStringSliceBounds() error {
	count, countNext, normalize := machine.newLabel(), machine.newLabel(), machine.newLabel()
	machine.code = append(machine.code, 0x4c, 0x8b, 0x44, 0x24, 0x10, 0x4d, 0x8b, 0x08, 0x31, 0xc9, 0x45, 0x31, 0xd2)
	if err := machine.bind(count); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x39, 0xc9)
	if err := machine.emitConditionalJump(0x83, normalize); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x41, 0x0f, 0xb6, 0x54, 0x08, 0x08, 0x83, 0xe2, 0xc0, 0x81, 0xfa, 0x80, 0, 0, 0)
	if err := machine.emitConditionalJump(0x84, countNext); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc2)
	if err := machine.bind(countNext); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0xff, 0xc1)
	if err := machine.emitJump(count); err != nil {
		return err
	}
	if err := machine.bind(normalize); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x8b, 0x44, 0x24, 0x08)
	if err := machine.emitNormalizeSliceIndex(); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x89, 0xc6, 0x48, 0x8b, 0x04, 0x24)
	if err := machine.emitNormalizeSliceIndex(); err != nil {
		return err
	}
	endReady := machine.newLabel()
	machine.code = append(machine.code, 0x48, 0x39, 0xf0)
	if err := machine.emitConditionalJump(0x8d, endReady); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x89, 0xf0)
	if err := machine.bind(endReady); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x89, 0xc7, 0x31, 0xc9, 0x45, 0x31, 0xdb) // rsi=start, rdi=end, rcx=byte, r11=rune
	for _, target := range []struct {
		compare []byte
		start   bool
	}{{[]byte{0x49, 0x39, 0xf3}, true}, {[]byte{0x49, 0x39, 0xfb}, false}} {
		loop, advance, found := machine.newLabel(), machine.newLabel(), machine.newLabel()
		if err := machine.bind(loop); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x4c, 0x39, 0xc9)
		if err := machine.emitConditionalJump(0x83, found); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x41, 0x0f, 0xb6, 0x54, 0x08, 0x08, 0x83, 0xe2, 0xc0, 0x81, 0xfa, 0x80, 0, 0, 0)
		if err := machine.emitConditionalJump(0x84, advance); err != nil {
			return err
		}
		machine.code = append(machine.code, target.compare...)
		if err := machine.emitConditionalJump(0x84, found); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x49, 0xff, 0xc3)
		if err := machine.bind(advance); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0xff, 0xc1)
		if err := machine.emitJump(loop); err != nil {
			return err
		}
		if err := machine.bind(found); err != nil {
			return err
		}
		if target.start {
			machine.code = append(machine.code, 0x49, 0x89, 0xca)
		}
	}
	machine.code = append(machine.code, 0x48, 0x89, 0xc8, 0x4c, 0x29, 0xd0)
	return nil
}

// Copy RAX's allocated byte count from the source at the offset in RDX.
// The three original arguments remain on the stack.
func (machine *directMachine) emitStringSliceCopy() error {
	loop, done := machine.newLabel(), machine.newLabel()
	machine.code = append(machine.code, 0x4c, 0x8b, 0x44, 0x24, 0x10, 0x48, 0x8b, 0x08, 0x45, 0x31, 0xd2)
	if err := machine.bind(loop); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0x39, 0xca)
	if err := machine.emitConditionalJump(0x83, done); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x45, 0x0f, 0xb6, 0x5c, 0x10, 0x08, 0x46, 0x88, 0x5c, 0x10, 0x08, 0x48, 0xff, 0xc2, 0x49, 0xff, 0xc2)
	if err := machine.emitJump(loop); err != nil {
		return err
	}
	if err := machine.bind(done); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x83, 0xc4, 0x18)
	return nil
}

func (builder *kirDirectBuilder) emitStringSlice(args []*KIRExpr) error {
	machine := builder.machine
	for _, argument := range args {
		if err := builder.emitExpr(argument); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50)
	}
	if err := machine.emitStringSliceBounds(); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x41, 0x52, 0x50, 0x48, 0x83, 0xc0, 0x08)
	if err := machine.emitConditionalJump(0x82, machine.trapLabel); err != nil {
		return err
	}
	if err := machine.emitELFHeapAllocCall(); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x59, 0x48, 0x89, 0x08, 0x5a)
	if err := machine.emitStringSliceCopy(); err != nil {
		return err
	}
	return machine.emitBoxCall(0)
}

func (lowerer *kirPEMachine) emitStringSlice(args []MIRRef) error {
	return lowerer.emitStringSliceMode(args, false)
}

func (machine *directMachine) emitStrictSubstringBounds(invalid int) error {
	count, next, checked := machine.newLabel(), machine.newLabel(), machine.newLabel()
	// Count UTF-8 code points in the source at [rsp+16].
	machine.code = append(machine.code, 0x4c, 0x8b, 0x44, 0x24, 0x10, 0x4d, 0x8b, 0x08, 0x31, 0xc9, 0x45, 0x31, 0xd2)
	if err := machine.bind(count); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x39, 0xc9)
	if err := machine.emitConditionalJump(0x83, checked); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x41, 0x0f, 0xb6, 0x54, 0x08, 0x08, 0x83, 0xe2, 0xc0, 0x81, 0xfa, 0x80, 0, 0, 0)
	if err := machine.emitConditionalJump(0x84, next); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc2)
	if err := machine.bind(next); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0xff, 0xc1)
	if err := machine.emitJump(count); err != nil {
		return err
	}
	if err := machine.bind(checked); err != nil {
		return err
	}
	// Validate start and length, then replace length with the exclusive end.
	machine.code = append(machine.code, 0x48, 0x8b, 0x44, 0x24, 0x08, 0x48, 0x8b, 0x0c, 0x24, 0x48, 0x85, 0xc0)
	if err := machine.emitConditionalJump(0x88, invalid); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x85, 0xc9)
	if err := machine.emitConditionalJump(0x88, invalid); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x01, 0xc8)
	if err := machine.emitConditionalJump(0x80, invalid); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x39, 0xd0)
	if err := machine.emitConditionalJump(0x87, invalid); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x89, 0x04, 0x24)
	return nil
}

func (lowerer *kirPEMachine) emitStringSliceMode(args []MIRRef, strict bool) error {
	machine := lowerer.machine
	for _, argument := range args {
		if err := lowerer.emitExpr(argument); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50)
		machine.windowsStackDepth += 8
	}
	defer func() { machine.windowsStackDepth -= 24 }()
	invalid, done := -1, -1
	if strict {
		invalid, done = machine.newLabel(), machine.newLabel()
		if err := machine.emitStrictSubstringBounds(invalid); err != nil {
			return err
		}
	}
	if err := machine.emitStringSliceBounds(); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x41, 0x52)
	machine.windowsStackDepth += 8
	err := lowerer.emitByteBufferFromLength()
	machine.windowsStackDepth -= 8
	if err != nil {
		return err
	}
	machine.code = append(machine.code, 0x5a)
	if err := machine.emitStringSliceCopy(); err != nil {
		return err
	}
	machine.windowsStackDepth -= 24
	err = lowerer.emitBox(0)
	machine.windowsStackDepth += 24
	if err != nil || !strict {
		return err
	}
	if err := machine.emitJump(done); err != nil {
		return err
	}
	if err := machine.bind(invalid); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x83, 0xc4, 0x18)
	machine.emitStringAddress("substring range is out of bounds")
	machine.windowsStackDepth -= 24
	err = lowerer.emitBox(1)
	machine.windowsStackDepth += 24
	if err != nil {
		return err
	}
	return machine.bind(done)
}
