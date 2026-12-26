package kry

// emitJSONInt parses a root JSON integer directly from its validated byte
// slice. The accumulator stays negative for signed input so MinInt64 remains
// representable while overflow is checked after every digit.
func (machine *directMachine) emitJSONInt(box func(uint64) error) error {
	leading := machine.newLabel()
	leadingAdvance := machine.newLabel()
	negative := machine.newLabel()
	digits := machine.newLabel()
	negativeDigit := machine.newLabel()
	positiveDigit := machine.newLabel()
	notDigit := machine.newLabel()
	digitAdvance := machine.newLabel()
	trailing := machine.newLabel()
	trailingAdvance := machine.newLabel()
	success := machine.newLabel()
	typeError := machine.newLabel()
	rangeError := machine.newLabel()
	done := machine.newLabel()

	// R8 holds the Json slice, R9 its byte length, R10 the scan offset,
	// R11 the signed accumulator, and R12 the negative-input flag.
	machine.code = append(machine.code,
		0x49, 0x89, 0xc0, // mov r8, rax
		0x4d, 0x8b, 0x08, // mov r9, [r8]
		0x45, 0x31, 0xd2, // xor r10d, r10d
		0x4d, 0x31, 0xdb, // xor r11, r11
		0x45, 0x31, 0xe4, // xor r12d, r12d
		0x45, 0x31, 0xed, // xor r13d, r13d
	)
	if err := machine.bind(leading); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4d, 0x39, 0xca) // cmp r10, r9
	if err := machine.emitConditionalJump(0x83, typeError); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x43, 0x0f, 0xb6, 0x44, 0x10, 0x08) // movzx eax, byte [r8+r10+8]
	if err := machine.emitJSONWhitespaceBranch(leadingAdvance); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x3c, '-') // cmp al, '-'
	if err := machine.emitConditionalJump(0x84, negative); err != nil {
		return err
	}
	if err := machine.emitJSONDigitRangeCheck(typeError); err != nil {
		return err
	}
	if err := machine.emitJump(digits); err != nil {
		return err
	}
	if err := machine.bind(leadingAdvance); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc2) // inc r10
	if err := machine.emitJump(leading); err != nil {
		return err
	}
	if err := machine.bind(negative); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x41, 0xbc, 0x01, 0x00, 0x00, 0x00, // mov r12d, 1
		0x49, 0xff, 0xc2, // inc r10
	)
	if err := machine.emitJump(digits); err != nil {
		return err
	}

	if err := machine.bind(digits); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4d, 0x39, 0xca) // cmp r10, r9
	if err := machine.emitConditionalJump(0x83, trailing); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x43, 0x0f, 0xb6, 0x44, 0x10, 0x08) // movzx eax, byte [r8+r10+8]
	machine.code = append(machine.code, 0x3c, '0') // cmp al, '0'
	if err := machine.emitConditionalJump(0x82, notDigit); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x3c, '9') // cmp al, '9'
	if err := machine.emitConditionalJump(0x87, notDigit); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x44, 0x0f, 0xb6, 0xf0, // movzx r14d, al
		0x41, 0x83, 0xee, '0', // sub r14d, '0'
		0x45, 0x85, 0xe4, // test r12d, r12d
	)
	if err := machine.emitConditionalJump(0x85, negativeDigit); err != nil {
		return err
	}
	if err := machine.bind(positiveDigit); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x4d, 0x6b, 0xdb, 0x0a, // imul r11, r11, 10
	)
	if err := machine.emitConditionalJump(0x80, rangeError); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4d, 0x01, 0xf3) // add r11, r14
	if err := machine.emitConditionalJump(0x80, rangeError); err != nil {
		return err
	}
	if err := machine.emitJump(digitAdvance); err != nil {
		return err
	}
	if err := machine.bind(negativeDigit); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x4d, 0x6b, 0xdb, 0x0a, // imul r11, r11, 10
	)
	if err := machine.emitConditionalJump(0x80, rangeError); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4d, 0x29, 0xf3) // sub r11, r14
	if err := machine.emitConditionalJump(0x80, rangeError); err != nil {
		return err
	}
	if err := machine.emitJump(digitAdvance); err != nil {
		return err
	}

	if err := machine.bind(notDigit); err != nil {
		return err
	}
	// A non-digit can only be trailing JSON whitespace; decimal points and
	// exponent markers fail with the signed integer range diagnostic.
	machine.code = append(machine.code, 0x4d, 0x39, 0xca) // cmp r10, r9
	if err := machine.emitConditionalJump(0x83, trailing); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x43, 0x0f, 0xb6, 0x44, 0x10, 0x08, // movzx eax, byte [r8+r10+8]
	)
	if err := machine.emitJSONWhitespaceBranch(trailingAdvance); err != nil {
		return err
	}
	if err := machine.emitJump(rangeError); err != nil {
		return err
	}
	if err := machine.bind(digitAdvance); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x41, 0xff, 0xc5, // inc r13
		0x49, 0xff, 0xc2, // inc r10
	)
	if err := machine.emitJump(digits); err != nil {
		return err
	}
	if err := machine.bind(trailingAdvance); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc2) // inc r10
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
	machine.code = append(machine.code, 0x43, 0x0f, 0xb6, 0x44, 0x10, 0x08) // movzx eax, byte [r8+r10+8]
	if err := machine.emitJSONWhitespaceBranch(trailingAdvance); err != nil {
		return err
	}
	if err := machine.emitJump(rangeError); err != nil {
		return err
	}

	if err := machine.bind(success); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x45, 0x85, 0xed) // test r13d, r13d
	if err := machine.emitConditionalJump(0x84, rangeError); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x89, 0xd8) // mov rax, r11
	if err := box(0); err != nil {
		return err
	}
	if err := machine.emitJump(done); err != nil {
		return err
	}
	if err := machine.bind(typeError); err != nil {
		return err
	}
	machine.emitStringAddress("JSON value is not a number")
	if err := box(1); err != nil {
		return err
	}
	if err := machine.emitJump(done); err != nil {
		return err
	}
	if err := machine.bind(rangeError); err != nil {
		return err
	}
	machine.emitStringAddress("JSON number is not a signed Int")
	if err := box(1); err != nil {
		return err
	}
	if err := machine.emitJump(done); err != nil {
		return err
	}
	return machine.bind(done)
}

