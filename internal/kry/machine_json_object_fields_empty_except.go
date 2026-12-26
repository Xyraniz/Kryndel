package kry

// emitJSONFieldSetValid emits a check for the fieldset String stored at the
// given stack offsets. It falls through on valid input and jumps to invalid
// for malformed framing or an empty token.
func (machine *directMachine) emitJSONFieldSetValid(pointerOffset, lengthOffset byte, invalid int) error {
	valid := machine.newLabel()
	loop := machine.newLabel()
	checkPrevious := machine.newLabel()
	advance := machine.newLabel()

	machine.code = append(machine.code, 0x48, 0x83, 0x7c, 0x24, lengthOffset, 0x00) // cmp qword [rsp+len], 0
	if err := machine.emitConditionalJump(0x84, valid); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x83, 0x7c, 0x24, lengthOffset, 0x03) // cmp qword [rsp+len], 3
	if err := machine.emitConditionalJump(0x82, invalid); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x4c, 0x8b, 0x7c, 0x24, pointerOffset, // r15 = fieldset
		0x43, 0x0f, 0xb6, 0x47, 0x08, // movzx eax, byte [r15+8]
		0x3c, '|', // cmp al, '|'
	)
	if err := machine.emitConditionalJump(0x85, invalid); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x4c, 0x8b, 0x54, 0x24, lengthOffset, // r10 = fieldset length
		0x49, 0xff, 0xca, // dec r10 (final separator offset)
		0x43, 0x0f, 0xb6, 0x44, 0x17, 0x08, // movzx eax, byte [r15+r10+8]
		0x3c, '|', // cmp al, '|'
	)
	if err := machine.emitConditionalJump(0x85, invalid); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xc7, 0xc2, 0x01, 0x00, 0x00, 0x00) // r10 = 1
	if err := machine.emitJump(loop); err != nil {
		return err
	}
	if err := machine.bind(loop); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x3b, 0x54, 0x24, lengthOffset) // cmp r10, [rsp+len]
	if err := machine.emitConditionalJump(0x83, valid); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x43, 0x0f, 0xb6, 0x44, 0x17, 0x08) // movzx eax, byte [r15+r10+8]
	machine.code = append(machine.code, 0x3c, '|')                          // cmp al, '|'
	if err := machine.emitConditionalJump(0x84, checkPrevious); err != nil {
		return err
	}
	if err := machine.emitJump(advance); err != nil {
		return err
	}
	if err := machine.bind(checkPrevious); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x43, 0x0f, 0xb6, 0x44, 0x17, 0x07, // movzx eax, byte [r15+r10+7]
		0x3c, '|', // cmp al, '|'
	)
	if err := machine.emitConditionalJump(0x84, invalid); err != nil {
		return err
	}
	if err := machine.bind(advance); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc2) // inc r10
	if err := machine.emitJump(loop); err != nil {
		return err
	}
	return machine.bind(valid)
}

