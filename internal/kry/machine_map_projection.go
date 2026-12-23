package kry

// Copy one word from each key/value pair into the new array in RAX.
// The source map pointer is on the stack and the array has half its length.
func (machine *directMachine) emitMapProjection(values bool) error {
	loop, done := machine.newLabel(), machine.newLabel()
	machine.code = append(machine.code, 0x4c, 0x8b, 0x04, 0x24, 0x4c, 0x8b, 0x08, 0x31, 0xc9, 0x31, 0xd2)
	if err := machine.bind(loop); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x39, 0xc9)
	if err := machine.emitConditionalJump(0x83, done); err != nil {
		return err
	}
	offset := byte(8)
	if values {
		offset = 16
	}
	machine.code = append(machine.code, 0x4d, 0x8b, 0x54, 0xd0, offset, 0x4c, 0x89, 0x54, 0xc8, 0x08,
		0x48, 0xff, 0xc1, 0x48, 0x83, 0xc2, 0x02)
	if err := machine.emitJump(loop); err != nil {
		return err
	}
	if err := machine.bind(done); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x83, 0xc4, 0x08)
	return nil
}
