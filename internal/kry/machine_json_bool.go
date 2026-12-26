package kry

// emitJSONBool reads a validated Json slice stored as {length, bytes} and
// returns the same Result[Bool,String] contract as the interpreter.
func (machine *directMachine) emitJSONBool(box func(uint64) error) error {
	leading := machine.newLabel()
	leadingAdvance := machine.newLabel()
	trueValue := machine.newLabel()
	falseValue := machine.newLabel()
	trailing := machine.newLabel()
	trailingAdvance := machine.newLabel()
	success := machine.newLabel()
	invalid := machine.newLabel()
	done := machine.newLabel()

	// Keep the Json slice in R8, its length in R9, and the byte offset in R10.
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
	if err := machine.emitConditionalJump(0x83, invalid); err != nil {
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
	machine.code = append(machine.code, 0x3c, 't') // cmp al, 't'
	if err := machine.emitConditionalJump(0x84, trueValue); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x3c, 'f') // cmp al, 'f'
	if err := machine.emitConditionalJump(0x84, falseValue); err != nil {
		return err
	}
	if err := machine.emitJump(invalid); err != nil {
		return err
	}
	if err := machine.bind(leadingAdvance); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc2) // inc r10
	if err := machine.emitJump(leading); err != nil {
		return err
	}

	if err := machine.bind(trueValue); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x4d, 0x89, 0xd3, // mov r11, r10
		0x49, 0x83, 0xc3, 0x04, // add r11, 4
		0x4d, 0x39, 0xcb, // cmp r11, r9
	)
	if err := machine.emitConditionalJump(0x87, invalid); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x43, 0x8b, 0x44, 0x10, 0x08, // mov eax, dword [r8+r10+8]
		0x3d, 't', 'r', 'u', 'e', // cmp eax, "true"
	)
	if err := machine.emitConditionalJump(0x85, invalid); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x49, 0x83, 0xc2, 0x04, // add r10, 4
		0x41, 0xbb, 0x01, 0x00, 0x00, 0x00, // mov r11d, 1
	)
	if err := machine.emitJump(trailing); err != nil {
		return err
	}

	if err := machine.bind(falseValue); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x4d, 0x89, 0xd3, // mov r11, r10
		0x49, 0x83, 0xc3, 0x05, // add r11, 5
		0x4d, 0x39, 0xcb, // cmp r11, r9
	)
	if err := machine.emitConditionalJump(0x87, invalid); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x43, 0x8b, 0x44, 0x10, 0x08, // mov eax, dword [r8+r10+8]
		0x3d, 'f', 'a', 'l', 's', // cmp eax, "fals"
	)
	if err := machine.emitConditionalJump(0x85, invalid); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x43, 0x0f, 0xb6, 0x44, 0x10, 0x0c, // movzx eax, byte [r8+r10+12]
		0x3c, 'e', // cmp al, 'e'
	)
	if err := machine.emitConditionalJump(0x85, invalid); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x49, 0x83, 0xc2, 0x05, // add r10, 5
		0x45, 0x31, 0xdb, // xor r11d, r11d
	)
	if err := machine.emitJump(trailing); err != nil {
		return err
	}

	if err := machine.bind(trailing); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4d, 0x39, 0xca) // cmp r10, r9
	if err := machine.emitConditionalJump(0x84, success); err != nil {
		return err
	}
	if err := machine.emitConditionalJump(0x87, invalid); err != nil {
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
	if err := machine.emitJump(invalid); err != nil {
		return err
	}
	if err := machine.bind(trailingAdvance); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc2) // inc r10
	if err := machine.emitJump(trailing); err != nil {
		return err
	}

	if err := machine.bind(success); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x89, 0xd8) // mov rax, r11
	if err := box(0); err != nil {
		return err
	}
	if err := machine.emitJump(done); err != nil {
		return err
	}

	if err := machine.bind(invalid); err != nil {
		return err
	}
	machine.emitStringAddress("JSON value is not a Bool")
	if err := box(1); err != nil {
		return err
	}
	if err := machine.emitJump(done); err != nil {
		return err
	}
	return machine.bind(done)
}
