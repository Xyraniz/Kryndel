package kry

// The stack holds end, start and the array. Return the normalized start in RSI
// and count in RAX, using the same clamping rules as string slices.
func (machine *directMachine) emitArraySliceRangeBounds() error {
	machine.code = append(machine.code, 0x48, 0x8b, 0x44, 0x24, 0x10, 0x4c, 0x8b, 0x10, 0x48, 0x8b, 0x44, 0x24, 0x08)
	if err := machine.emitNormalizeSliceIndex(); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x89, 0xc6, 0x48, 0x8b, 0x04, 0x24)
	if err := machine.emitNormalizeSliceIndex(); err != nil {
		return err
	}
	empty := machine.newLabel()
	machine.code = append(machine.code, 0x48, 0x39, 0xf0)
	if err := machine.emitConditionalJump(0x8d, empty); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x89, 0xf0)
	if err := machine.bind(empty); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x29, 0xf0)
	return nil
}

func (builder *kirDirectBuilder) emitArraySliceRange(args []*KIRExpr) error {
	machine := builder.machine
	for _, argument := range args {
		if err := builder.emitExpr(argument); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50)
	}
	if err := machine.emitArraySliceRangeBounds(); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x89, 0xc2, 0x48, 0x8b, 0x7c, 0x24, 0x10, 0x48, 0x83, 0xc4, 0x18)
	machine.arrayRuntimeUsed = true
	return machine.emitLabelCall(machine.arraySliceLabel)
}

func (lowerer *kirPEMachine) emitArraySliceRange(args []MIRRef) error {
	machine := lowerer.machine
	for _, argument := range args {
		if err := lowerer.emitExpr(argument); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50)
		machine.windowsStackDepth += 8
	}
	defer func() { machine.windowsStackDepth -= 24 }()
	if err := machine.emitArraySliceRangeBounds(); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x56) // preserve start across allocation
	machine.windowsStackDepth += 8
	err := lowerer.emitArrayAllocFromLength()
	machine.windowsStackDepth -= 8
	if err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x8b, 0x44, 0x24, 0x18, 0x48, 0x8b, 0x14, 0x24, 0x4d, 0x8d, 0x04, 0xd0, 0x48, 0x8b, 0x08, 0x45, 0x31, 0xd2)
	if err := lowerer.emitArrayCopyCount(); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x83, 0xc4, 0x20)
	return nil
}