// emitJSONFieldSetContains emits a token membership check. The candidate
// fieldset is at +48, its token starts at +96 and its byte length is at +120.
// RAX is one when the requested set contains that exact token.
func (machine *directMachine) emitJSONFieldSetContains(pointerOffset, lengthOffset byte) error {
	setEmpty := machine.newLabel()
	tokenLoop := machine.newLabel()
	tokenScan := machine.newLabel()
	tokenReady := machine.newLabel()
	tokenNext := machine.newLabel()
	byteLoop := machine.newLabel()
	found := machine.newLabel()
	notFound := machine.newLabel()
	done := machine.newLabel()

	machine.code = append(machine.code,
		0x4c, 0x8b, 0x7c, 0x24, pointerOffset, // r15 = searched fieldset
		0x4c, 0x8b, 0x64, 0x24, 0x78, // r12 = candidate token length [rsp+120]
		0x4c, 0x8b, 0x74, 0x24, lengthOffset, // r14 = set length
		0x4d, 0x85, 0xf6, // test r14, r14
	)
	if err := machine.emitConditionalJump(0x84, setEmpty); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x49, 0xff, 0xce, // dec r14 (final separator offset)
		0x48, 0x8b, 0x7c, 0x24, 0x30, // rdi = candidates
		0x48, 0x03, 0x7c, 0x24, 0x60, // rdi += candidate start [rsp+96]
		0x48, 0x83, 0xc7, 0x08, // rdi points at candidate bytes
		0x49, 0xc7, 0xc2, 0x01, 0x00, 0x00, 0x00, // r10 = first token start
	)
	if err := machine.emitJump(tokenLoop); err != nil {
		return err
	}
	if err := machine.bind(setEmpty); err != nil {
		return err
	}
	if err := machine.emitJump(notFound); err != nil {
		return err
	}
	if err := machine.bind(tokenLoop); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x4d, 0x39, 0xf2, // cmp r10, r14
	)
	if err := machine.emitConditionalJump(0x83, notFound); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4d, 0x89, 0xd5) // r13 = token start
	if err := machine.emitJump(tokenScan); err != nil {
		return err
	}
	if err := machine.bind(tokenScan); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x43, 0x0f, 0xb6, 0x44, 0x17, 0x08, // movzx eax, byte [r15+r10+8]
		0x3c, '|', // cmp al, '|'
	)
	if err := machine.emitConditionalJump(0x84, tokenReady); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc2) // inc r10
	if err := machine.emitJump(tokenScan); err != nil {
		return err
	}
	if err := machine.bind(tokenReady); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x4c, 0x89, 0xd0, // rax = token end
		0x4c, 0x29, 0xe8, // rax -= token start (r13)
		0x48, 0x3b, 0x44, 0x24, 0x78, // cmp rax, candidate token length
	)
	if err := machine.emitConditionalJump(0x85, tokenNext); err != nil {
		return err
	}
	// R13 is the field token start. Build RSI at its first byte; RDI already
	// points at the candidate's first byte.
	machine.code = append(machine.code,
		0x4c, 0x8b, 0x7c, 0x24, pointerOffset, // r15 = fieldset
		0x4c, 0x89, 0xfe, // rsi = r15
		0x4c, 0x01, 0xee, // rsi += r13
		0x48, 0x83, 0xc6, 0x08, // rsi points at field token bytes
		0x45, 0x31, 0xdb, // xor r11d, r11d (byte index)
	)
	if err := machine.emitJump(byteLoop); err != nil {
		return err
	}
	if err := machine.bind(byteLoop); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x4d, 0x3b, 0xdc, // cmp r11, r12
	)
	if err := machine.emitConditionalJump(0x83, found); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x42, 0x0f, 0xb6, 0x04, 0x1f, // movzx eax, byte [rdi+r11]
		0x42, 0x0f, 0xb6, 0x14, 0x1e, // movzx edx, byte [rsi+r11]
		0x38, 0xd0, // cmp al, dl
	)
	if err := machine.emitConditionalJump(0x85, tokenNext); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc3) // inc r11
	if err := machine.emitJump(byteLoop); err != nil {
		return err
	}
	if err := machine.bind(tokenNext); err != nil {
		return err
	}
	// The field token ends at R10; continue at the byte after its delimiter.
	machine.code = append(machine.code,
		0x49, 0xff, 0xc2, // inc r10
	)
	if err := machine.emitJump(tokenLoop); err != nil {
		return err
	}
	if err := machine.bind(found); err != nil {
		return err
	}
	machine.emitMoveImmediate(1)
	if err := machine.emitJump(done); err != nil {
		return err
	}
	if err := machine.bind(notFound); err != nil {
		return err
	}
	machine.emitMoveImmediate(0)
	if err := machine.emitJump(done); err != nil {
		return err
	}
	return machine.bind(done)
}