func (machine *directMachine) emitJSONDigitRangeCheck(invalid int) error {
	machine.code = append(machine.code, 0x3c, '0') // cmp al, '0'
	if err := machine.emitConditionalJump(0x82, invalid); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x3c, '9') // cmp al, '9'
	return machine.emitConditionalJump(0x87, invalid)
}

// emitJSONUInt parses a root JSON integer directly from its validated slice.
// Unsigned multiplication checks the high word and addition checks carry, so
// the full UInt64 range is accepted without floating-point conversion.
func (machine *directMachine) emitJSONUInt(box func(uint64) error) error {
	leading := machine.newLabel()
	leadingAdvance := machine.newLabel()
	digits := machine.newLabel()
	notDigit := machine.newLabel()
	digitAdvance := machine.newLabel()
	trailing := machine.newLabel()
	trailingAdvance := machine.newLabel()
	success := machine.newLabel()
	typeError := machine.newLabel()
	rangeError := machine.newLabel()
	done := machine.newLabel()

	// R8 holds the Json slice, R9 its byte length, R10 the offset, and R11
	// the accumulated UInt64 value.
	machine.code = append(machine.code,
		0x49, 0x89, 0xc0, // mov r8, rax
		0x4d, 0x8b, 0x08, // mov r9, [r8]
		0x45, 0x31, 0xd2, // xor r10d, r10d
		0x4d, 0x31, 0xdb, // xor r11, r11
	)
	if err := machine.bind(leading); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4d, 0x39, 0xca) // cmp r10, r9
	if err := machine.emitConditionalJump(0x83, typeError); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x43, 0x0f, 0xb6, 0x44, 0x10, 0x08) // movzx eax, byte [r8+r10+8]
	if err := machine.emitJSONWhitespaceBranch(leadingAdvance); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x3c, '-') // cmp al, '-'
	if err := machine.emitConditionalJump(0x84, rangeError); err != nil {
		return err
	}
	if err := machine.emitJSONDigitRangeCheck(typeError); err != nil {
		return err
	}
	if err := machine.emitJump(digits); err != nil {
		return err
	}
	if err := machine.bind(leadingAdvance); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc2) // inc r10
	if err := machine.emitJump(leading); err != nil {
		return err
	}

	if err := machine.bind(digits); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4d, 0x39, 0xca) // cmp r10, r9
	if err := machine.emitConditionalJump(0x83, trailing); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x43, 0x0f, 0xb6, 0x44, 0x10, 0x08) // movzx eax, byte [r8+r10+8]
	machine.code = append(machine.code, 0x3c, '0') // cmp al, '0'
	if err := machine.emitConditionalJump(0x82, notDigit); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x3c, '9') // cmp al, '9'
	if err := machine.emitConditionalJump(0x87, notDigit); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x44, 0x0f, 0xb6, 0xf0, // movzx r14d, al
		0x41, 0x83, 0xee, '0', // sub r14d, '0'
		0x4c, 0x89, 0xd8, // mov rax, r11
		0xb9, 0x0a, 0x00, 0x00, 0x00, // mov ecx, 10
		0x48, 0xf7, 0xe1, // mul rcx (RDX:RAX = RAX * 10)
		0x48, 0x85, 0xd2, // test rdx, rdx
	)
	if err := machine.emitConditionalJump(0x85, rangeError); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x01, 0xf0) // add rax, r14
	if err := machine.emitConditionalJump(0x82, rangeError); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0x89, 0xc3) // mov r11, rax
	if err := machine.emitJump(digitAdvance); err != nil {
		return err
	}

	if err := machine.bind(notDigit); err != nil {
		return err
	}
	// Only JSON whitespace may follow the integer; fractions and exponents
	// retain the accessor's range error.
	machine.code = append(machine.code, 0x4d, 0x39, 0xca) // cmp r10, r9
	if err := machine.emitConditionalJump(0x83, trailing); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x43, 0x0f, 0xb6, 0x44, 0x10, 0x08) // movzx eax, byte [r8+r10+8]
	if err := machine.emitJSONWhitespaceBranch(trailingAdvance); err != nil {
		return err
	}
	if err := machine.emitJump(rangeError); err != nil {
		return err
	}
	if err := machine.bind(digitAdvance); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc2) // inc r10
	if err := machine.emitJump(digits); err != nil {
		return err
	}
	if err := machine.bind(trailingAdvance); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc2) // inc r10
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
	machine.code = append(machine.code, 0x43, 0x0f, 0xb6, 0x44, 0x10, 0x08) // movzx eax, byte [r8+r10+8]
	if err := machine.emitJSONWhitespaceBranch(trailingAdvance); err != nil {
		return err
	}
	if err := machine.emitJump(rangeError); err != nil {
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
	if err := machine.bind(typeError); err != nil {
		return err
	}
	machine.emitStringAddress("JSON value is not a number")
	if err := box(1); err != nil {
		return err
	}
	if err := machine.emitJump(done); err != nil {
		return err
	}
	if err := machine.bind(rangeError); err != nil {
		return err
	}
	machine.emitStringAddress("JSON number is not a UInt64")
	if err := box(1); err != nil {
		return err
	}
	if err := machine.emitJump(done); err != nil {
		return err
	}
	return machine.bind(done)
}
