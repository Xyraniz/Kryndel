package kry

// emitJSONIsNull checks a validated Json slice stored as {length, bytes}.
// It accepts the four JSON whitespace bytes around the literal.
func (machine *directMachine) emitJSONIsNull() error {
	leading := machine.newLabel()
	leadingAdvance := machine.newLabel()
	literal := machine.newLabel()
	trailing := machine.newLabel()
	trailingAdvance := machine.newLabel()
	isNull := machine.newLabel()
	isNotNull := machine.newLabel()
	done := machine.newLabel()

	// Keep the Json slice in R8, its length in R9, and the current byte
	// offset in R10. The expression result is returned in RAX.
	machine.code = append(machine.code,
		0x49, 0x89, 0xc0, // mov r8, rax
		0x4d, 0x8b, 0x08, // mov r9, [r8]
		0x45, 0x31, 0xd2, // xor r10d, r10d
	)
	if err := machine.bind(leading); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x4d, 0x39, 0xca, // cmp r10, r9
	)
	if err := machine.emitConditionalJump(0x83, isNotNull); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x43, 0x0f, 0xb6, 0x44, 0x10, 0x08, // movzx eax, byte [r8+r10+8]
	)
	for _, whitespace := range []byte{0x20, 0x09, 0x0a, 0x0d} {
		machine.code = append(machine.code, 0x3c, whitespace) // cmp al, whitespace
		if err := machine.emitConditionalJump(0x84, leadingAdvance); err != nil {
			return err
		}
	}
	if err := machine.emitJump(literal); err != nil {
		return err
	}
	if err := machine.bind(leadingAdvance); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc2) // inc r10
	if err := machine.emitJump(leading); err != nil {
		return err
	}
	if err := machine.bind(literal); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x3c, 0x6e, // cmp al, 'n'
	)
	if err := machine.emitConditionalJump(0x85, isNotNull); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x4d, 0x89, 0xd3, // mov r11, r10
		0x49, 0x83, 0xc3, 0x04, // add r11, 4
		0x4d, 0x39, 0xcb, // cmp r11, r9
	)
	if err := machine.emitConditionalJump(0x87, isNotNull); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x43, 0x8b, 0x44, 0x10, 0x08, // mov eax, dword [r8+r10+8]
		0x3d, 0x6e, 0x75, 0x6c, 0x6c, // cmp eax, "null"
	)
	if err := machine.emitConditionalJump(0x85, isNotNull); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0x83, 0xc2, 0x04) // add r10, 4
	if err := machine.bind(trailing); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4d, 0x39, 0xca) // cmp r10, r9
	if err := machine.emitConditionalJump(0x84, isNull); err != nil {
		return err
	}
	if err := machine.emitConditionalJump(0x83, isNotNull); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x43, 0x0f, 0xb6, 0x44, 0x10, 0x08, // movzx eax, byte [r8+r10+8]
	)
	for _, whitespace := range []byte{0x20, 0x09, 0x0a, 0x0d} {
		machine.code = append(machine.code, 0x3c, whitespace) // cmp al, whitespace
		if err := machine.emitConditionalJump(0x84, trailingAdvance); err != nil {
			return err
		}
	}
	if err := machine.emitJump(isNotNull); err != nil {
		return err
	}
	if err := machine.bind(trailingAdvance); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc2) // inc r10
	if err := machine.emitJump(trailing); err != nil {
		return err
	}
	if err := machine.bind(isNull); err != nil {
		return err
	}
	machine.emitMoveImmediate(1)
	if err := machine.emitJump(done); err != nil {
		return err
	}
	if err := machine.bind(isNotNull); err != nil {
		return err
	}
	machine.emitMoveImmediate(0)
	return machine.bind(done)
}
