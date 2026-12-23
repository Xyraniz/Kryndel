package kry

// The two input arrays are on the stack. Return the shorter length in RAX.
func (machine *directMachine) emitZipLength() {
	machine.code = append(machine.code, 0x48, 0x8b, 0x04, 0x24, 0x48, 0x8b, 0x00,
		0x48, 0x8b, 0x54, 0x24, 0x08, 0x48, 0x8b, 0x12, 0x48, 0x39, 0xd0, 0x48, 0x0f, 0x47, 0xc2)
}

// Reserve four words per pair, including the outer pointer and pair header.
// The original length remains on the stack across the allocation.
func (machine *directMachine) emitZipAllocationSize() error {
	machine.code = append(machine.code, 0x50, 0x48, 0xc1, 0xe0, 0x02)
	return machine.emitConditionalJump(0x82, machine.trapLabel)
}

// Fill the outer array and the adjacent two-element arrays in one allocation.
// The stack holds the outer length, right input and left input.
func (machine *directMachine) emitZipContents() error {
	loop, done := machine.newLabel(), machine.newLabel()
	machine.code = append(machine.code, 0x59, 0x48, 0x89, 0x08, 0x4c, 0x8b, 0x04, 0x24,
		0x4c, 0x8b, 0x4c, 0x24, 0x08, 0x48, 0x8d, 0x54, 0xc8, 0x08, 0x31, 0xc9)
	if err := machine.bind(loop); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x3b, 0x08)
	if err := machine.emitConditionalJump(0x83, done); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x89, 0x54, 0xc8, 0x08, 0x48, 0xc7, 0x02, 0x02, 0, 0, 0,
		0x4d, 0x8b, 0x54, 0xc9, 0x08, 0x4c, 0x89, 0x52, 0x08,
		0x4d, 0x8b, 0x54, 0xc8, 0x08, 0x4c, 0x89, 0x52, 0x10,
		0x48, 0x83, 0xc2, 0x18, 0x48, 0xff, 0xc1)
	if err := machine.emitJump(loop); err != nil {
		return err
	}
	if err := machine.bind(done); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x83, 0xc4, 0x10)
	return nil
}

func (builder *kirDirectBuilder) emitArrayZip(args []*KIRExpr) error {
	machine := builder.machine
	for _, argument := range args {
		if err := builder.emitExpr(argument); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50)
	}
	machine.emitZipLength()
	if err := machine.emitZipAllocationSize(); err != nil {
		return err
	}
	if err := machine.emitArrayAllocCall(); err != nil {
		return err
	}
	return machine.emitZipContents()
}

func (lowerer *kirPEMachine) emitArrayZip(args []MIRRef) error {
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
	machine.emitZipLength()
	if err := machine.emitZipAllocationSize(); err != nil {
		return err
	}
	machine.windowsStackDepth += 8
	if err := lowerer.emitArrayAllocFromLength(); err != nil {
		return err
	}
	return machine.emitZipContents()
}
