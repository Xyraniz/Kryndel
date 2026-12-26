package kry

// emitJSONKind classifies a validated Json slice stored as {length, bytes}.
func (machine *directMachine) emitJSONKind() error {
	leading := machine.newLabel()
	leadingAdvance := machine.newLabel()
	dispatch := machine.newLabel()
	object := machine.newLabel()
	array := machine.newLabel()
	stringValue := machine.newLabel()
	boolean := machine.newLabel()
	nullValue := machine.newLabel()
	number := machine.newLabel()
	invalid := machine.newLabel()
	done := machine.newLabel()

	// Keep the Json slice in R8, its length in R9, and the current byte
	// offset in R10. The String result is returned in RAX.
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
	machine.code = append(machine.code,
		0x43, 0x0f, 0xb6, 0x44, 0x10, 0x08, // movzx eax, byte [r8+r10+8]
	)
	for _, whitespace := range []byte{0x20, 0x09, 0x0a, 0x0d} {
		machine.code = append(machine.code, 0x3c, whitespace) // cmp al, whitespace
		if err := machine.emitConditionalJump(0x84, leadingAdvance); err != nil {
			return err
		}
	}
	if err := machine.emitJump(dispatch); err != nil {
		return err
	}
	if err := machine.bind(leadingAdvance); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc2) // inc r10
	if err := machine.emitJump(leading); err != nil {
		return err
	}
	if err := machine.bind(dispatch); err != nil {
		return err
	}
	for _, candidate := range []struct {
		value byte
		label int
	}{
		{value: '{', label: object},
		{value: '[', label: array},
		{value: '"', label: stringValue},
		{value: 't', label: boolean},
		{value: 'f', label: boolean},
		{value: 'n', label: nullValue},
		{value: '-', label: number},
	} {
		machine.code = append(machine.code, 0x3c, candidate.value) // cmp al, candidate
		if err := machine.emitConditionalJump(0x84, candidate.label); err != nil {
			return err
		}
	}
	machine.code = append(machine.code, 0x3c, '0') // cmp al, '0'
	if err := machine.emitConditionalJump(0x82, invalid); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x3c, '9') // cmp al, '9'
	if err := machine.emitConditionalJump(0x87, invalid); err != nil {
		return err
	}
	if err := machine.emitJump(number); err != nil {
		return err
	}

	for _, result := range []struct {
		label int
		text  string
	}{
		{label: object, text: "object"},
		{label: array, text: "array"},
		{label: stringValue, text: "string"},
		{label: boolean, text: "bool"},
		{label: nullValue, text: "null"},
		{label: number, text: "number"},
		{label: invalid, text: "invalid"},
	} {
		if err := machine.bind(result.label); err != nil {
			return err
		}
		machine.emitStringAddress(result.text)
		if err := machine.emitJump(done); err != nil {
			return err
		}
	}
	return machine.bind(done)
}
