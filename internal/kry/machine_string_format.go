package kry

// Walk the format template. The arguments are Strings in an array.
// R12 tracks the output size in the first pass and the write cursor in the
// second. R8/R9 hold the template, R10/R11 the array, RCX/RDX the indices.
func (machine *directMachine) emitFormatWalk(write bool) error {
	loop, left, right, escape, literal := machine.newLabel(), machine.newLabel(), machine.newLabel(), machine.newLabel(), machine.newLabel()
	argument, missing, next, done := machine.newLabel(), machine.newLabel(), machine.newLabel(), machine.newLabel()
	sourceOffset, argsOffset := byte(16), byte(8)
	if write {
		sourceOffset, argsOffset = 24, 16
	}
	machine.code = append(machine.code, 0x4c, 0x8b, 0x44, 0x24, sourceOffset, 0x4c, 0x8b, 0x54, 0x24, argsOffset,
		0x4d, 0x8b, 0x08, 0x4d, 0x8b, 0x1a, 0x31, 0xc9, 0x31, 0xd2)
	if err := machine.bind(loop); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x39, 0xc9)
	if err := machine.emitConditionalJump(0x83, done); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x8d, 0x71, 0x01, 0x4c, 0x39, 0xce)
	if err := machine.emitConditionalJump(0x83, literal); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x41, 0x0f, 0xb6, 0x44, 0x08, 0x08, 0x3c, 0x7b)
	if err := machine.emitConditionalJump(0x84, left); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x3c, 0x7d)
	if err := machine.emitConditionalJump(0x84, right); err != nil {
		return err
	}
	if err := machine.emitJump(literal); err != nil {
		return err
	}
	if err := machine.bind(left); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x41, 0x80, 0x7c, 0x08, 0x09, 0x7b)
	if err := machine.emitConditionalJump(0x84, escape); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x41, 0x80, 0x7c, 0x08, 0x09, 0x7d)
	if err := machine.emitConditionalJump(0x85, literal); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x39, 0xda)
	if err := machine.emitConditionalJump(0x83, missing); err != nil {
		return err
	}
	if err := machine.emitJump(argument); err != nil {
		return err
	}
	if err := machine.bind(right); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x41, 0x80, 0x7c, 0x08, 0x09, 0x7d)
	if err := machine.emitConditionalJump(0x85, literal); err != nil {
		return err
	}
	if err := machine.bind(escape); err != nil {
		return err
	}
	// Both bytes of an escape are identical.
	machine.code = append(machine.code, 0x48, 0xff, 0xc1)
	if err := machine.bind(literal); err != nil {
		return err
	}
	if write {
		machine.code = append(machine.code, 0x41, 0x8a, 0x44, 0x08, 0x08, 0x41, 0x88, 0x04, 0x24)
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc4, 0x48, 0xff, 0xc1)
	if err := machine.emitJump(loop); err != nil {
		return err
	}
	if err := machine.bind(missing); err != nil {
		return err
	}
	// An unmatched placeholder remains as the two literal bytes "{}".
	if write {
		machine.code = append(machine.code, 0x41, 0xc6, 0x04, 0x24, 0x7b, 0x49, 0xff, 0xc4,
			0x41, 0xc6, 0x04, 0x24, 0x7d, 0x49, 0xff, 0xc4)
	} else {
		machine.code = append(machine.code, 0x49, 0x83, 0xc4, 0x02)
	}
	machine.code = append(machine.code, 0x48, 0x83, 0xc1, 0x02)
	if err := machine.emitJump(loop); err != nil {
		return err
	}
	if err := machine.bind(argument); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0x8b, 0x7c, 0xd2, 0x08) // RDI = args[RDX]
	if write {
		copyLoop := machine.newLabel()
		machine.code = append(machine.code, 0x31, 0xf6)
		if err := machine.bind(copyLoop); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x3b, 0x37)
		if err := machine.emitConditionalJump(0x83, next); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x8a, 0x44, 0x37, 0x08, 0x41, 0x88, 0x04, 0x24, 0x49, 0xff, 0xc4, 0x48, 0xff, 0xc6)
		if err := machine.emitJump(copyLoop); err != nil {
			return err
		}
	} else {
		machine.code = append(machine.code, 0x4c, 0x03, 0x27)
		if err := machine.emitConditionalJump(0x82, machine.trapLabel); err != nil {
			return err
		}
	}
	if err := machine.bind(next); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0xff, 0xc2, 0x48, 0x83, 0xc1, 0x02)
	if err := machine.emitJump(loop); err != nil {
		return err
	}
	return machine.bind(done)
}

func (machine *directMachine) emitFormatPrepare() error {
	machine.code = append(machine.code, 0x41, 0x54, 0x45, 0x31, 0xe4) // save R12, size = 0
	if err := machine.emitFormatWalk(false); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x89, 0xe0)
	return nil
}

func (machine *directMachine) emitFormatFinish() error {
	machine.code = append(machine.code, 0x50, 0x4c, 0x8d, 0x60, 0x08)
	if err := machine.emitFormatWalk(true); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x58, 0x41, 0x5c, 0x48, 0x83, 0xc4, 0x10)
	return nil
}

func (builder *kirDirectBuilder) emitStringFormat(args []*KIRExpr) error {
	machine := builder.machine
	for _, argument := range args {
		if err := builder.emitExpr(argument); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50)
	}
	if err := machine.emitFormatPrepare(); err != nil {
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
	return machine.emitFormatFinish()
}

func (lowerer *kirPEMachine) emitStringFormat(args []MIRRef) error {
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
	if err := machine.emitFormatPrepare(); err != nil {
		return err
	}
	machine.windowsStackDepth += 8
	if err := lowerer.emitByteBufferFromLength(); err != nil {
		return err
	}
	return machine.emitFormatFinish()
}
