package kry

// emitJSONString decodes one validated JSON string slice into a native String.
// It copies the source contents once, then compacts escapes in place so the
// returned String has its final byte length without a second allocation.
func (machine *directMachine) emitJSONString(box func(uint64) error) error {
	return machine.emitJSONStringImpl(box, true, false)
}

// emitJSONStringAtCursor decodes the JSON string starting at R10 in the Json
// slice addressed by R8, with its byte length in R9. On success it leaves the
// decoded String in RAX and R10 just past the closing quote. The caller's
// error label handles malformed input.
func (machine *directMachine) emitJSONStringAtCursor(onError func() error) error {
	return machine.emitJSONStringImpl(func(tag uint64) error {
		if tag == 0 {
			return nil
		}
		return onError()
	}, false, true)
}

func (machine *directMachine) emitJSONStringImpl(box func(uint64) error, initialize, preserveCursor bool) error {
	leading := machine.newLabel()
	leadingAdvance := machine.newLabel()
	quoted := machine.newLabel()
	scan := machine.newLabel()
	scanEscaped := machine.newLabel()
	scanEscapeStart := machine.newLabel()
	scanClose := machine.newLabel()
	copyLoop := machine.newLabel()
	copyEscape := machine.newLabel()
	storeSimple := machine.newLabel()
	storeQuote := machine.newLabel()
	storeBackslash := machine.newLabel()
	storeSlash := machine.newLabel()
	storeBackspace := machine.newLabel()
	storeFormfeed := machine.newLabel()
	storeNewline := machine.newLabel()
	storeReturn := machine.newLabel()
	storeTab := machine.newLabel()
	unicodeEscape := machine.newLabel()
	firstHexDone := machine.newLabel()
	secondHexDone := machine.newLabel()
	unicodeReady := machine.newLabel()
	unicodeHigh := machine.newLabel()
	unicodeLow := machine.newLabel()
	unicodeReplacement := machine.newLabel()
	unicodeReplacementRestore := machine.newLabel()
	encodeRune := machine.newLabel()
	encodeTwo := machine.newLabel()
	encodeThree := machine.newLabel()
	encodeFour := machine.newLabel()
	encoded := machine.newLabel()
	success := machine.newLabel()
	typeError := machine.newLabel()
	done := machine.newLabel()

	// R8 is the Json slice, R9 its byte length, and R10 the input offset.
	machine.code = append(machine.code, 0x48, 0x83, 0xec, 0x30) // sub rsp, 48
	if initialize {
		machine.code = append(machine.code,
			0x49, 0x89, 0xc0, // mov r8, rax
			0x4d, 0x8b, 0x08, // mov r9, [r8]
			0x45, 0x31, 0xd2, // xor r10d, r10d
		)
		if err := machine.emitJump(leading); err != nil {
			return err
		}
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
		machine.code = append(machine.code, 0x3c, '"') // cmp al, '"'
		if err := machine.emitConditionalJump(0x84, quoted); err != nil {
			return err
		}
		if err := machine.emitJump(typeError); err != nil {
			return err
		}
	} else {
		machine.code = append(machine.code, 0x4d, 0x39, 0xca) // cmp r10, r9
		if err := machine.emitConditionalJump(0x83, typeError); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x43, 0x0f, 0xb6, 0x44, 0x10, 0x08, 0x3c, '"') // quote at R10
		if err := machine.emitConditionalJump(0x85, typeError); err != nil {
			return err
		}
		if err := machine.emitJump(quoted); err != nil {
			return err
		}
	}
	if err := machine.bind(quoted); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x49, 0xff, 0xc2, // inc r10
		0x4c, 0x89, 0x54, 0x24, 0x08, // mov [rsp+8], r10 (contents start)
		0x45, 0x31, 0xed, // xor r13d, r13d (escape state)
	)
	if err := machine.emitJump(scan); err != nil {
		return err
	}
	if initialize {
		if err := machine.bind(leadingAdvance); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x49, 0xff, 0xc2) // inc r10
		if err := machine.emitJump(leading); err != nil {
			return err
		}
	}
	if err := machine.bind(scan); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4d, 0x39, 0xca) // cmp r10, r9
	if err := machine.emitConditionalJump(0x83, typeError); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x43, 0x0f, 0xb6, 0x44, 0x10, 0x08, // movzx eax, byte [r8+r10+8]
		0x45, 0x85, 0xed, // test r13d, r13d
	)
	if err := machine.emitConditionalJump(0x85, scanEscaped); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x3c, '\\') // cmp al, '\\'
	if err := machine.emitConditionalJump(0x84, scanEscapeStart); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x3c, '"') // cmp al, '"'
	if err := machine.emitConditionalJump(0x84, scanClose); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc2) // inc r10
	if err := machine.emitJump(scan); err != nil {
		return err
	}
	if err := machine.bind(scanEscaped); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x45, 0x31, 0xed, // xor r13d, r13d
		0x49, 0xff, 0xc2, // inc r10
	)
	if err := machine.emitJump(scan); err != nil {
		return err
	}
	if err := machine.bind(scanEscapeStart); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x41, 0xbd, 0x01, 0x00, 0x00, 0x00, // mov r13d, 1
		0x49, 0xff, 0xc2, // inc r10
	)
	if err := machine.emitJump(scan); err != nil {
		return err
	}
	if err := machine.bind(scanClose); err != nil {
		return err
	}
	if preserveCursor {
		machine.code = append(machine.code,
			0x4c, 0x89, 0xd0, // mov rax, r10
			0x48, 0xff, 0xc0, // inc rax
			0x48, 0x89, 0x44, 0x24, 0x28, // [rsp+40] = source cursor after quote
		)
	}
	// Copy the bytes between the opening and closing quotes into the allocator.
	machine.code = append(machine.code,
		0x48, 0x8b, 0x44, 0x24, 0x08, // mov rax, [rsp+8]
		0x4a, 0x8d, 0x7c, 0x00, 0x08, // lea rdi, [r8+rax+8]
		0x4c, 0x89, 0xd6, // mov rsi, r10
		0x48, 0x2b, 0x74, 0x24, 0x08, // sub rsi, [rsp+8]
	)
	machine.stringAllocUsed = true
	if err := machine.emitLabelCall(machine.stringAllocLabel); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x48, 0x89, 0x44, 0x24, 0x18, // mov [rsp+24], rax
		0x49, 0x89, 0xc0, // mov r8, rax
		0x4d, 0x8b, 0x08, // mov r9, [r8]
		0x45, 0x31, 0xd2, // xor r10d, r10d
		0x45, 0x31, 0xdb, // xor r11d, r11d
	)
	if err := machine.emitJump(copyLoop); err != nil {
		return err
	}

	if err := machine.bind(copyLoop); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4d, 0x39, 0xca) // cmp r10, r9
	if err := machine.emitConditionalJump(0x83, success); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x43, 0x0f, 0xb6, 0x44, 0x10, 0x08, // movzx eax, byte [r8+r10+8]
		0x3c, '\\', // cmp al, '\\'
	)
	if err := machine.emitConditionalJump(0x84, copyEscape); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x43, 0x88, 0x44, 0x18, 0x08, // mov [r8+r11+8], al
		0x49, 0xff, 0xc2, // inc r10
		0x49, 0xff, 0xc3, // inc r11
	)
	if err := machine.emitJump(copyLoop); err != nil {
		return err
	}
	if err := machine.bind(copyEscape); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x49, 0xff, 0xc2, // inc r10
		0x4d, 0x39, 0xca, // cmp r10, r9
	)
	if err := machine.emitConditionalJump(0x83, typeError); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x43, 0x0f, 0xb6, 0x44, 0x10, 0x08) // movzx eax, byte [r8+r10+8]
	for _, escaped := range []struct {
		from  byte
		label int
	}{{'"', storeQuote}, {'\\', storeBackslash}, {'/', storeSlash}, {'b', storeBackspace}, {'f', storeFormfeed}, {'n', storeNewline}, {'r', storeReturn}, {'t', storeTab}} {
		machine.code = append(machine.code, 0x3c, escaped.from) // cmp al, escape code
		if err := machine.emitConditionalJump(0x84, escaped.label); err != nil {
			return err
		}
	}
	machine.code = append(machine.code, 0x3c, 'u') // cmp al, 'u'
	if err := machine.emitConditionalJump(0x84, unicodeEscape); err != nil {
		return err
	}
	if err := machine.emitJump(typeError); err != nil {
		return err
	}
	for _, escaped := range []struct {
		label int
		value byte
	}{{storeQuote, '"'}, {storeBackslash, '\\'}, {storeSlash, '/'}, {storeBackspace, 0x08}, {storeFormfeed, 0x0c}, {storeNewline, 0x0a}, {storeReturn, 0x0d}, {storeTab, 0x09}} {
		if err := machine.bind(escaped.label); err != nil {
			return err
		}
		machine.code = append(machine.code, 0xb0, escaped.value) // mov al, decoded byte
		if err := machine.emitJump(storeSimple); err != nil {
			return err
		}
	}
	if err := machine.bind(storeSimple); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x43, 0x88, 0x44, 0x18, 0x08, // mov [r8+r11+8], al
		0x49, 0xff, 0xc2, // inc r10
		0x49, 0xff, 0xc3, // inc r11
	)
	if err := machine.emitJump(copyLoop); err != nil {
		return err
	}

	if err := machine.bind(unicodeEscape); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x49, 0xff, 0xc2, // inc r10 (first hex digit)
		0x4c, 0x89, 0xd0, // mov rax, r10
		0x48, 0x83, 0xc0, 0x04, // add rax, 4
		0x4c, 0x39, 0xc8, // cmp rax, r9
	)
	if err := machine.emitConditionalJump(0x87, typeError); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x45, 0x31, 0xe4, // xor r12d, r12d
		0x41, 0xbd, 0x04, 0x00, 0x00, 0x00, // mov r13d, 4
	)
	if err := machine.emitJSONHex4(firstHexDone, typeError); err != nil {
		return err
	}
	if err := machine.bind(firstHexDone); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x41, 0x81, 0xfc, 0x00, 0xd8, 0x00, 0x00, // cmp r12d, 0xd800
	)
	if err := machine.emitConditionalJump(0x82, unicodeReady); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x41, 0x81, 0xfc, 0xff, 0xdb, 0x00, 0x00) // cmp r12d, 0xdbff
	if err := machine.emitConditionalJump(0x86, unicodeHigh); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x41, 0x81, 0xfc, 0xff, 0xdf, 0x00, 0x00) // cmp r12d, 0xdfff
	if err := machine.emitConditionalJump(0x86, unicodeLow); err != nil {
		return err
	}
	if err := machine.emitJump(unicodeReady); err != nil {
		return err
	}
	if err := machine.bind(unicodeLow); err != nil {
		return err
	}
	if err := machine.emitJump(unicodeReplacement); err != nil {
		return err
	}
	if err := machine.bind(unicodeHigh); err != nil {
		return err
	}
	// A high surrogate is paired only with the immediately following \uXXXX.
	machine.code = append(machine.code,
		0x4c, 0x89, 0x54, 0x24, 0x20, // mov [rsp+32], r10 (possible next escape)
		0x45, 0x89, 0xe6, // mov r14d, r12d
		0x4c, 0x89, 0xd0, // mov rax, r10
		0x48, 0x83, 0xc0, 0x06, // add rax, 6
		0x4c, 0x39, 0xc8, // cmp rax, r9
	)
	if err := machine.emitConditionalJump(0x87, unicodeReplacement); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x43, 0x0f, 0xb6, 0x44, 0x10, 0x08, // movzx eax, byte [r8+r10+8]
		0x3c, '\\', // cmp al, '\\'
	)
	if err := machine.emitConditionalJump(0x85, unicodeReplacement); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x49, 0xff, 0xc2, // inc r10
		0x43, 0x0f, 0xb6, 0x44, 0x10, 0x08, // movzx eax, byte [r8+r10+8]
		0x3c, 'u', // cmp al, 'u'
	)
	if err := machine.emitConditionalJump(0x85, unicodeReplacementRestore); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x49, 0xff, 0xc2, // inc r10 (low surrogate digits)
		0x45, 0x31, 0xe4, // xor r12d, r12d
		0x41, 0xbd, 0x04, 0x00, 0x00, 0x00, // mov r13d, 4
	)
	if err := machine.emitJSONHex4(secondHexDone, typeError); err != nil {
		return err
	}
	if err := machine.bind(secondHexDone); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x41, 0x81, 0xfc, 0x00, 0xdc, 0x00, 0x00) // cmp r12d, 0xdc00
	if err := machine.emitConditionalJump(0x82, unicodeReplacementRestore); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x41, 0x81, 0xfc, 0xff, 0xdf, 0x00, 0x00) // cmp r12d, 0xdfff
	if err := machine.emitConditionalJump(0x87, unicodeReplacementRestore); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x41, 0x81, 0xec, 0x00, 0xdc, 0x00, 0x00, // sub r12d, 0xdc00
		0x41, 0x81, 0xee, 0x00, 0xd8, 0x00, 0x00, // sub r14d, 0xd800
		0x41, 0xc1, 0xe6, 0x0a, // shl r14d, 10
		0x45, 0x01, 0xf4, // add r12d, r14d
		0x41, 0x81, 0xc4, 0x00, 0x00, 0x01, 0x00, // add r12d, 0x10000
	)
	if err := machine.emitJump(encodeRune); err != nil {
		return err
	}
	if err := machine.bind(unicodeReplacementRestore); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x8b, 0x54, 0x24, 0x20) // mov r10, [rsp+32]
	if err := machine.emitJump(unicodeReplacement); err != nil {
		return err
	}
	if err := machine.bind(unicodeReplacement); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x41, 0xbc, 0xfd, 0xff, 0x00, 0x00) // mov r12d, 0xfffd
	if err := machine.emitJump(encodeRune); err != nil {
		return err
	}
	if err := machine.bind(unicodeReady); err != nil {
		return err
	}
	if err := machine.emitJump(encodeRune); err != nil {
		return err
	}

	if err := machine.bind(encodeRune); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x41, 0x81, 0xfc, 0x80, 0x00, 0x00, 0x00) // cmp r12d, 0x80
	if err := machine.emitConditionalJump(0x83, encodeTwo); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x44, 0x89, 0xe2, // mov edx, r12d
		0x43, 0x88, 0x54, 0x18, 0x08, // mov [r8+r11+8], dl
		0x49, 0xff, 0xc3, // inc r11
	)
	if err := machine.emitJump(encoded); err != nil {
		return err
	}
	if err := machine.bind(encodeTwo); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x41, 0x81, 0xfc, 0x00, 0x08, 0x00, 0x00) // cmp r12d, 0x800
	if err := machine.emitConditionalJump(0x83, encodeThree); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x44, 0x89, 0xe2, 0xc1, 0xea, 0x06, 0x83, 0xca, 0xc0, // edx=(cp>>6)|0xc0
		0x43, 0x88, 0x54, 0x18, 0x08, 0x49, 0xff, 0xc3,
		0x44, 0x89, 0xe2, 0x83, 0xe2, 0x3f, 0x83, 0xca, 0x80, // edx=(cp&0x3f)|0x80
		0x43, 0x88, 0x54, 0x18, 0x08, 0x49, 0xff, 0xc3,
	)
	if err := machine.emitJump(encoded); err != nil {
		return err
	}
	if err := machine.bind(encodeThree); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x41, 0x81, 0xfc, 0x00, 0x00, 0x01, 0x00) // cmp r12d, 0x10000
	if err := machine.emitConditionalJump(0x83, encodeFour); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x44, 0x89, 0xe2, 0xc1, 0xea, 0x0c, 0x83, 0xca, 0xe0,
		0x43, 0x88, 0x54, 0x18, 0x08, 0x49, 0xff, 0xc3,
		0x44, 0x89, 0xe2, 0xc1, 0xea, 0x06, 0x83, 0xe2, 0x3f, 0x83, 0xca, 0x80,
		0x43, 0x88, 0x54, 0x18, 0x08, 0x49, 0xff, 0xc3,
		0x44, 0x89, 0xe2, 0x83, 0xe2, 0x3f, 0x83, 0xca, 0x80,
		0x43, 0x88, 0x54, 0x18, 0x08, 0x49, 0xff, 0xc3,
	)
	if err := machine.emitJump(encoded); err != nil {
		return err
	}
	if err := machine.bind(encodeFour); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x44, 0x89, 0xe2, 0xc1, 0xea, 0x12, 0x83, 0xca, 0xf0,
		0x43, 0x88, 0x54, 0x18, 0x08, 0x49, 0xff, 0xc3,
		0x44, 0x89, 0xe2, 0xc1, 0xea, 0x0c, 0x83, 0xe2, 0x3f, 0x83, 0xca, 0x80,
		0x43, 0x88, 0x54, 0x18, 0x08, 0x49, 0xff, 0xc3,
		0x44, 0x89, 0xe2, 0xc1, 0xea, 0x06, 0x83, 0xe2, 0x3f, 0x83, 0xca, 0x80,
		0x43, 0x88, 0x54, 0x18, 0x08, 0x49, 0xff, 0xc3,
		0x44, 0x89, 0xe2, 0x83, 0xe2, 0x3f, 0x83, 0xca, 0x80,
		0x43, 0x88, 0x54, 0x18, 0x08, 0x49, 0xff, 0xc3,
	)
	if err := machine.emitJump(encoded); err != nil {
		return err
	}
	if err := machine.bind(encoded); err != nil {
		return err
	}
	if err := machine.emitJump(copyLoop); err != nil {
		return err
	}

	if err := machine.bind(success); err != nil {
		return err
	}
	if preserveCursor {
		machine.code = append(machine.code, 0x4c, 0x8b, 0x54, 0x24, 0x28) // restore source cursor
	}
	machine.code = append(machine.code,
		0x48, 0x8b, 0x44, 0x24, 0x18, // mov rax, [rsp+24]
		0x4c, 0x89, 0x18, // mov [rax], r11
		0x48, 0x83, 0xc4, 0x30, // add rsp, 48
	)
	if err := box(0); err != nil {
		return err
	}
	if err := machine.emitJump(done); err != nil {
		return err
	}
	if err := machine.bind(typeError); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x83, 0xc4, 0x30) // add rsp, 48
	machine.emitStringAddress("JSON value is not a string")
	if err := box(1); err != nil {
		return err
	}
	if err := machine.emitJump(done); err != nil {
		return err
	}
	return machine.bind(done)
}