// emitJSONObjectFieldsEmptyExcept expects R8=Json, R9=candidates, R10=allowed,
// and R11=empty-array fieldset. For every candidate token it scans the root
// object, retaining only whether the last duplicate is null or an empty array.
// No key or object value is materialized.
func (machine *directMachine) emitJSONObjectFieldsEmptyExcept() error {
	rootLeading := machine.newLabel()
	rootLeadingAdvance := machine.newLabel()
	rootOpen := machine.newLabel()
	candidateStart := machine.newLabel()
	candidateScan := machine.newLabel()
	candidateReady := machine.newLabel()
	objectMember := machine.newLabel()
	objectMemberAdvance := machine.newLabel()
	objectKey := machine.newLabel()
	keyColon := machine.newLabel()
	keyColonAdvance := machine.newLabel()
	valueLeading := machine.newLabel()
	valueLeadingAdvance := machine.newLabel()
	classify := machine.newLabel()
	classifyNoMatch := machine.newLabel()
	classifyNull := machine.newLabel()
	classifyArray := machine.newLabel()
	classifyArrayScan := machine.newLabel()
	classifyArrayAdvance := machine.newLabel()
	classifyArrayEmpty := machine.newLabel()
	valueScan := machine.newLabel()
	valueScanLoop := machine.newLabel()
	valueString := machine.newLabel()
	valueEscaped := machine.newLabel()
	valueEscapeStart := machine.newLabel()
	valueQuoteClose := machine.newLabel()
	valueOpenString := machine.newLabel()
	valueOpenNested := machine.newLabel()
	valueCloseNested := machine.newLabel()
	valueCloseNestedInner := machine.newLabel()
	valueComma := machine.newLabel()
	valueAdvance := machine.newLabel()
	valueDone := machine.newLabel()
	memberComma := machine.newLabel()
	objectDone := machine.newLabel()
	candidatePass := machine.newLabel()
	emptyArrayCheck := machine.newLabel()
	falseResult := machine.newLabel()
	trueResult := machine.newLabel()
	done := machine.newLabel()

	// Fixed locals after the PE home area: Json ptr/len +32/+40; candidates
	// ptr/len +48/+56; allowed +64/+72; empty arrays +80/+88; candidate start
	// +96; shared key-compare equality +104; surrogate cursor +112; candidate
	// length +120; object body start +128; last found/null/empty-array flags
	// +136/+144/+152; saved object key cursor +160.
	machine.code = append(machine.code,
		0x48, 0x81, 0xec, 0xb0, 0x00, 0x00, 0x00, // sub rsp, 176
		0x4c, 0x89, 0x44, 0x24, 0x20, // [rsp+32] = Json
		0x4c, 0x89, 0x4c, 0x24, 0x30, // [rsp+48] = candidates
		0x4c, 0x89, 0x54, 0x24, 0x40, // [rsp+64] = allowed
		0x4c, 0x89, 0x5c, 0x24, 0x50, // [rsp+80] = empty arrays
		0x4d, 0x8b, 0x08, // r9 = Json byte length
		0x4c, 0x89, 0x4c, 0x24, 0x28, // [rsp+40] = Json byte length
		0x4c, 0x8b, 0x4c, 0x24, 0x30, // r9 = candidates String
		0x4d, 0x8b, 0x09, // r9 = candidate byte length
		0x4c, 0x89, 0x4c, 0x24, 0x38, // [rsp+56] = candidate byte length
		0x4c, 0x8b, 0x4c, 0x24, 0x40, // r9 = allowed String
		0x4d, 0x8b, 0x09, // r9 = allowed byte length
		0x4c, 0x89, 0x4c, 0x24, 0x48, // [rsp+72] = allowed byte length
		0x4c, 0x8b, 0x4c, 0x24, 0x50, // r9 = empty-array String
		0x4d, 0x8b, 0x09, // r9 = empty-array byte length
		0x4c, 0x89, 0x4c, 0x24, 0x58, // [rsp+88] = empty-array byte length
		0x4c, 0x8b, 0x4c, 0x24, 0x28, // restore r9 = Json byte length
		0x45, 0x31, 0xd2, // xor r10d, r10d
	)

	// Validate all three fieldsets before consulting the document.
	if err := machine.emitJSONFieldSetValid(0x30, 0x38, falseResult); err != nil {
		return err
	}
	if err := machine.emitJSONFieldSetValid(0x40, 0x48, falseResult); err != nil {
		return err
	}
	if err := machine.emitJSONFieldSetValid(0x50, 0x58, falseResult); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x45, 0x31, 0xd2) // xor r10d, r10d
	if err := machine.emitJump(rootLeading); err != nil {
		return err
	}

	if err := machine.bind(rootLeading); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4d, 0x39, 0xca) // cmp r10, r9
	if err := machine.emitConditionalJump(0x83, falseResult); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x43, 0x0f, 0xb6, 0x44, 0x10, 0x08) // movzx eax, byte [r8+r10+8]
	if err := machine.emitJSONWhitespaceBranch(rootLeadingAdvance); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x3c, '{') // cmp al, '{'
	if err := machine.emitConditionalJump(0x84, rootOpen); err != nil {
		return err
	}
	if err := machine.emitJump(falseResult); err != nil {
		return err
	}
	if err := machine.bind(rootLeadingAdvance); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc2) // inc r10
	if err := machine.emitJump(rootLeading); err != nil {
		return err
	}
	if err := machine.bind(rootOpen); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x49, 0xff, 0xc2, // inc r10 (first byte after '{')
		0x4c, 0x89, 0x94, 0x24, 0x80, 0x00, 0x00, 0x00, // [rsp+128] = object body start
		0x48, 0x83, 0x7c, 0x24, 0x38, 0x00, // cmp candidate length, 0
	)
	if err := machine.emitConditionalJump(0x84, trueResult); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0xc7, 0x44, 0x24, 0x60, 0x01, 0x00, 0x00, 0x00) // candidate start = 1
	if err := machine.emitJump(candidateStart); err != nil {
		return err
	}

	if err := machine.bind(candidateStart); err != nil {
		return err
	}
	// All fieldsets are valid, so the next candidate starts at a nonempty token
	// or at the final delimiter, where iteration is complete.
	machine.code = append(machine.code,
		0x48, 0x8b, 0x44, 0x24, 0x38, // rax = candidate length
		0x48, 0xff, 0xc8, // dec rax (final separator offset)
		0x4c, 0x8b, 0x54, 0x24, 0x60, // r10 = candidate start
		0x49, 0x39, 0xc2, // cmp r10, rax
	)
	if err := machine.emitConditionalJump(0x83, trueResult); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x4c, 0x8b, 0x7c, 0x24, 0x30, // r15 = candidates
	)
	if err := machine.emitJump(candidateScan); err != nil {
		return err
	}
	if err := machine.bind(candidateScan); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x43, 0x0f, 0xb6, 0x44, 0x17, 0x08, // movzx eax, byte [r15+r10+8]
		0x3c, '|', // cmp al, '|'
	)
	if err := machine.emitConditionalJump(0x84, candidateReady); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc2) // inc r10
	if err := machine.emitJump(candidateScan); err != nil {
		return err
	}
	if err := machine.bind(candidateReady); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x4c, 0x89, 0xd0, // rax = candidate end (r10)
		0x48, 0x2b, 0x44, 0x24, 0x60, // rax -= candidate start
		0x48, 0x89, 0x44, 0x24, 0x78, // [rsp+120] = candidate token length
	)
	if err := machine.emitJSONFieldSetContains(0x40, 0x48); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x85, 0xc0) // test rax, rax
	if err := machine.emitConditionalJump(0x85, candidatePass); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0xc6, 0x84, 0x24, 0x88, 0x00, 0x00, 0x00, 0x00, // found = 0
		0xc6, 0x84, 0x24, 0x90, 0x00, 0x00, 0x00, 0x00, // last null = 0
		0xc6, 0x84, 0x24, 0x98, 0x00, 0x00, 0x00, 0x00, // last empty array = 0
		0x4c, 0x8b, 0x94, 0x24, 0x80, 0x00, 0x00, 0x00, // r10 = object body start
	)
	if err := machine.emitJump(objectMember); err != nil {
		return err
	}

	if err := machine.bind(objectMember); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4d, 0x39, 0xca) // cmp r10, r9
	if err := machine.emitConditionalJump(0x83, falseResult); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x43, 0x0f, 0xb6, 0x44, 0x10, 0x08) // movzx eax, byte [r8+r10+8]
	if err := machine.emitJSONWhitespaceBranch(objectMemberAdvance); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x3c, '}') // cmp al, '}'
	if err := machine.emitConditionalJump(0x84, objectDone); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x3c, '"') // cmp al, '"'
	if err := machine.emitConditionalJump(0x84, objectKey); err != nil {
		return err
	}
	if err := machine.emitJump(falseResult); err != nil {
		return err
	}
	if err := machine.bind(objectMemberAdvance); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc2) // inc r10
	if err := machine.emitJump(objectMember); err != nil {
		return err
	}
	if err := machine.bind(objectKey); err != nil {
		return err
	}
	// RDI points to the current candidate token. The shared streaming helper
	// leaves R10 after the quote and sets its equality local at +104.
	machine.code = append(machine.code,
		0x4c, 0x89, 0x94, 0x24, 0xa0, 0x00, 0x00, 0x00, // save JSON key cursor at +160
		0x4c, 0x8b, 0x7c, 0x24, 0x30, // r15 = candidates
		0x4c, 0x8b, 0x54, 0x24, 0x60, // r10 = candidate start
		0x4b, 0x8d, 0x7c, 0x17, 0x08, // rdi = candidate bytes
		0x4c, 0x8b, 0x94, 0x24, 0xa0, 0x00, 0x00, 0x00, // restore JSON key cursor
	)
	if err := machine.emitJSONDecodedKeyCompare(0x78, 0x68, falseResult); err != nil {
		return err
	}
	if err := machine.emitJump(keyColon); err != nil {
		return err
	}

	if err := machine.bind(keyColon); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4d, 0x39, 0xca) // cmp r10, r9
	if err := machine.emitConditionalJump(0x83, falseResult); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x43, 0x0f, 0xb6, 0x44, 0x10, 0x08) // movzx eax, byte [r8+r10+8]
	if err := machine.emitJSONWhitespaceBranch(keyColonAdvance); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x3c, ':') // cmp al, ':'
	if err := machine.emitConditionalJump(0x85, falseResult); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc2) // inc r10
	if err := machine.emitJump(valueLeading); err != nil {
		return err
	}
	if err := machine.bind(keyColonAdvance); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc2) // inc r10
	if err := machine.emitJump(keyColon); err != nil {
		return err
	}

	if err := machine.bind(valueLeading); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4d, 0x39, 0xca) // cmp r10, r9
	if err := machine.emitConditionalJump(0x83, falseResult); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x43, 0x0f, 0xb6, 0x44, 0x10, 0x08) // movzx eax, byte [r8+r10+8]
	if err := machine.emitJSONWhitespaceBranch(valueLeadingAdvance); err != nil {
		return err
	}
	if err := machine.emitJump(classify); err != nil {
		return err
	}
	if err := machine.bind(valueLeadingAdvance); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc2) // inc r10
	if err := machine.emitJump(valueLeading); err != nil {
		return err
	}

	if err := machine.bind(classify); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x80, 0xbc, 0x24, 0x68, 0x00, 0x00, 0x00, 0x00) // cmp matched key flag, 0
	if err := machine.emitConditionalJump(0x84, classifyNoMatch); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0xc6, 0x84, 0x24, 0x88, 0x00, 0x00, 0x00, 0x01, // found = 1
		0xc6, 0x84, 0x24, 0x90, 0x00, 0x00, 0x00, 0x00, // last null = 0
		0xc6, 0x84, 0x24, 0x98, 0x00, 0x00, 0x00, 0x00, // last empty array = 0
		0x43, 0x0f, 0xb6, 0x44, 0x10, 0x08, // movzx eax, byte [r8+r10+8]
		0x3c, 'n', // cmp al, 'n' (validated JSON makes this exactly null)
	)
	if err := machine.emitConditionalJump(0x84, classifyNull); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x3c, '[') // cmp al, '['
	if err := machine.emitConditionalJump(0x84, classifyArray); err != nil {
		return err
	}
	if err := machine.emitJump(valueScan); err != nil {
		return err
	}
	if err := machine.bind(classifyNoMatch); err != nil {
		return err
	}
	if err := machine.emitJump(valueScan); err != nil {
		return err
	}
	if err := machine.bind(classifyNull); err != nil {
		return err
	}
	machine.code = append(machine.code, 0xc6, 0x84, 0x24, 0x90, 0x00, 0x00, 0x00, 0x01) // last null = 1
	if err := machine.emitJump(valueScan); err != nil {
		return err
	}
	if err := machine.bind(classifyArray); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x4d, 0x89, 0xd3, // r11 = value start
		0x49, 0xff, 0xc3, // inc r11 (first byte after '[')
	)
	if err := machine.emitJump(classifyArrayScan); err != nil {
		return err
	}
	if err := machine.bind(classifyArrayScan); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4d, 0x39, 0xcb) // cmp r11, r9
	if err := machine.emitConditionalJump(0x83, falseResult); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x43, 0x0f, 0xb6, 0x44, 0x18, 0x08) // movzx eax, byte [r8+r11+8]
	if err := machine.emitJSONWhitespaceBranch(classifyArrayAdvance); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x3c, ']') // cmp al, ']'
	if err := machine.emitConditionalJump(0x84, classifyArrayEmpty); err != nil {
		return err
	}
	if err := machine.emitJump(valueScan); err != nil {
		return err
	}
	if err := machine.bind(classifyArrayAdvance); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc3) // inc r11
	if err := machine.emitJump(classifyArrayScan); err != nil {
		return err
	}
	if err := machine.bind(classifyArrayEmpty); err != nil {
		return err
	}
	machine.code = append(machine.code, 0xc6, 0x84, 0x24, 0x98, 0x00, 0x00, 0x00, 0x01) // last empty array = 1
	if err := machine.emitJump(valueScan); err != nil {
		return err
	}

	if err := machine.bind(valueScan); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x45, 0x31, 0xe4, // xor r12d, r12d (nested depth)
		0x45, 0x31, 0xed, // xor r13d, r13d (in string)
		0x45, 0x31, 0xf6, // xor r14d, r14d (escape)
	)
	if err := machine.emitJump(valueScanLoop); err != nil {
		return err
	}
	if err := machine.bind(valueScanLoop); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4d, 0x39, 0xca) // cmp r10, r9
	if err := machine.emitConditionalJump(0x83, falseResult); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x43, 0x0f, 0xb6, 0x44, 0x10, 0x08) // movzx eax, byte [r8+r10+8]
	machine.code = append(machine.code, 0x45, 0x85, 0xed)                   // test r13d, r13d
	if err := machine.emitConditionalJump(0x85, valueString); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x3c, '"') // cmp al, '"'
	if err := machine.emitConditionalJump(0x84, valueOpenString); err != nil {
		return err
	}
	for _, delimiter := range []byte{'[', '{'} {
		machine.code = append(machine.code, 0x3c, delimiter) // cmp al, nested opener
		if err := machine.emitConditionalJump(0x84, valueOpenNested); err != nil {
			return err
		}
	}
	for _, delimiter := range []byte{']', '}'} {
		machine.code = append(machine.code, 0x3c, delimiter) // cmp al, nested closer
		if err := machine.emitConditionalJump(0x84, valueCloseNested); err != nil {
			return err
		}
	}
	machine.code = append(machine.code, 0x3c, ',') // cmp al, ','
	if err := machine.emitConditionalJump(0x84, valueComma); err != nil {
		return err
	}
	if err := machine.emitJump(valueAdvance); err != nil {
		return err
	}
	if err := machine.bind(valueString); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x45, 0x85, 0xf6) // test r14d, r14d
	if err := machine.emitConditionalJump(0x85, valueEscaped); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x3c, '\\') // cmp al, '\\'
	if err := machine.emitConditionalJump(0x84, valueEscapeStart); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x3c, '"') // cmp al, '"'
	if err := machine.emitConditionalJump(0x84, valueQuoteClose); err != nil {
		return err
	}
	if err := machine.emitJump(valueAdvance); err != nil {
		return err
	}
	if err := machine.bind(valueEscaped); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x45, 0x31, 0xf6) // xor r14d, r14d
	if err := machine.emitJump(valueAdvance); err != nil {
		return err
	}
	if err := machine.bind(valueEscapeStart); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x41, 0xbe, 0x01, 0x00, 0x00, 0x00) // mov r14d, 1
	if err := machine.emitJump(valueAdvance); err != nil {
		return err
	}
	if err := machine.bind(valueQuoteClose); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x45, 0x31, 0xed) // xor r13d, r13d
	if err := machine.emitJump(valueAdvance); err != nil {
		return err
	}
	if err := machine.bind(valueOpenString); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x41, 0xbd, 0x01, 0x00, 0x00, 0x00) // mov r13d, 1
	if err := machine.emitJump(valueAdvance); err != nil {
		return err
	}
	if err := machine.bind(valueOpenNested); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc4) // inc r12
	if err := machine.emitJump(valueAdvance); err != nil {
		return err
	}
	if err := machine.bind(valueCloseNested); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4d, 0x85, 0xe4) // test r12, r12
	if err := machine.emitConditionalJump(0x85, valueCloseNestedInner); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x3c, ']') // cmp al, ']'
	if err := machine.emitConditionalJump(0x84, falseResult); err != nil {
		return err
	}
	if err := machine.emitJump(valueDone); err != nil {
		return err
	}
	if err := machine.bind(valueCloseNestedInner); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xcc) // dec r12
	if err := machine.emitJump(valueAdvance); err != nil {
		return err
	}
	if err := machine.bind(valueComma); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4d, 0x85, 0xe4) // test r12, r12
	if err := machine.emitConditionalJump(0x85, valueAdvance); err != nil {
		return err
	}
	if err := machine.emitJump(valueDone); err != nil {
		return err
	}
	if err := machine.bind(valueAdvance); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc2) // inc r10
	if err := machine.emitJump(valueScanLoop); err != nil {
		return err
	}
	if err := machine.bind(valueDone); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x43, 0x0f, 0xb6, 0x44, 0x10, 0x08) // reload comma or root brace
	machine.code = append(machine.code, 0x3c, ',')                          // cmp al, ','
	if err := machine.emitConditionalJump(0x84, memberComma); err != nil {
		return err
	}
	if err := machine.emitJump(objectDone); err != nil {
		return err
	}
	if err := machine.bind(memberComma); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc2) // inc r10
	if err := machine.emitJump(objectMember); err != nil {
		return err
	}

	if err := machine.bind(objectDone); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x80, 0xbc, 0x24, 0x88, 0x00, 0x00, 0x00, 0x00, // cmp found, 0
	)
	if err := machine.emitConditionalJump(0x84, candidatePass); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x80, 0xbc, 0x24, 0x90, 0x00, 0x00, 0x00, 0x00, // cmp last null, 0
	)
	if err := machine.emitConditionalJump(0x85, candidatePass); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x80, 0xbc, 0x24, 0x98, 0x00, 0x00, 0x00, 0x00) // cmp last empty array, 0
	if err := machine.emitConditionalJump(0x84, falseResult); err != nil {
		return err
	}
	if err := machine.emitJump(emptyArrayCheck); err != nil {
		return err
	}
	if err := machine.bind(emptyArrayCheck); err != nil {
		return err
	}
	if err := machine.emitJSONFieldSetContains(0x50, 0x58); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x85, 0xc0) // test rax, rax
	if err := machine.emitConditionalJump(0x84, falseResult); err != nil {
		return err
	}
	if err := machine.emitJump(candidatePass); err != nil {
		return err
	}

	if err := machine.bind(candidatePass); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x4c, 0x8b, 0x54, 0x24, 0x60, // r10 = candidate start
		0x4c, 0x03, 0x54, 0x24, 0x78, // r10 += candidate length
		0x49, 0xff, 0xc2, // next candidate starts after '|'
		0x4c, 0x89, 0x54, 0x24, 0x60, // [rsp+96] = next candidate start
		0x48, 0x8b, 0x44, 0x24, 0x38, // rax = candidates length
		0x48, 0xff, 0xc8, // dec rax (final separator offset)
		0x49, 0x39, 0xc2, // cmp r10, rax
	)
	if err := machine.emitConditionalJump(0x83, trueResult); err != nil {
		return err
	}
	if err := machine.emitJump(candidateStart); err != nil {
		return err
	}

	if err := machine.bind(falseResult); err != nil {
		return err
	}
	machine.emitMoveImmediate(0)
	machine.code = append(machine.code, 0x48, 0x81, 0xc4, 0xb0, 0x00, 0x00, 0x00) // add rsp, 176
	if err := machine.emitJump(done); err != nil {
		return err
	}
	if err := machine.bind(trueResult); err != nil {
		return err
	}
	machine.emitMoveImmediate(1)
	machine.code = append(machine.code, 0x48, 0x81, 0xc4, 0xb0, 0x00, 0x00, 0x00) // add rsp, 176
	if err := machine.emitJump(done); err != nil {
		return err
	}
	if err := machine.bind(done); err != nil {
		return err
	}
	return nil
}
