package kry

// Parse the String in RAX as a signed decimal Int.
func (machine *directMachine) emitDecimalInt(failure int) error {
	negative, loop, parsedNegative, negativeResult, done := machine.newLabel(), machine.newLabel(), machine.newLabel(), machine.newLabel(), machine.newLabel()
	// Keep parser state in volatile registers on both targets. RCX holds the
	// String, R8 its length, R9 the index, R10 the sign, R11 the accumulator,
	// and RAX the first digit's index.
	machine.code = append(machine.code,
		0x48, 0x89, 0xc1, // mov rcx, rax
		0x4c, 0x8b, 0x01, // mov r8, [rcx]
		0x4d, 0x31, 0xc9, // xor r9, r9
		0x4d, 0x31, 0xd2, // xor r10, r10
		0x4d, 0x31, 0xdb, // xor r11, r11
		0x31, 0xc0, // xor eax, eax (digit start offset)
		0x4d, 0x85, 0xc0, // test r8, r8
	)
	if err := machine.emitConditionalJump(0x84, failure); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x42, 0x0f, 0xb6, 0x54, 0x09, 0x08, 0x80, 0xfa, '-')
	if err := machine.emitConditionalJump(0x84, negative); err != nil {
		return err
	}
	positive := machine.newLabel()
	machine.code = append(machine.code, 0x80, 0xfa, '+')
	if err := machine.emitConditionalJump(0x84, positive); err != nil {
		return err
	}
	if err := machine.emitJump(loop); err != nil {
		return err
	}
	if err := machine.bind(negative); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xc7, 0xc2, 1, 0, 0, 0, 0x49, 0xff, 0xc1, 0x48, 0xff, 0xc0)
	if err := machine.emitJump(loop); err != nil {
		return err
	}
	if err := machine.bind(positive); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc1, 0x48, 0xff, 0xc0)
	if err := machine.emitJump(loop); err != nil {
		return err
	}
	if err := machine.bind(loop); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x4d, 0x39, 0xc1, // cmp r9, r8
	)
	if err := machine.emitConditionalJump(0x83, parsedNegative); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x42, 0x0f, 0xb6, 0x54, 0x09, 0x08, // movzx edx, byte [rcx+r9+8]
		0x80, 0xfa, '0', // cmp dl, '0'
	)
	if err := machine.emitConditionalJump(0x82, failure); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x80, 0xfa, '9')
	if err := machine.emitConditionalJump(0x87, failure); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x83, 0xea, 0x30, // edx -= '0'
		0x4d, 0x6b, 0xdb, 10, // imul r11, r11, 10
	)
	if err := machine.emitConditionalJump(0x80, failure); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0x29, 0xd3) // sub r11, rdx
	if err := machine.emitConditionalJump(0x80, failure); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc1)
	if err := machine.emitJump(loop); err != nil {
		return err
	}
	if err := machine.bind(parsedNegative); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0x39, 0xc1) // cmp r9, rax (reject sign only)
	if err := machine.emitConditionalJump(0x84, failure); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4d, 0x85, 0xd2) // test r10, r10
	if err := machine.emitConditionalJump(0x85, negativeResult); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x89, 0xd8, 0x48, 0xf7, 0xd8) // rax=-r11
	if err := machine.emitConditionalJump(0x80, failure); err != nil {
		return err
	}
	if err := machine.emitJump(done); err != nil {
		return err
	}
	if err := machine.bind(negativeResult); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x89, 0xd8) // rax=r11 for negative input
	if err := machine.bind(done); err != nil {
		return err
	}
	return nil
}