// emitJSONHex4 reads four hex digits at R8+R10+8, updates the code point in
// R12D, and advances R10 past the digits before branching to done.
func (machine *directMachine) emitJSONHex4(done, invalid int) error {
	loop := machine.newLabel()
	decimal := machine.newLabel()
	upper := machine.newLabel()
	lower := machine.newLabel()
	uppercaseDigit := machine.newLabel()
	value := machine.newLabel()

	if err := machine.bind(loop); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x43, 0x0f, 0xb6, 0x54, 0x10, 0x08) // movzx edx, byte [r8+r10+8]
	machine.code = append(machine.code, 0x83, 0xfa, '0')                    // cmp edx, '0'
	if err := machine.emitConditionalJump(0x82, upper); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x83, 0xfa, '9') // cmp edx, '9'
	if err := machine.emitConditionalJump(0x86, decimal); err != nil {
		return err
	}
	if err := machine.bind(upper); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x83, 0xfa, 'A') // cmp edx, 'A'
	if err := machine.emitConditionalJump(0x82, lower); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x83, 0xfa, 'F') // cmp edx, 'F'
	if err := machine.emitConditionalJump(0x86, decimal); err != nil {
		return err
	}
	if err := machine.bind(lower); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x83, 0xfa, 'a') // cmp edx, 'a'
	if err := machine.emitConditionalJump(0x82, invalid); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x83, 0xfa, 'f') // cmp edx, 'f'
	if err := machine.emitConditionalJump(0x87, invalid); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x83, 0xea, 'a'-10) // sub edx, 'a'-10
	if err := machine.emitJump(value); err != nil {
		return err
	}
	if err := machine.bind(decimal); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x83, 0xfa, '9') // cmp edx, '9'
	if err := machine.emitConditionalJump(0x87, uppercaseDigit); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x83, 0xea, '0') // sub edx, '0'
	if err := machine.emitJump(value); err != nil {
		return err
	}
	if err := machine.bind(uppercaseDigit); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x83, 0xea, 'A'-10) // sub edx, 'A'-10
	if err := machine.bind(value); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x41, 0xc1, 0xe4, 0x04, // shl r12d, 4
		0x41, 0x09, 0xd4, // or r12d, edx
		0x49, 0xff, 0xc2, // inc r10
		0x41, 0xff, 0xcd, // dec r13d
	)
	if err := machine.emitConditionalJump(0x85, loop); err != nil {
		return err
	}
	return machine.emitJump(done)
}
