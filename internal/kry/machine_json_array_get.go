package kry

// emitJSONArrayGet copies one root array item from a validated Json slice.
// Json and String share the {length, bytes} representation, so the existing
// string allocator can produce the returned Json value without parsing a tree.
func (machine *directMachine) emitJSONArrayGet(box func(uint64) error) error {
	leading := machine.newLabel()
	leadingAdvance := machine.newLabel()
	afterOpen := machine.newLabel()
	afterOpenAdvance := machine.newLabel()
	scan := machine.newLabel()
	inString := machine.newLabel()
	escaped := machine.newLabel()
	escapeStart := machine.newLabel()
	quoteClose := machine.newLabel()
	openString := machine.newLabel()
	openNested := machine.newLabel()
	closeNested := machine.newLabel()
	closeRoot := machine.newLabel()
	closeNestedInner := machine.newLabel()
	comma := machine.newLabel()
	advance := machine.newLabel()
	success := machine.newLabel()
	trimLeading := machine.newLabel()
	trimLeadingAdvance := machine.newLabel()
	trimLeadingDone := machine.newLabel()
	trimTrailing := machine.newLabel()
	trimTrailingAdvance := machine.newLabel()
	trimDone := machine.newLabel()
	typeError := machine.newLabel()
	rangeError := machine.newLabel()
	done := machine.newLabel()

	// R8 holds the Json slice, R9 its byte length, R10 the scan offset,
	// R11 the remaining item index, and R12-R14 the scanner state. The
	// selected item start is kept in a small stack local.
	machine.code = append(machine.code,
		0x48, 0x83, 0xec, 0x10, // sub rsp, 16
		0x4d, 0x8b, 0x08, // mov r9, [r8]
		0x45, 0x31, 0xd2, // xor r10d, r10d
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
	machine.code = append(machine.code, 0x3c, '[') // cmp al, '['
	if err := machine.emitConditionalJump(0x85, typeError); err != nil {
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
	if err := machine.emitConditionalJump(0x83, typeError); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x43, 0x0f, 0xb6, 0x44, 0x10, 0x08) // movzx eax, byte [r8+r10+8]
	if err := machine.emitJSONWhitespaceBranch(afterOpenAdvance); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x3c, ']') // cmp al, ']'
	if err := machine.emitConditionalJump(0x84, rangeError); err != nil {
		return err
	}
	// json_array_get checks the container type before the index range.
	machine.code = append(machine.code, 0x4d, 0x85, 0xdb) // test r11, r11
	if err := machine.emitConditionalJump(0x88, rangeError); err != nil { // js
		return err
	}
	machine.code = append(machine.code,
		0x4c, 0x89, 0x14, 0x24, // mov [rsp], r10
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

	if err := machine.bind(scan); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4d, 0x39, 0xca) // cmp r10, r9
	if err := machine.emitConditionalJump(0x83, typeError); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x43, 0x0f, 0xb6, 0x44, 0x10, 0x08) // movzx eax, byte [r8+r10+8]
	machine.code = append(machine.code, 0x45, 0x85, 0xed) // test r13d, r13d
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
	if err := machine.emitConditionalJump(0x84, closeRoot); err != nil {
		return err
	}
	if err := machine.emitJump(typeError); err != nil {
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
	machine.code = append(machine.code, 0x4d, 0x85, 0xdb) // test r11, r11
	if err := machine.emitConditionalJump(0x84, success); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x49, 0xff, 0xcb, // dec r11
		0x4d, 0x89, 0x14, 0x24, // mov [rsp], r10
		0x48, 0xff, 0x04, 0x24, // inc qword [rsp]
	)
	if err := machine.emitJump(advance); err != nil {
		return err
	}
	if err := machine.bind(closeRoot); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4d, 0x85, 0xdb) // test r11, r11
	if err := machine.emitConditionalJump(0x84, success); err != nil {
		return err
	}
	if err := machine.emitJump(rangeError); err != nil {
		return err
	}
	if err := machine.bind(advance); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc2) // inc r10
	if err := machine.emitJump(scan); err != nil {
		return err
	}

	if err := machine.bind(success); err != nil {
		return err
	}
	// The native Json representation stores source text. Trim whitespace that
	// separates an array element from its comma or brackets so the returned
	// value matches the C parser's wrapped, whitespace-free node.
	machine.code = append(machine.code,
		0x4c, 0x8b, 0x3c, 0x24, // mov r15, [rsp]
	)
	if err := machine.bind(trimLeading); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4d, 0x39, 0xd7) // cmp r15, r10
	if err := machine.emitConditionalJump(0x83, trimLeadingDone); err != nil { // jae
		return err
	}
	machine.code = append(machine.code, 0x43, 0x0f, 0xb6, 0x44, 0x38, 0x08) // movzx eax, byte [r8+r15+8]
	if err := machine.emitJSONWhitespaceBranch(trimLeadingAdvance); err != nil {
		return err
	}
	if err := machine.emitJump(trimLeadingDone); err != nil {
		return err
	}
	if err := machine.bind(trimLeadingAdvance); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc7) // inc r15
	if err := machine.emitJump(trimLeading); err != nil {
		return err
	}
	if err := machine.bind(trimLeadingDone); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x89, 0x3c, 0x24) // mov [rsp], r15
	if err := machine.bind(trimTrailing); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4d, 0x39, 0xfa) // cmp r10, r15
	if err := machine.emitConditionalJump(0x86, trimDone); err != nil { // jbe
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xca) // dec r10
	machine.code = append(machine.code, 0x43, 0x0f, 0xb6, 0x44, 0x10, 0x08) // movzx eax, byte [r8+r10+8]
	if err := machine.emitJSONWhitespaceBranch(trimTrailingAdvance); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc2) // inc r10
	if err := machine.emitJump(trimDone); err != nil {
		return err
	}
	if err := machine.bind(trimTrailingAdvance); err != nil {
		return err
	}
	if err := machine.emitJump(trimTrailing); err != nil {
		return err
	}
	if err := machine.bind(trimDone); err != nil {
		return err
	}
	// RAX=start, RSI=end-start, RDI=source bytes. The allocator returns a
	// Json slice object with an independent copy of the selected source range.
	machine.code = append(machine.code,
		0x48, 0x8b, 0x04, 0x24, // mov rax, [rsp]
		0x4c, 0x89, 0xd6, // mov rsi, r10
		0x48, 0x2b, 0x34, 0x24, // sub rsi, [rsp]
		0x4a, 0x8d, 0x7c, 0x00, 0x08, // lea rdi, [r8+rax+8]
	)
	machine.stringAllocUsed = true
	if err := machine.emitLabelCall(machine.stringAllocLabel); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x83, 0xc4, 0x10) // add rsp, 16
	if err := box(0); err != nil {
		return err
	}
	if err := machine.emitJump(done); err != nil {
		return err
	}
	if err := machine.bind(typeError); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x83, 0xc4, 0x10) // add rsp, 16
	machine.emitStringAddress("JSON value is not an array")
	if err := box(1); err != nil {
		return err
	}
	if err := machine.emitJump(done); err != nil {
		return err
	}
	if err := machine.bind(rangeError); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x83, 0xc4, 0x10) // add rsp, 16
	machine.emitStringAddress("JSON array index out of range")
	if err := box(1); err != nil {
		return err
	}
	if err := machine.emitJump(done); err != nil {
		return err
	}
	return machine.bind(done)
}
