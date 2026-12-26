package kry

// emitJSONObjectGet copies the last value for a decoded key from a root JSON
// object. Keys are compared while decoding their JSON escapes, so escaped
// spellings, surrogate pairs, and duplicate members follow the interpreter's
// object lookup semantics without allocating one String per candidate key.
func (machine *directMachine) emitJSONObjectGet(box func(uint64) error) error {
	rootLeading := machine.newLabel()
	rootLeadingAdvance := machine.newLabel()
	memberLeading := machine.newLabel()
	memberLeadingAdvance := machine.newLabel()
	memberComma := machine.newLabel()
	member := machine.newLabel()
	keyStart := machine.newLabel()
	keyLoop := machine.newLabel()
	keyClose := machine.newLabel()
	keyEscape := machine.newLabel()
	keyUnicode := machine.newLabel()
	keySecondHexDone := machine.newLabel()
	keyHighSurrogate := machine.newLabel()
	keyLowSurrogate := machine.newLabel()
	keyUnicodeReady := machine.newLabel()
	keyUnicodeReplacement := machine.newLabel()
	keyUnicodeReplacementRestore := machine.newLabel()
	keyEncode := machine.newLabel()
	keyEncodeTwo := machine.newLabel()
	keyEncodeThree := machine.newLabel()
	keyEncodeFour := machine.newLabel()
	keyEncoded := machine.newLabel()
	keyDone := machine.newLabel()
	keyQuoteEscape := machine.newLabel()
	keyBackslashEscape := machine.newLabel()
	keySlashEscape := machine.newLabel()
	keyBackspaceEscape := machine.newLabel()
	keyFormfeedEscape := machine.newLabel()
	keyNewlineEscape := machine.newLabel()
	keyReturnEscape := machine.newLabel()
	keyTabEscape := machine.newLabel()
	valueStart := machine.newLabel()
	valueScan := machine.newLabel()
	valueString := machine.newLabel()
	valueEscaped := machine.newLabel()
	valueEscapeStart := machine.newLabel()
	valueQuoteClose := machine.newLabel()
	valueOpenString := machine.newLabel()
	valueOpenNested := machine.newLabel()
	valueCloseNested := machine.newLabel()
	valueRootClose := machine.newLabel()
	valueCloseNestedInner := machine.newLabel()
	valueComma := machine.newLabel()
	valueAdvance := machine.newLabel()
	valueDone := machine.newLabel()
	valueNext := machine.newLabel()
	rootClose := machine.newLabel()
	trimTrailing := machine.newLabel()
	trimTrailingAdvance := machine.newLabel()
	trimDone := machine.newLabel()
	typeError := machine.newLabel()
	missingKey := machine.newLabel()
	done := machine.newLabel()

	// R8=Json, R9=String on entry. Keep the 32-byte PE home area and locals
	// after it. R15 holds the query, R10 the source cursor, and R11 the byte
	// position in the decoded key being compared.
	machine.code = append(machine.code,
		0x48, 0x81, 0xec, 0x80, 0x00, 0x00, 0x00, // sub rsp, 128
		0x4c, 0x89, 0x44, 0x24, 0x20, // [rsp+32] = Json
		0x4c, 0x89, 0x4c, 0x24, 0x30, // [rsp+48] = query String
		0x4d, 0x8b, 0x08, // r9 = Json byte length
		0x4c, 0x89, 0x4c, 0x24, 0x28, // [rsp+40] = Json byte length
		0x4d, 0x8b, 0x09, // r9 = query byte length
		0x4c, 0x89, 0x4c, 0x24, 0x38, // [rsp+56] = query byte length
		0x4c, 0x8b, 0x4c, 0x24, 0x28, // restore r9 = Json byte length
		0x4c, 0x8b, 0x7c, 0x24, 0x30, // r15 = query String
		0xc6, 0x84, 0x24, 0x60, 0x00, 0x00, 0x00, 0x00, // found = 0 at [rsp+96]
		0x45, 0x31, 0xd2, // xor r10d, r10d
	)

	if err := machine.bind(rootLeading); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x4d, 0x39, 0xca, // cmp r10, r9
	)
	if err := machine.emitConditionalJump(0x83, typeError); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x43, 0x0f, 0xb6, 0x44, 0x10, 0x08) // movzx eax, byte [r8+r10+8]
	if err := machine.emitJSONWhitespaceBranch(rootLeadingAdvance); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x3c, '{') // cmp al, '{'
	if err := machine.emitConditionalJump(0x85, typeError); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc2) // inc r10
	if err := machine.emitJump(memberLeading); err != nil {
		return err
	}
	if err := machine.bind(rootLeadingAdvance); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc2) // inc r10
	if err := machine.emitJump(rootLeading); err != nil {
		return err
	}

	if err := machine.bind(memberLeading); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4d, 0x39, 0xca) // cmp r10, r9
	if err := machine.emitConditionalJump(0x83, typeError); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x43, 0x0f, 0xb6, 0x44, 0x10, 0x08) // movzx eax, byte [r8+r10+8]
	if err := machine.emitJSONWhitespaceBranch(memberLeadingAdvance); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x3c, '}') // cmp al, '}'
	if err := machine.emitConditionalJump(0x84, rootClose); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x3c, '"') // cmp al, '"'
	if err := machine.emitConditionalJump(0x84, keyStart); err != nil {
		return err
	}
	if err := machine.emitJump(typeError); err != nil {
		return err
	}
	if err := machine.bind(memberLeadingAdvance); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc2) // inc r10
	if err := machine.emitJump(memberLeading); err != nil {
		return err
	}

	if err := machine.bind(keyStart); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x49, 0xff, 0xc2, // inc r10 (past opening quote)
		0x45, 0x31, 0xdb, // xor r11d, r11d (query byte offset)
		0xc6, 0x84, 0x24, 0x68, 0x00, 0x00, 0x00, 0x01, // equal = 1 at [rsp+104]
	)
	if err := machine.emitJump(keyLoop); err != nil {
		return err
	}

	// Compare one UTF-8 byte in DL with query[R11], setting the sticky equal
	// flag to false on any mismatch or if the query has already ended.
	emitCompareByte := func() error {
		queryTooShort := machine.newLabel()
		byteDone := machine.newLabel()
		machine.code = append(machine.code, 0x4c, 0x3b, 0x5c, 0x24, 0x38) // cmp r11, [rsp+56]
		if err := machine.emitConditionalJump(0x83, queryTooShort); err != nil {
			return err
		}
		machine.code = append(machine.code,
			0x43, 0x0f, 0xb6, 0x44, 0x1f, 0x08, // movzx eax, byte [r15+r11+8]
			0x38, 0xd0, // cmp al, dl
		)
		if err := machine.emitConditionalJump(0x84, byteDone); err != nil {
			return err
		}
		machine.code = append(machine.code, 0xc6, 0x84, 0x24, 0x68, 0x00, 0x00, 0x00, 0x00) // equal = 0
		if err := machine.emitJump(byteDone); err != nil {
			return err
		}
		if err := machine.bind(queryTooShort); err != nil {
			return err
		}
		machine.code = append(machine.code, 0xc6, 0x84, 0x24, 0x68, 0x00, 0x00, 0x00, 0x00) // equal = 0
		if err := machine.bind(byteDone); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x49, 0xff, 0xc3) // inc r11
		return nil
	}

	if err := machine.bind(keyLoop); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4d, 0x39, 0xca) // cmp r10, r9
	if err := machine.emitConditionalJump(0x83, typeError); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x43, 0x0f, 0xb6, 0x44, 0x10, 0x08) // movzx eax, byte [r8+r10+8]
	machine.code = append(machine.code, 0x3c, '"')                          // cmp al, '"'
	if err := machine.emitConditionalJump(0x84, keyClose); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x3c, '\\') // cmp al, '\\'
	if err := machine.emitConditionalJump(0x84, keyEscape); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x88, 0xc2, // mov dl, al
	)
	if err := emitCompareByte(); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc2) // inc r10
	if err := machine.emitJump(keyLoop); err != nil {
		return err
	}

	if err := machine.bind(keyEscape); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x49, 0xff, 0xc2, // inc r10 (past backslash)
		0x4d, 0x39, 0xca, // cmp r10, r9
	)
	if err := machine.emitConditionalJump(0x83, typeError); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x43, 0x0f, 0xb6, 0x44, 0x10, 0x08) // movzx eax, byte [r8+r10+8]
	for _, escaped := range []struct {
		from  byte
		label int
	}{{'"', keyQuoteEscape}, {'\\', keyBackslashEscape}, {'/', keySlashEscape}, {'b', keyBackspaceEscape}, {'f', keyFormfeedEscape}, {'n', keyNewlineEscape}, {'r', keyReturnEscape}, {'t', keyTabEscape}, {'u', keyUnicode}} {
		machine.code = append(machine.code, 0x3c, escaped.from) // cmp al, escape selector
		if err := machine.emitConditionalJump(0x84, escaped.label); err != nil {
			return err
		}
	}
	if err := machine.emitJump(typeError); err != nil {
		return err
	}
	for _, escaped := range []struct {
		label int
		value byte
	}{{keyQuoteEscape, '"'}, {keyBackslashEscape, '\\'}, {keySlashEscape, '/'}, {keyBackspaceEscape, 0x08}, {keyFormfeedEscape, 0x0c}, {keyNewlineEscape, 0x0a}, {keyReturnEscape, 0x0d}, {keyTabEscape, 0x09}} {
		if err := machine.bind(escaped.label); err != nil {
			return err
		}
		machine.code = append(machine.code, 0xb2, escaped.value) // mov dl, decoded byte
		if err := emitCompareByte(); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x49, 0xff, 0xc2) // inc r10
		if err := machine.emitJump(keyLoop); err != nil {
			return err
		}
	}

	if err := machine.bind(keyUnicode); err != nil {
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
	machine.code = append(machine.code, 0x41, 0xbd, 0x04, 0x00, 0x00, 0x00) // mov r13d, 4
	if err := machine.emitJSONHex4(keyUnicodeReady, typeError); err != nil {
		return err
	}
	if err := machine.bind(keyUnicodeReady); err != nil {
		return err
	}
	// Replace lone surrogates with U+FFFD and combine a valid adjacent pair.
	machine.code = append(machine.code, 0x41, 0x81, 0xfc, 0x00, 0xd8, 0x00, 0x00) // cmp r12d, 0xd800
	if err := machine.emitConditionalJump(0x82, keyEncode); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x41, 0x81, 0xfc, 0xff, 0xdb, 0x00, 0x00) // cmp r12d, 0xdbff
	if err := machine.emitConditionalJump(0x86, keyHighSurrogate); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x41, 0x81, 0xfc, 0xff, 0xdf, 0x00, 0x00) // cmp r12d, 0xdfff
	if err := machine.emitConditionalJump(0x86, keyLowSurrogate); err != nil {
		return err
	}
	if err := machine.emitJump(keyEncode); err != nil {
		return err
	}
	if err := machine.bind(keyLowSurrogate); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x41, 0xbc, 0xfd, 0xff, 0x00, 0x00) // mov r12d, 0xfffd
	if err := machine.emitJump(keyEncode); err != nil {
		return err
	}
	if err := machine.bind(keyHighSurrogate); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x4c, 0x89, 0x54, 0x24, 0x70, // save after-first-escape cursor [rsp+112]
		0x45, 0x89, 0xe6, // r14d = first high surrogate
		0x4c, 0x89, 0xd0, // rax = r10
		0x48, 0x83, 0xc0, 0x06, // add rax, 6
		0x4c, 0x39, 0xc8, // cmp rax, r9
	)
	if err := machine.emitConditionalJump(0x87, keyUnicodeReplacement); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x43, 0x0f, 0xb6, 0x44, 0x10, 0x08) // movzx eax, byte [r8+r10+8]
	machine.code = append(machine.code, 0x3c, '\\')                         // cmp al, '\\'
	if err := machine.emitConditionalJump(0x85, keyUnicodeReplacement); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x49, 0xff, 0xc2, // inc r10
		0x43, 0x0f, 0xb6, 0x44, 0x10, 0x08, // movzx eax, byte [r8+r10+8]
		0x3c, 'u', // cmp al, 'u'
	)
	if err := machine.emitConditionalJump(0x85, keyUnicodeReplacementRestore); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x49, 0xff, 0xc2, // inc r10 (low surrogate's first hex digit)
		0x4c, 0x89, 0xd0, // mov rax, r10
		0x48, 0x83, 0xc0, 0x04, // add rax, 4
		0x4c, 0x39, 0xc8, // cmp rax, r9
	)
	if err := machine.emitConditionalJump(0x87, keyUnicodeReplacementRestore); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x41, 0xbd, 0x04, 0x00, 0x00, 0x00) // mov r13d, 4
	if err := machine.emitJSONHex4(keySecondHexDone, typeError); err != nil {
		return err
	}
	if err := machine.bind(keySecondHexDone); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x41, 0x81, 0xfc, 0x00, 0xdc, 0x00, 0x00) // cmp r12d, 0xdc00
	if err := machine.emitConditionalJump(0x82, keyUnicodeReplacementRestore); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x41, 0x81, 0xfc, 0xff, 0xdf, 0x00, 0x00) // cmp r12d, 0xdfff
	if err := machine.emitConditionalJump(0x87, keyUnicodeReplacementRestore); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x41, 0x81, 0xec, 0x00, 0xdc, 0x00, 0x00, // sub r12d, 0xdc00
		0x41, 0x81, 0xee, 0x00, 0xd8, 0x00, 0x00, // sub r14d, 0xd800
		0x41, 0xc1, 0xe6, 0x0a, // shl r14d, 10
		0x45, 0x01, 0xf4, // add r12d, r14d
		0x41, 0x81, 0xc4, 0x00, 0x00, 0x01, 0x00, // add r12d, 0x10000
	)
	if err := machine.emitJump(keyEncode); err != nil {
		return err
	}
	if err := machine.bind(keyUnicodeReplacementRestore); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x4c, 0x8b, 0x54, 0x24, 0x70, // restore after-first-escape cursor
		0x41, 0xbc, 0xfd, 0xff, 0x00, 0x00, // mov r12d, 0xfffd
	)
	if err := machine.emitJump(keyEncode); err != nil {
		return err
	}
	if err := machine.bind(keyUnicodeReplacement); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x41, 0xbc, 0xfd, 0xff, 0x00, 0x00) // mov r12d, 0xfffd
	if err := machine.emitJump(keyEncode); err != nil {
		return err
	}
	if err := machine.bind(keyEncode); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x41, 0x81, 0xfc, 0x80, 0x00, 0x00, 0x00) // cmp r12d, 0x80
	if err := machine.emitConditionalJump(0x83, keyEncodeTwo); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x44, 0x89, 0xe2) // mov edx, r12d
	if err := emitCompareByte(); err != nil {
		return err
	}
	if err := machine.emitJump(keyEncoded); err != nil {
		return err
	}
	if err := machine.bind(keyEncodeTwo); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x41, 0x81, 0xfc, 0x00, 0x08, 0x00, 0x00) // cmp r12d, 0x800
	if err := machine.emitConditionalJump(0x83, keyEncodeThree); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x44, 0x89, 0xe2, 0xc1, 0xea, 0x06, 0x80, 0xca, 0xc0) // first UTF-8 byte
	if err := emitCompareByte(); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x44, 0x89, 0xe2, 0x80, 0xe2, 0x3f, 0x80, 0xca, 0x80) // second UTF-8 byte
	if err := emitCompareByte(); err != nil {
		return err
	}
	if err := machine.emitJump(keyEncoded); err != nil {
		return err
	}
	if err := machine.bind(keyEncodeThree); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x41, 0x81, 0xfc, 0x00, 0x00, 0x01, 0x00) // cmp r12d, 0x10000
	if err := machine.emitConditionalJump(0x83, keyEncodeFour); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x44, 0x89, 0xe2, 0xc1, 0xea, 0x0c, 0x80, 0xca, 0xe0) // first UTF-8 byte
	if err := emitCompareByte(); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x44, 0x89, 0xe2, 0xc1, 0xea, 0x06, 0x80, 0xe2, 0x3f, 0x80, 0xca, 0x80) // second UTF-8 byte
	if err := emitCompareByte(); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x44, 0x89, 0xe2, 0x80, 0xe2, 0x3f, 0x80, 0xca, 0x80) // third UTF-8 byte
	if err := emitCompareByte(); err != nil {
		return err
	}
	if err := machine.emitJump(keyEncoded); err != nil {
		return err
	}
	if err := machine.bind(keyEncodeFour); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x44, 0x89, 0xe2, 0xc1, 0xea, 0x12, 0x80, 0xca, 0xf0) // first UTF-8 byte
	if err := emitCompareByte(); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x44, 0x89, 0xe2, 0xc1, 0xea, 0x0c, 0x80, 0xe2, 0x3f, 0x80, 0xca, 0x80) // second UTF-8 byte
	if err := emitCompareByte(); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x44, 0x89, 0xe2, 0xc1, 0xea, 0x06, 0x80, 0xe2, 0x3f, 0x80, 0xca, 0x80) // third UTF-8 byte
	if err := emitCompareByte(); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x44, 0x89, 0xe2, 0x80, 0xe2, 0x3f, 0x80, 0xca, 0x80) // fourth UTF-8 byte
	if err := emitCompareByte(); err != nil {
		return err
	}
	if err := machine.bind(keyEncoded); err != nil {
		return err
	}
	if err := machine.emitJump(keyLoop); err != nil {
		return err
	}

	if err := machine.bind(keyClose); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x49, 0xff, 0xc2, // inc r10 (past closing quote)
		0x4c, 0x3b, 0x5c, 0x24, 0x38, // cmp r11, [rsp+56]
	)
	if err := machine.emitConditionalJump(0x84, keyDone); err != nil {
		return err
	}
	machine.code = append(machine.code, 0xc6, 0x84, 0x24, 0x68, 0x00, 0x00, 0x00, 0x00) // equal = 0
	if err := machine.bind(keyDone); err != nil {
		return err
	}
	if err := machine.emitJump(member); err != nil {
		return err
	}

	if err := machine.bind(member); err != nil {
		return err
	}
	// Whitespace after a key is allowed before the colon.
	keyColon := machine.newLabel()
	keyColonAdvance := machine.newLabel()
	if err := machine.bind(keyColon); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4d, 0x39, 0xca) // cmp r10, r9
	if err := machine.emitConditionalJump(0x83, typeError); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x43, 0x0f, 0xb6, 0x44, 0x10, 0x08) // movzx eax, byte [r8+r10+8]
	if err := machine.emitJSONWhitespaceBranch(keyColonAdvance); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x3c, ':') // cmp al, ':'
	if err := machine.emitConditionalJump(0x85, typeError); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc2) // inc r10
	if err := machine.emitJump(valueStart); err != nil {
		return err
	}
	if err := machine.bind(keyColonAdvance); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc2) // inc r10
	if err := machine.emitJump(keyColon); err != nil {
		return err
	}

	if err := machine.bind(valueStart); err != nil {
		return err
	}
	// Skip whitespace after ':' and remember the first byte of the value.
	valueLeading := machine.newLabel()
	valueLeadingAdvance := machine.newLabel()
	if err := machine.bind(valueLeading); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4d, 0x39, 0xca) // cmp r10, r9
	if err := machine.emitConditionalJump(0x83, typeError); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x43, 0x0f, 0xb6, 0x44, 0x10, 0x08) // movzx eax, byte [r8+r10+8]
	if err := machine.emitJSONWhitespaceBranch(valueLeadingAdvance); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x4c, 0x89, 0x54, 0x24, 0x48, // [rsp+72] = value start
		0x45, 0x31, 0xe4, // xor r12d, r12d (nested depth)
		0x45, 0x31, 0xed, // xor r13d, r13d (in string)
		0x45, 0x31, 0xf6, // xor r14d, r14d (escape)
	)
	if err := machine.emitJump(valueScan); err != nil {
		return err
	}
	if err := machine.bind(valueLeadingAdvance); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc2) // inc r10
	if err := machine.emitJump(valueLeading); err != nil {
		return err
	}

	if err := machine.bind(valueScan); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4d, 0x39, 0xca) // cmp r10, r9
	if err := machine.emitConditionalJump(0x83, typeError); err != nil {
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
	if err := machine.emitConditionalJump(0x84, typeError); err != nil {
		return err
	}
	if err := machine.emitJump(valueRootClose); err != nil {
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
	if err := machine.bind(valueRootClose); err != nil {
		return err
	}
	if err := machine.emitJump(valueDone); err != nil {
		return err
	}
	if err := machine.bind(valueAdvance); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc2) // inc r10
	if err := machine.emitJump(valueScan); err != nil {
		return err
	}

	if err := machine.bind(valueDone); err != nil {
		return err
	}
	// R10 points at the comma or closing brace. Keep the last duplicate match.
	machine.code = append(machine.code,
		0x80, 0xbc, 0x24, 0x68, 0x00, 0x00, 0x00, 0x00, // cmp byte [rsp+104], 0
	)
	if err := machine.emitConditionalJump(0x84, valueNext); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x48, 0x8b, 0x44, 0x24, 0x48, // rax = [rsp+72] value start
		0x48, 0x89, 0x44, 0x24, 0x50, // [rsp+80] = last start
		0x4c, 0x89, 0x54, 0x24, 0x58, // [rsp+88] = last end
		0xc6, 0x84, 0x24, 0x60, 0x00, 0x00, 0x00, 0x01, // found = 1
	)
	if err := machine.bind(valueNext); err != nil {
		return err
	}
	// At a comma, start another member. At the root brace, finish the search.
	machine.code = append(machine.code, 0x43, 0x0f, 0xb6, 0x44, 0x10, 0x08) // reload delimiter byte
	machine.code = append(machine.code, 0x3c, ',')                          // cmp al, ','
	if err := machine.emitConditionalJump(0x84, memberComma); err != nil {
		return err
	}
	if err := machine.emitJump(rootClose); err != nil {
		return err
	}
	if err := machine.bind(memberComma); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc2) // inc r10
	if err := machine.emitJump(memberLeading); err != nil {
		return err
	}

	if err := machine.bind(rootClose); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x80, 0xbc, 0x24, 0x60, 0x00, 0x00, 0x00, 0x00, // cmp byte [rsp+96], 0
	)
	if err := machine.emitConditionalJump(0x84, missingKey); err != nil {
		return err
	}
	// Trim whitespace before the member delimiter and copy only the selected
	// JSON value span into an owned native Json slice.
	machine.code = append(machine.code, 0x4c, 0x8b, 0x54, 0x24, 0x58) // r10 = last end
	if err := machine.bind(trimTrailing); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x4c, 0x3b, 0x54, 0x24, 0x50, // cmp r10, [rsp+80]
	)
	if err := machine.emitConditionalJump(0x86, trimDone); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x43, 0x0f, 0xb6, 0x44, 0x10, 0x08, // movzx eax, byte [r8+r10+8]
	)
	if err := machine.emitJSONWhitespaceBranch(trimTrailingAdvance); err != nil {
		return err
	}
	if err := machine.emitJump(trimDone); err != nil {
		return err
	}
	if err := machine.bind(trimTrailingAdvance); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xca) // dec r10
	if err := machine.emitJump(trimTrailing); err != nil {
		return err
	}
	if err := machine.bind(trimDone); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x48, 0x8b, 0x44, 0x24, 0x50, // rax = last start
		0x4c, 0x89, 0xd6, // rsi = trimmed end
		0x48, 0x2b, 0x74, 0x24, 0x50, // rsi -= last start
		0x4c, 0x8b, 0x44, 0x24, 0x20, // r8 = Json
		0x4a, 0x8d, 0x7c, 0x00, 0x08, // rdi = Json bytes + start
	)
	machine.stringAllocUsed = true
	if err := machine.emitLabelCall(machine.stringAllocLabel); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x81, 0xc4, 0x80, 0x00, 0x00, 0x00) // add rsp, 128
	if err := box(0); err != nil {
		return err
	}
	if err := machine.emitJump(done); err != nil {
		return err
	}

	if err := machine.bind(missingKey); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x81, 0xc4, 0x80, 0x00, 0x00, 0x00) // add rsp, 128
	machine.emitStringAddress("JSON object key not found")
	if err := box(1); err != nil {
		return err
	}
	if err := machine.emitJump(done); err != nil {
		return err
	}
	if err := machine.bind(typeError); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x81, 0xc4, 0x80, 0x00, 0x00, 0x00) // add rsp, 128
	machine.emitStringAddress("JSON value is not an object")
	if err := box(1); err != nil {
		return err
	}
	if err := machine.emitJump(done); err != nil {
		return err
	}
	if err := machine.bind(done); err != nil {
		return err
	}
	return nil
}
