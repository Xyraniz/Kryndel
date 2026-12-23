package kry

// Validate Array[Int] as octets, preserving the array pointer in RAX.
func (machine *directMachine) emitValidateByteArray(failure int) error {
	loop, done := machine.newLabel(), machine.newLabel()
	machine.code = append(machine.code, 0x4c, 0x8d, 0x40, 0x08, 0x4c, 0x8b, 0x08, 0x31, 0xc9)
	if err := machine.bind(loop); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x39, 0xc9)
	if err := machine.emitConditionalJump(0x83, done); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0x8b, 0x14, 0xc8, 0x48, 0x81, 0xfa, 0xff, 0, 0, 0)
	if err := machine.emitConditionalJump(0x87, failure); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0xff, 0xc1)
	if err := machine.emitJump(loop); err != nil {
		return err
	}
	return machine.bind(done)
}

// Validate the packed byte sequence at RAX as UTF-8, preserving RAX.
func (machine *directMachine) emitValidateUTF8(failure int) error {
	loop, ascii, two, three, four := machine.newLabel(), machine.newLabel(), machine.newLabel(), machine.newLabel(), machine.newLabel()
	second, checkED, checkF0, checkF4, continuation, done := machine.newLabel(), machine.newLabel(), machine.newLabel(), machine.newLabel(), machine.newLabel(), machine.newLabel()
	machine.code = append(machine.code, 0x4c, 0x8d, 0x40, 0x08, 0x4c, 0x8b, 0x08, 0x31, 0xc9) // r8=data, r9=length, rcx=index
	if err := machine.bind(loop); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x39, 0xc9)
	if err := machine.emitConditionalJump(0x83, done); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x45, 0x0f, 0xb6, 0x14, 0x08, 0x41, 0x80, 0xfa, 0x80) // lead byte in r10b
	if err := machine.emitConditionalJump(0x82, ascii); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x41, 0x80, 0xfa, 0xc2)
	if err := machine.emitConditionalJump(0x82, failure); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x41, 0x80, 0xfa, 0xdf)
	if err := machine.emitConditionalJump(0x86, two); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x41, 0x80, 0xfa, 0xef)
	if err := machine.emitConditionalJump(0x86, three); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x41, 0x80, 0xfa, 0xf4)
	if err := machine.emitConditionalJump(0x86, four); err != nil {
		return err
	}
	if err := machine.emitJump(failure); err != nil {
		return err
	}
	for _, width := range []struct {
		label int
		count byte
	}{{two, 1}, {three, 2}, {four, 3}} {
		if err := machine.bind(width.label); err != nil {
			return err
		}
		machine.code = append(machine.code, 0xba, width.count, 0, 0, 0) // continuation count
		if err := machine.emitJump(second); err != nil {
			return err
		}
	}
	if err := machine.bind(second); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x8d, 0x59, 0x01, 0x4d, 0x39, 0xcb)
	if err := machine.emitConditionalJump(0x83, failure); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x45, 0x0f, 0xb6, 0x5c, 0x08, 0x01) // second byte in r11b
	// Exclude overlong encodings, surrogate code points, and values above U+10FFFF.
	for _, bound := range []struct {
		lead, limit, jump byte
		next              int
	}{{0xe0, 0xa0, 0x82, checkED}, {0xed, 0x9f, 0x87, checkF0}, {0xf0, 0x90, 0x82, checkF4}, {0xf4, 0x8f, 0x87, continuation}} {
		machine.code = append(machine.code, 0x41, 0x80, 0xfa, bound.lead)
		if err := machine.emitConditionalJump(0x85, bound.next); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x41, 0x80, 0xfb, bound.limit)
		if err := machine.emitConditionalJump(bound.jump, failure); err != nil {
			return err
		}
		if err := machine.emitJump(continuation); err != nil {
			return err
		}
		if bound.next != continuation {
			if err := machine.bind(bound.next); err != nil {
				return err
			}
		}
	}
	if err := machine.bind(continuation); err != nil {
		return err
	}
	contLoop := machine.newLabel()
	if err := machine.bind(contLoop); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0xff, 0xc1, 0x4c, 0x39, 0xc9)
	if err := machine.emitConditionalJump(0x83, failure); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x45, 0x0f, 0xb6, 0x1c, 0x08, 0x41, 0x80, 0xfb, 0x80)
	if err := machine.emitConditionalJump(0x82, failure); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x41, 0x80, 0xfb, 0xbf)
	if err := machine.emitConditionalJump(0x87, failure); err != nil {
		return err
	}
	machine.code = append(machine.code, 0xff, 0xca) // --edx
	if err := machine.emitConditionalJump(0x85, contLoop); err != nil {
		return err
	}
	if err := machine.bind(ascii); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0xff, 0xc1)
	if err := machine.emitJump(loop); err != nil {
		return err
	}
	return machine.bind(done)
}
