package kry

// emitJSONDecodedKeyCompare compares one JSON object key (R10 at its opening
// quote) with the byte span addressed by RDI. The target byte length and a
// sticky equality flag live at the supplied stack offsets. It leaves R10 just
// past the closing quote and returns the equality flag in RAX.
func (machine *directMachine) emitJSONDecodedKeyCompare(targetLenOffset, equalOffset byte, malformed int) error {
	keyLoop := machine.newLabel()
	keyClose := machine.newLabel()
	keyEscape := machine.newLabel()
	keyUnicode := machine.newLabel()
	keyUnicodeReady := machine.newLabel()
	keyHighSurrogate := machine.newLabel()
	keyLowSurrogate := machine.newLabel()
	keyUnicodeReplacement := machine.newLabel()
	keyUnicodeReplacementRestore := machine.newLabel()
	keySecondHexDone := machine.newLabel()
	keyEncode := machine.newLabel()
	keyEncodeTwo := machine.newLabel()
	keyEncodeThree := machine.newLabel()
	keyEncodeFour := machine.newLabel()
	keyEncoded := machine.newLabel()
	keyQuoteEscape := machine.newLabel()
	keyBackslashEscape := machine.newLabel()
	keySlashEscape := machine.newLabel()
	keyBackspaceEscape := machine.newLabel()
	keyFormfeedEscape := machine.newLabel()
	keyNewlineEscape := machine.newLabel()
	keyReturnEscape := machine.newLabel()
	keyTabEscape := machine.newLabel()
	done := machine.newLabel()

	// The caller has already checked for the opening quote. RDI stays pointed
	// at the candidate field token while the JSON cursor and Unicode decoder
	// use R10 and R12-R14.
	machine.code = append(machine.code,
		0x45, 0x31, 0xdb, // xor r11d, r11d (target byte offset)
		0xc6, 0x84, 0x24, equalOffset, 0x00, 0x00, 0x00, 0x01, // equal = 1
		0x49, 0xff, 0xc2, // inc r10 (past opening quote)
	)
	if err := machine.emitJump(keyLoop); err != nil {
		return err
	}

	// Compare one UTF-8 byte from DL with target[R11]. Keep parsing after a
	// mismatch so R10 still points just past the complete JSON key.
	emitCompareByte := func() error {
		tooLong := machine.newLabel()
		byteDone := machine.newLabel()
		machine.code = append(machine.code, 0x4c, 0x3b, 0x5c, 0x24, targetLenOffset) // cmp r11, [rsp+targetLen]
		if err := machine.emitConditionalJump(0x83, tooLong); err != nil {
			return err
		}
		machine.code = append(machine.code,
			0x42, 0x0f, 0xb6, 0x04, 0x1f, // movzx eax, byte [rdi+r11]
			0x38, 0xd0, // cmp al, dl
		)
		if err := machine.emitConditionalJump(0x84, byteDone); err != nil {
			return err
		}
		machine.code = append(machine.code, 0xc6, 0x84, 0x24, equalOffset, 0x00, 0x00, 0x00, 0x00) // equal = 0
		if err := machine.emitJump(byteDone); err != nil {
			return err
		}
		if err := machine.bind(tooLong); err != nil {
			return err
		}
		machine.code = append(machine.code, 0xc6, 0x84, 0x24, equalOffset, 0x00, 0x00, 0x00, 0x00) // equal = 0
		if err := machine.bind(byteDone); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x49, 0xff, 0xc3) // inc r11
		return nil
	}

	if err := machine.bind(keyLoop); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x4d, 0x39, 0xca, // cmp r10, r9
	)
	if err := machine.emitConditionalJump(0x83, malformed); err != nil {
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
	machine.code = append(machine.code, 0x88, 0xc2) // mov dl, al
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
	if err := machine.emitConditionalJump(0x83, malformed); err != nil {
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
	if err := machine.emitJump(malformed); err != nil {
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
	if err := machine.emitConditionalJump(0x87, malformed); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x41, 0xbd, 0x04, 0x00, 0x00, 0x00) // mov r13d, 4
	if err := machine.emitJSONHex4(keyUnicodeReady, malformed); err != nil {
		return err
	}
	if err := machine.bind(keyUnicodeReady); err != nil {
		return err
	}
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
		0x4c, 0x89, 0x54, 0x24, 0x70, // save cursor after first escape [rsp+112]
		0x45, 0x89, 0xe6, // r14d = high surrogate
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
	if err := machine.emitJSONHex4(keySecondHexDone, malformed); err != nil {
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
		0x4c, 0x8b, 0x54, 0x24, 0x70, // restore cursor after first escape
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
		0x4c, 0x3b, 0x5c, 0x24, targetLenOffset, // cmp r11, [rsp+targetLen]
	)
	if err := machine.emitConditionalJump(0x84, done); err != nil {
		return err
	}
	machine.code = append(machine.code, 0xc6, 0x84, 0x24, equalOffset, 0x00, 0x00, 0x00, 0x00) // equal = 0
	if err := machine.bind(done); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x0f, 0xb6, 0x44, 0x24, equalOffset) // movzx eax, equal
	return nil
}

