package kry

// emitJSONArrayLen counts the root array items in a validated Json slice
// stored as {length, bytes}, without allocating a parsed tree.
func (machine *directMachine) emitJSONArrayLen(box func(uint64) error) error {
	leading := machine.newLabel()
	leadingAdvance := machine.newLabel()
	afterOpen := machine.newLabel()
	afterOpenAdvance := machine.newLabel()
	empty := machine.newLabel()
	scan := machine.newLabel()
	inString := machine.newLabel()
	escaped := machine.newLabel()
	escapeStart := machine.newLabel()
	quoteClose := machine.newLabel()
	openString := machine.newLabel()
	openNested := machine.newLabel()
	closeNested := machine.newLabel()
	closeNestedInner := machine.newLabel()
	comma := machine.newLabel()
	advance := machine.newLabel()
	trailing := machine.newLabel()
	trailingAdvance := machine.newLabel()
	success := machine.newLabel()
	invalid := machine.newLabel()
	done := machine.newLabel()

	// R8 holds the Json slice, R9 its byte length, R10 the scan offset, and
	// R11 the item count. R12-R14 hold nesting and string escape state.
	machine.code = append(machine.code,
		0x49, 0x89, 0xc0, // mov r8, rax
		0x4d, 0x8b, 0x08, // mov r9, [r8]
		0x45, 0x31, 0xd2, // xor r10d, r10d
	)
	if err := machine.bind(leading); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4d, 0x39, 0xca) // cmp r10, r9
	if err := machine.emitConditionalJump(0x83, invalid); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x43, 0x0f, 0xb6, 0x44, 0x10, 0x08) // movzx eax, byte [r8+r10+8]
	if err := machine.emitJSONWhitespaceBranch(leadingAdvance); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x3c, '[') // cmp al, '['
	if err := machine.emitConditionalJump(0x85, invalid); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc2) // inc r10
	if err := machine.emitJump(afterOpen); err != nil {
		return err
	}
	if err := machine.bind(leadingAdvance); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc2) // inc r10
	if err := machine.emitJump(leading); err != nil {
		return err
	}

	if err := machine.bind(afterOpen); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4d, 0x39, 0xca) // cmp r10, r9
	if err := machine.emitConditionalJump(0x83, invalid); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x43, 0x0f, 0xb6, 0x44, 0x10, 0x08) // movzx eax, byte [r8+r10+8]
	if err := machine.emitJSONWhitespaceBranch(afterOpenAdvance); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x3c, ']') // cmp al, ']'
	if err := machine.emitConditionalJump(0x84, empty); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x41, 0xbb, 0x01, 0x00, 0x00, 0x00, // mov r11d, 1
		0x45, 0x31, 0xe4, // xor r12d, r12d
		0x45, 0x31, 0xed, // xor r13d, r13d
		0x45, 0x31, 0xf6, // xor r14d, r14d
	)
	if err := machine.emitJump(scan); err != nil {
		return err
	}
	if err := machine.bind(afterOpenAdvance); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc2) // inc r10
	if err := machine.emitJump(afterOpen); err != nil {
		return err
	}
	if err := machine.bind(empty); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x45, 0x31, 0xdb, // xor r11d, r11d
		0x49, 0xff, 0xc2, // inc r10
	)
	if err := machine.emitJump(trailing); err != nil {
		return err
	}

	if err := machine.bind(scan); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4d, 0x39, 0xca) // cmp r10, r9
	if err := machine.emitConditionalJump(0x83, invalid); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x43, 0x0f, 0xb6, 0x44, 0x10, 0x08) // movzx eax, byte [r8+r10+8]
	machine.code = append(machine.code, 0x45, 0x85, 0xed)                  // test r13d, r13d
	if err := machine.emitConditionalJump(0x85, inString); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x3c, '"') // cmp al, '"'
	if err := machine.emitConditionalJump(0x84, openString); err != nil {
		return err
	}
	for _, delimiter := range []byte{'[', '{'} {
		machine.code = append(machine.code, 0x3c, delimiter) // cmp al, nested opener
		if err := machine.emitConditionalJump(0x84, openNested); err != nil {
			return err
		}
	}
	for _, delimiter := range []byte{']', '}'} {
		machine.code = append(machine.code, 0x3c, delimiter) // cmp al, closer
		if err := machine.emitConditionalJump(0x84, closeNested); err != nil {
			return err
		}
	}
	machine.code = append(machine.code, 0x3c, ',') // cmp al, ','
	if err := machine.emitConditionalJump(0x84, comma); err != nil {
		return err
	}
	if err := machine.emitJump(advance); err != nil {
		return err
	}

	if err := machine.bind(inString); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x45, 0x85, 0xf6) // test r14d, r14d
	if err := machine.emitConditionalJump(0x85, escaped); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x3c, '\\') // cmp al, '\\'
	if err := machine.emitConditionalJump(0x84, escapeStart); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x3c, '"') // cmp al, '"'
	if err := machine.emitConditionalJump(0x84, quoteClose); err != nil {
		return err
	}
	if err := machine.emitJump(advance); err != nil {
		return err
	}
	if err := machine.bind(escaped); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x45, 0x31, 0xf6) // xor r14d, r14d
	if err := machine.emitJump(advance); err != nil {
		return err
	}
	if err := machine.bind(escapeStart); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x41, 0xbe, 0x01, 0x00, 0x00, 0x00) // mov r14d, 1
	if err := machine.emitJump(advance); err != nil {
		return err
	}
	if err := machine.bind(quoteClose); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x45, 0x31, 0xed) // xor r13d, r13d
	if err := machine.emitJump(advance); err != nil {
		return err
	}
	if err := machine.bind(openString); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x41, 0xbd, 0x01, 0x00, 0x00, 0x00) // mov r13d, 1
	if err := machine.emitJump(advance); err != nil {
		return err
	}
	if err := machine.bind(openNested); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc4) // inc r12
	if err := machine.emitJump(advance); err != nil {
		return err
	}
	if err := machine.bind(closeNested); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4d, 0x85, 0xe4) // test r12, r12
	if err := machine.emitConditionalJump(0x85, closeNestedInner); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x3c, ']') // cmp al, ']'
	if err := machine.emitConditionalJump(0x85, invalid); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc2) // inc r10
	if err := machine.emitJump(trailing); err != nil {
		return err
	}
	if err := machine.bind(closeNestedInner); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xcc) // dec r12
	if err := machine.emitJump(advance); err != nil {
		return err
	}
	if err := machine.bind(comma); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4d, 0x85, 0xe4) // test r12, r12
	if err := machine.emitConditionalJump(0x85, advance); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc3) // inc r11
	if err := machine.emitJump(advance); err != nil {
		return err
	}
	if err := machine.bind(advance); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc2) // inc r10
	if err := machine.emitJump(scan); err != nil {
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
	machine.code = append(machine.code, 0x43, 0x0f, 0xb6, 0x44, 0x10, 0x08) // movzx eax, byte [r8+r10+8]
	if err := machine.emitJSONWhitespaceBranch(trailingAdvance); err != nil {
		return err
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
	machine.emitStringAddress("JSON value is not an array")
	if err := box(1); err != nil {
		return err
	}
	if err := machine.emitJump(done); err != nil {
		return err
	}
	return machine.bind(done)
}

func (machine *directMachine) emitJSONWhitespaceBranch(label int) error {
	for _, whitespace := range []byte{0x20, 0x09, 0x0a, 0x0d} {
		machine.code = append(machine.code, 0x3c, whitespace) // cmp al, whitespace
		if err := machine.emitConditionalJump(0x84, label); err != nil {
			return err
		}
	}
	return nil
}
