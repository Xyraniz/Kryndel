package kry

// Count UTF-8 leading bytes in the String in RAX. Strings are validated when
// constructed, so each non-continuation byte begins one Unicode scalar.
func (machine *directMachine) emitStringCodepointCount() error {
	loop, next, done := machine.newLabel(), machine.newLabel(), machine.newLabel()
	machine.code = append(machine.code, 0x49, 0x89, 0xc0, 0x4d, 0x8b, 0x08, 0x31, 0xc9, 0x31, 0xd2)
	if err := machine.bind(loop); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x39, 0xc9)
	if err := machine.emitConditionalJump(0x83, done); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x45, 0x0f, 0xb6, 0x54, 0x08, 0x08, 0x41, 0x81, 0xe2, 0xc0, 0, 0, 0, 0x41, 0x81, 0xfa, 0x80, 0, 0, 0)
	if err := machine.emitConditionalJump(0x84, next); err != nil {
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
	machine.code = append(machine.code, 0x48, 0x89, 0xd0)
	return nil
}

// Decode the source String in R8 into the allocated Array[Int] in RAX.
func (machine *directMachine) emitStringCodepointContents() error {
	loop, store, done := machine.newLabel(), machine.newLabel(), machine.newLabel()
	branches := []int{machine.newLabel(), machine.newLabel(), machine.newLabel(), machine.newLabel()}
	machine.code = append(machine.code, 0x4d, 0x8b, 0x08, 0x31, 0xc9, 0x31, 0xd2)
	if err := machine.bind(loop); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x39, 0xc9)
	if err := machine.emitConditionalJump(0x83, done); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x45, 0x0f, 0xb6, 0x5c, 0x08, 0x08)
	for index, threshold := range []byte{0x80, 0xe0, 0xf0} {
		machine.code = append(machine.code, 0x41, 0x80, 0xfb, threshold)
		if err := machine.emitConditionalJump(0x82, branches[index]); err != nil {
			return err
		}
	}
	if err := machine.emitJump(branches[3]); err != nil {
		return err
	}
	for index, mask := range []byte{0x7f, 0x1f, 0x0f, 0x07} {
		if err := machine.bind(branches[index]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x41, 0x83, 0xe3, mask)
		for offset := 1; offset <= index; offset++ {
			machine.code = append(machine.code, 0x41, 0xc1, 0xe3, 0x06, 0x45, 0x0f, 0xb6, 0x54, 0x08, byte(8+offset), 0x41, 0x83, 0xe2, 0x3f, 0x45, 0x09, 0xd3)
		}
		machine.code = append(machine.code, 0x48, 0x83, 0xc1, byte(index+1))
		if err := machine.emitJump(store); err != nil {
			return err
		}
	}
	if err := machine.bind(store); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x89, 0x5c, 0xd0, 0x08, 0x48, 0xff, 0xc2)
	if err := machine.emitJump(loop); err != nil {
		return err
	}
	return machine.bind(done)
}

func (builder *kirDirectBuilder) emitStringCodepoints(argument *KIRExpr) error {
	if err := builder.emitExpr(argument); err != nil {
		return err
	}
	machine := builder.machine
	machine.code = append(machine.code, 0x50)
	if err := machine.emitStringCodepointCount(); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0xba, 0xfe, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x1f, 0x48, 0x39, 0xd0)
	if err := machine.emitConditionalJump(0x87, machine.trapLabel); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x50, 0x48, 0x8d, 0x04, 0xc5, 0x08, 0, 0, 0)
	if err := machine.emitELFHeapAllocCall(); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x59, 0x48, 0x89, 0x08, 0x41, 0x58)
	return machine.emitStringCodepointContents()
}

func (lowerer *kirPEMachine) emitStringCodepoints(argument MIRRef) error {
	if err := lowerer.emitExpr(argument); err != nil {
		return err
	}
	machine := lowerer.machine
	machine.code = append(machine.code, 0x50)
	machine.windowsStackDepth += 8
	defer func() { machine.windowsStackDepth -= 8 }()
	if err := machine.emitStringCodepointCount(); err != nil {
		return err
	}
	if err := lowerer.emitArrayAllocFromLength(); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x41, 0x58)
	return machine.emitStringCodepointContents()
}