// emitJSONObjectKeysAllowed returns whether every decoded key in a root JSON
// object is present as a token in a validated |token| fieldset. It uses a
// fixed-size stack frame and never materializes decoded key strings.
func (machine *directMachine) emitJSONObjectKeysAllowed() error {
	rootLeading := machine.newLabel()
	rootLeadingAdvance := machine.newLabel()
	emptyAllowedObject := machine.newLabel()
	memberLeading := machine.newLabel()
	memberLeadingAdvance := machine.newLabel()
	memberComma := machine.newLabel()
	keyStart := machine.newLabel()
	candidateStart := machine.newLabel()
	candidateScan := machine.newLabel()
	candidateReady := machine.newLabel()
	candidateMismatch := machine.newLabel()
	keyAllowed := machine.newLabel()
	keyColon := machine.newLabel()
	keyColonAdvance := machine.newLabel()
	valueLeading := machine.newLabel()
	valueLeadingAdvance := machine.newLabel()
	valueScan := machine.newLabel()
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
	falseResult := machine.newLabel()
	trueResult := machine.newLabel()
	done := machine.newLabel()

	// R8=Json and R9=fieldset String. Locals are laid out after the PE home
	// area: Json ptr/len +32/+40; field ptr/len +48/+56; key start +64; token
	// start/end/len +72/+80/+88; key end +96; compare flag +104; saved Unicode
	// cursor +112; final field separator offset +120.
	machine.code = append(machine.code,
		0x48, 0x81, 0xec, 0x80, 0x00, 0x00, 0x00, // sub rsp, 128
		0x4c, 0x89, 0x44, 0x24, 0x20, // [rsp+32] = Json
		0x4c, 0x89, 0x4c, 0x24, 0x30, // [rsp+48] = fieldset
		0x4d, 0x8b, 0x08, // r9 = Json byte length
		0x4c, 0x89, 0x4c, 0x24, 0x28, // [rsp+40] = Json byte length
		0x49, 0x8b, 0x09, // r9 = fieldset byte length
		0x4c, 0x89, 0x4c, 0x24, 0x38, // [rsp+56] = fieldset byte length
		0x4c, 0x8b, 0x4c, 0x24, 0x28, // restore r9 = Json byte length
		0x4c, 0x8b, 0x7c, 0x24, 0x30, // r15 = fieldset
		0x45, 0x31, 0xd2, // xor r10d, r10d
	)

	// An empty fieldset is valid and permits only an empty object.
	machine.code = append(machine.code, 0x48, 0x83, 0x7c, 0x24, 0x38, 0x00) // cmp qword [rsp+56], 0
	if err := machine.emitConditionalJump(0x84, rootLeading); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x83, 0x7c, 0x24, 0x38, 0x03) // cmp qword [rsp+56], 3
	if err := machine.emitConditionalJump(0x82, falseResult); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x43, 0x0f, 0xb6, 0x47, 0x08, // movzx eax, byte [r15+8]
		0x3c, '|', // cmp al, '|'
	)
	if err := machine.emitConditionalJump(0x85, falseResult); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x4c, 0x8b, 0x54, 0x24, 0x38, // r10 = fieldset length
		0x49, 0xff, 0xca, // dec r10 (last byte)
		0x4c, 0x89, 0x54, 0x24, 0x78, // [rsp+120] = final separator offset
		0x43, 0x0f, 0xb6, 0x44, 0x17, 0x08, // movzx eax, byte [r15+r10+8]
		0x3c, '|', // cmp al, '|'
	)
	if err := machine.emitConditionalJump(0x85, falseResult); err != nil {
		return err
	}
	// Reject adjacent separators (empty tokens) while allowing duplicate
	// nonempty tokens.
	fieldsValidate := machine.newLabel()
	fieldsValidateAdvance := machine.newLabel()
	fieldsValidateCheckPrevious := machine.newLabel()
	fieldsValid := machine.newLabel()
	machine.code = append(machine.code, 0x49, 0xc7, 0xc2, 0x01, 0x00, 0x00, 0x00) // r10 = 1
	if err := machine.emitJump(fieldsValidate); err != nil {
		return err
	}
	if err := machine.bind(fieldsValidate); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x3b, 0x54, 0x24, 0x38) // cmp r10, [rsp+56]
	if err := machine.emitConditionalJump(0x83, fieldsValid); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x43, 0x0f, 0xb6, 0x44, 0x17, 0x08) // movzx eax, byte [r15+r10+8]
	machine.code = append(machine.code, 0x3c, '|')                          // cmp al, '|'
	if err := machine.emitConditionalJump(0x84, fieldsValidateCheckPrevious); err != nil {
		return err
	}
	if err := machine.emitJump(fieldsValidateAdvance); err != nil {
		return err
	}
	if err := machine.bind(fieldsValidateCheckPrevious); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x43, 0x0f, 0xb6, 0x44, 0x17, 0x07, // movzx eax, byte [r15+r10+7]
		0x3c, '|', // cmp al, '|'
	)
	if err := machine.emitConditionalJump(0x84, falseResult); err != nil {
		return err
	}
	if err := machine.bind(fieldsValidateAdvance); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc2) // inc r10
	if err := machine.emitJump(fieldsValidate); err != nil {
		return err
	}
	if err := machine.bind(fieldsValid); err != nil {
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
	if err := machine.emitConditionalJump(0x85, falseResult); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc2) // inc r10
	// Select the empty-fieldset path using the saved fieldset length.
	machine.code = append(machine.code, 0x48, 0x83, 0x7c, 0x24, 0x38, 0x00) // cmp qword [rsp+56], 0
	if err := machine.emitConditionalJump(0x84, emptyAllowedObject); err != nil {
		return err
	}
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

	if err := machine.bind(emptyAllowedObject); err != nil {
		return err
	}
	// With an empty set only the root's immediate closing brace is accepted.
	// Whitespace between the braces is allowed.
	emptyScan := machine.newLabel()
	emptyScanAdvance := machine.newLabel()
	if err := machine.bind(emptyScan); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4d, 0x39, 0xca) // cmp r10, r9
	if err := machine.emitConditionalJump(0x83, falseResult); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x43, 0x0f, 0xb6, 0x44, 0x10, 0x08) // movzx eax, byte [r8+r10+8]
	if err := machine.emitJSONWhitespaceBranch(emptyScanAdvance); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x3c, '}') // cmp al, '}'
	if err := machine.emitConditionalJump(0x84, trueResult); err != nil {
		return err
	}
	if err := machine.emitJump(falseResult); err != nil {
		return err
	}
	if err := machine.bind(emptyScanAdvance); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc2) // inc r10
	if err := machine.emitJump(emptyScan); err != nil {
		return err
	}

	if err := machine.bind(memberLeading); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4d, 0x39, 0xca) // cmp r10, r9
	if err := machine.emitConditionalJump(0x83, falseResult); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x43, 0x0f, 0xb6, 0x44, 0x10, 0x08) // movzx eax, byte [r8+r10+8]
	if err := machine.emitJSONWhitespaceBranch(memberLeadingAdvance); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x3c, '}') // cmp al, '}'
	if err := machine.emitConditionalJump(0x84, trueResult); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x3c, '"') // cmp al, '"'
	if err := machine.emitConditionalJump(0x84, keyStart); err != nil {
		return err
	}
	if err := machine.emitJump(falseResult); err != nil {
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
		0x4c, 0x89, 0x54, 0x24, 0x40, // [rsp+64] = JSON key start
		0x48, 0xc7, 0x44, 0x24, 0x48, 0x01, 0x00, 0x00, 0x00, // [rsp+72] = first token offset
	)
	if err := machine.emitJump(candidateStart); err != nil {
		return err
	}
	if err := machine.bind(candidateStart); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x4c, 0x8b, 0x54, 0x24, 0x48, // r10 = token start
		0x4c, 0x3b, 0x54, 0x24, 0x78, // cmp r10, final separator offset
	)
	if err := machine.emitConditionalJump(0x83, falseResult); err != nil {
		return err
	}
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
		0x4c, 0x89, 0x54, 0x24, 0x50, // [rsp+80] = token end
		0x48, 0x89, 0xd0, // rax = token end
		0x48, 0x2b, 0x44, 0x24, 0x48, // rax -= token start
		0x48, 0x89, 0x44, 0x24, 0x58, // [rsp+88] = token len
		0x4c, 0x8b, 0x54, 0x24, 0x48, // r10 = token start
		0x4b, 0x8d, 0x7c, 0x17, 0x08, // rdi = field token bytes
		0x4c, 0x8b, 0x54, 0x24, 0x40, // r10 = JSON key start
	)
	if err := machine.emitJSONDecodedKeyCompare(0x58, 0x68, falseResult); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x85, 0xc0) // test rax, rax
	if err := machine.emitConditionalJump(0x85, keyAllowed); err != nil {
		return err
	}
	if err := machine.emitJump(candidateMismatch); err != nil {
		return err
	}
	if err := machine.bind(candidateMismatch); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x4c, 0x8b, 0x54, 0x24, 0x50, // r10 = token end
		0x49, 0xff, 0xc2, // next token begins after '|'
		0x4c, 0x89, 0x54, 0x24, 0x48, // [rsp+72] = next token start
		0x4c, 0x3b, 0x54, 0x24, 0x78, // cmp r10, final separator offset
	)
	if err := machine.emitConditionalJump(0x83, falseResult); err != nil {
		return err
	}
	if err := machine.emitJump(candidateStart); err != nil {
		return err
	}

	if err := machine.bind(keyAllowed); err != nil {
		return err
	}
	// R10 was left after the key's closing quote by the comparator.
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
	machine.code = append(machine.code,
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
	if err := machine.emitJump(valueScan); err != nil {
		return err
	}
	if err := machine.bind(valueDone); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x43, 0x0f, 0xb6, 0x44, 0x10, 0x08) // reload delimiter byte
	machine.code = append(machine.code, 0x3c, ',')                          // cmp al, ','
	if err := machine.emitConditionalJump(0x84, memberComma); err != nil {
		return err
	}
	if err := machine.emitJump(trueResult); err != nil {
		return err
	}
	if err := machine.bind(memberComma); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc2) // inc r10
	if err := machine.emitJump(memberLeading); err != nil {
		return err
	}

	if err := machine.bind(falseResult); err != nil {
		return err
	}
	machine.emitMoveImmediate(0)
	machine.code = append(machine.code, 0x48, 0x81, 0xc4, 0x80, 0x00, 0x00, 0x00) // add rsp, 128
	if err := machine.emitJump(done); err != nil {
		return err
	}
	if err := machine.bind(trueResult); err != nil {
		return err
	}
	machine.emitMoveImmediate(1)
	machine.code = append(machine.code, 0x48, 0x81, 0xc4, 0x80, 0x00, 0x00, 0x00) // add rsp, 128
	if err := machine.emitJump(done); err != nil {
		return err
	}
	if err := machine.bind(done); err != nil {
		return err
	}
	return nil
}
