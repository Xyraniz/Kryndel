package kry

// Convert a source byte length in RAX to the padded base64 length.
func (machine *directMachine) emitBase64EncodedLength() error {
	machine.code = append(machine.code, 0x48, 0x83, 0xc0, 0x02)
	if err := machine.emitConditionalJump(0x82, machine.trapLabel); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x31, 0xd2, 0xb9, 0x03, 0, 0, 0, 0x48, 0xf7, 0xf1, 0x48, 0xb9, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x3f, 0x48, 0x39, 0xc8)
	if err := machine.emitConditionalJump(0x87, machine.trapLabel); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0xc1, 0xe0, 0x02)
	return nil
}

// Encode the Bytes pointer on the stack into the String at RAX.
func (machine *directMachine) emitBase64EncodeContents(url bool) error {
	loop, secondMissing, thirdMissing, digits, padOne, padTwo, next, done := machine.newLabel(), machine.newLabel(), machine.newLabel(), machine.newLabel(), machine.newLabel(), machine.newLabel(), machine.newLabel(), machine.newLabel()
	machine.code = append(machine.code, 0x50)
	alphabet := "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"
	if url {
		alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
	}
	machine.emitStringAddress(alphabet)
	machine.code = append(machine.code, 0x49, 0x89, 0xc3, 0x58, 0x4c, 0x8b, 0x04, 0x24, 0x4d, 0x8b, 0x08, 0x31, 0xc9, 0x45, 0x31, 0xd2)
	if err := machine.bind(loop); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x39, 0xc9)
	if err := machine.emitConditionalJump(0x83, done); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x41, 0x0f, 0xb6, 0x54, 0x08, 0x08, 0xc1, 0xe2, 0x10, 0x48, 0x8d, 0x71, 0x01, 0x4c, 0x39, 0xce)
	if err := machine.emitConditionalJump(0x83, secondMissing); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x41, 0x0f, 0xb6, 0x74, 0x08, 0x09, 0xc1, 0xe6, 0x08, 0x09, 0xf2, 0x48, 0x8d, 0x71, 0x02, 0x4c, 0x39, 0xce)
	if err := machine.emitConditionalJump(0x83, thirdMissing); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x41, 0x0f, 0xb6, 0x74, 0x08, 0x0a, 0x09, 0xf2)
	if err := machine.emitJump(digits); err != nil {
		return err
	}
	if err := machine.bind(secondMissing); err != nil {
		return err
	}
	if err := machine.emitJump(digits); err != nil {
		return err
	}
	if err := machine.bind(thirdMissing); err != nil {
		return err
	}
	if err := machine.bind(digits); err != nil {
		return err
	}
	for index, shift := range []byte{18, 12, 6, 0} {
		machine.code = append(machine.code, 0x89, 0xd6)
		if shift != 0 {
			machine.code = append(machine.code, 0xc1, 0xee, shift)
		}
		machine.code = append(machine.code, 0x83, 0xe6, 0x3f, 0x41, 0x8a, 0x74, 0x33, 0x08, 0x42, 0x88, 0x74, 0x10, byte(8+index))
	}
	machine.code = append(machine.code, 0x48, 0x8d, 0x71, 0x01, 0x4c, 0x39, 0xce)
	if err := machine.emitConditionalJump(0x83, padTwo); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x8d, 0x71, 0x02, 0x4c, 0x39, 0xce)
	if err := machine.emitConditionalJump(0x83, padOne); err != nil {
		return err
	}
	if err := machine.emitJump(next); err != nil {
		return err
	}
	if err := machine.bind(padTwo); err != nil {
		return err
	}
	if url {
		machine.code = append(machine.code, 0x48, 0x83, 0x28, 0x02) // remove two padding bytes
		if err := machine.emitJump(next); err != nil {
			return err
		}
	} else {
		machine.code = append(machine.code, 0x42, 0xc6, 0x44, 0x10, 0x0a, '=')
	}
	if err := machine.bind(padOne); err != nil {
		return err
	}
	if url {
		machine.code = append(machine.code, 0x48, 0x83, 0x28, 0x01)
	} else {
		machine.code = append(machine.code, 0x42, 0xc6, 0x44, 0x10, 0x0b, '=')
	}
	if err := machine.bind(next); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x83, 0xc1, 0x03, 0x49, 0x83, 0xc2, 0x04)
	if err := machine.emitJump(loop); err != nil {
		return err
	}
	if err := machine.bind(done); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x83, 0xc4, 0x08)
	return nil
}

func (machine *directMachine) emitBase64EncodeELF(url bool) error {
	machine.code = append(machine.code, 0x50, 0x48, 0x8b, 0x00)
	if err := machine.emitBase64EncodedLength(); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x50, 0x48, 0x83, 0xc0, 0x08)
	if err := machine.emitConditionalJump(0x82, machine.trapLabel); err != nil {
		return err
	}
	if err := machine.emitELFHeapAllocCall(); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x59, 0x48, 0x89, 0x08)
	return machine.emitBase64EncodeContents(url)
}

func (lowerer *kirPEMachine) emitBase64Encode(argument MIRRef, url bool) error {
	if err := lowerer.emitExpr(argument); err != nil {
		return err
	}
	machine := lowerer.machine
	machine.code = append(machine.code, 0x50, 0x48, 0x8b, 0x00)
	machine.windowsStackDepth += 8
	defer func() { machine.windowsStackDepth -= 8 }()
	if err := machine.emitBase64EncodedLength(); err != nil {
		return err
	}
	if err := lowerer.emitByteBufferFromLength(); err != nil {
		return err
	}
	return machine.emitBase64EncodeContents(url)
}

// Convert ESI from an ASCII base64 character to a six-bit value.
func (machine *directMachine) emitBase64Digit(invalid int, url bool) error {
	upper, lower, number, plus, slash, done := machine.newLabel(), machine.newLabel(), machine.newLabel(), machine.newLabel(), machine.newLabel(), machine.newLabel()
	first, second := byte('+'), byte('/')
	if url {
		first, second = '-', '_'
	}
	for _, test := range []struct {
		low, high byte
		label     int
	}{{'A', 'Z', upper}, {'a', 'z', lower}, {'0', '9', number}, {first, first, plus}, {second, second, slash}} {
		next := machine.newLabel()
		machine.code = append(machine.code, 0x83, 0xfe, test.low)
		if err := machine.emitConditionalJump(0x82, next); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x83, 0xfe, test.high)
		if err := machine.emitConditionalJump(0x86, test.label); err != nil {
			return err
		}
		if err := machine.bind(next); err != nil {
			return err
		}
	}
	if err := machine.emitJump(invalid); err != nil {
		return err
	}
	for _, conversion := range []struct {
		label int
		delta byte
	}{{upper, 'A'}, {lower, 'a' - 26}, {number, 252}} {
		if err := machine.bind(conversion.label); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x83, 0xee, conversion.delta)
		if err := machine.emitJump(done); err != nil {
			return err
		}
	}
	if err := machine.bind(plus); err != nil {
		return err
	}
	machine.code = append(machine.code, 0xbe, 62, 0, 0, 0)
	if err := machine.emitJump(done); err != nil {
		return err
	}
	if err := machine.bind(slash); err != nil {
		return err
	}
	machine.code = append(machine.code, 0xbe, 63, 0, 0, 0)
	return machine.bind(done)
}

// The allocation covers the maximum decoded size. Set its length to the
// actual size after handling padding and the CR/LF characters accepted by Go.
func (machine *directMachine) emitBase64DecodeContents(invalid int, url bool) error {
	loop, padding, firstPad, lastPad, twoBytes, writeGroup, groupDone, done := machine.newLabel(), machine.newLabel(), machine.newLabel(), machine.newLabel(), machine.newLabel(), machine.newLabel(), machine.newLabel(), machine.newLabel()
	machine.code = append(machine.code, 0x4c, 0x8b, 0x04, 0x24, 0x4d, 0x8b, 0x08, 0x31, 0xc9, 0x45, 0x31, 0xd2, 0x45, 0x31, 0xdb, 0x31, 0xd2, 0x31, 0xff)
	if err := machine.bind(loop); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x39, 0xc9)
	if err := machine.emitConditionalJump(0x83, done); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x41, 0x0f, 0xb6, 0x74, 0x08, 0x08, 0x48, 0xff, 0xc1, 0x83, 0xfe, '\r')
	if err := machine.emitConditionalJump(0x84, loop); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x83, 0xfe, '\n')
	if err := machine.emitConditionalJump(0x84, loop); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x83, 0xfe, '=')
	if err := machine.emitConditionalJump(0x84, padding); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x85, 0xff)
	if err := machine.emitConditionalJump(0x85, invalid); err != nil {
		return err
	}
	if err := machine.emitBase64Digit(invalid, url); err != nil {
		return err
	}
	machine.code = append(machine.code, 0xc1, 0xe2, 0x06, 0x09, 0xf2, 0x41, 0xff, 0xc3, 0x41, 0x83, 0xfb, 0x04)
	if err := machine.emitConditionalJump(0x85, loop); err != nil {
		return err
	}
	if err := machine.emitJump(writeGroup); err != nil {
		return err
	}
	if err := machine.bind(padding); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x83, 0xff, 0x01)
	if err := machine.emitConditionalJump(0x87, invalid); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x41, 0x83, 0xfb, 0x02)
	if err := machine.emitConditionalJump(0x84, firstPad); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x41, 0x83, 0xfb, 0x03)
	if err := machine.emitConditionalJump(0x85, invalid); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x85, 0xff)
	if err := machine.emitConditionalJump(0x85, lastPad); err != nil {
		return err
	}
	machine.code = append(machine.code, 0xbf, 3, 0, 0, 0)
	if err := machine.emitJump(lastPad); err != nil {
		return err
	}
	if err := machine.bind(firstPad); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x85, 0xff)
	if err := machine.emitConditionalJump(0x85, invalid); err != nil {
		return err
	}
	machine.code = append(machine.code, 0xbf, 1, 0, 0, 0, 0xc1, 0xe2, 0x06, 0x41, 0xff, 0xc3)
	if err := machine.emitJump(loop); err != nil {
		return err
	}
	if err := machine.bind(lastPad); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x83, 0xff, 0x01)
	if err := machine.emitConditionalJump(0x85, twoBytes); err != nil {
		return err
	}
	machine.code = append(machine.code, 0xbf, 2, 0, 0, 0)
	if err := machine.bind(twoBytes); err != nil {
		return err
	}
	machine.code = append(machine.code, 0xc1, 0xe2, 0x06)
	if err := machine.bind(writeGroup); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x89, 0xd6, 0xc1, 0xee, 0x10, 0x42, 0x88, 0x74, 0x10, 0x08, 0x49, 0xff, 0xc2, 0x83, 0xff, 0x02)
	if err := machine.emitConditionalJump(0x84, groupDone); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x89, 0xd6, 0xc1, 0xee, 0x08, 0x42, 0x88, 0x74, 0x10, 0x08, 0x49, 0xff, 0xc2, 0x85, 0xff)
	if err := machine.emitConditionalJump(0x85, groupDone); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x42, 0x88, 0x54, 0x10, 0x08, 0x49, 0xff, 0xc2)
	if err := machine.bind(groupDone); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x45, 0x31, 0xdb, 0x31, 0xd2)
	if err := machine.emitJump(loop); err != nil {
		return err
	}
	if err := machine.bind(done); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x83, 0xff, 0x01) // A second padding character is still required.
	if err := machine.emitConditionalJump(0x84, invalid); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x45, 0x85, 0xdb)
	if url {
		finished, one := machine.newLabel(), machine.newLabel()
		if err := machine.emitConditionalJump(0x84, finished); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x41, 0x83, 0xfb, 0x02)
		if err := machine.emitConditionalJump(0x84, one); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x41, 0x83, 0xfb, 0x03)
		if err := machine.emitConditionalJump(0x85, invalid); err != nil {
			return err
		}
		machine.code = append(machine.code, 0xbf, 3, 0, 0, 0, 0xc1, 0xe2, 0x06)
		if err := machine.emitJump(writeGroup); err != nil {
			return err
		}
		if err := machine.bind(one); err != nil {
			return err
		}
		machine.code = append(machine.code, 0xbf, 2, 0, 0, 0, 0xc1, 0xe2, 0x0c)
		if err := machine.emitJump(writeGroup); err != nil {
			return err
		}
		if err := machine.bind(finished); err != nil {
			return err
		}
	} else if err := machine.emitConditionalJump(0x85, invalid); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x83, 0xff, 0x01)
	if err := machine.emitConditionalJump(0x84, invalid); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x89, 0x10, 0x48, 0x83, 0xc4, 0x08)
	return nil
}

// Convert the source length in RAX to a maximum decoded byte count.
func (machine *directMachine) emitBase64DecodedCapacity(url bool) error {
	if url {
		rounded := machine.newLabel()
		machine.code = append(machine.code, 0x48, 0x89, 0xc2, 0x48, 0xc1, 0xe8, 0x02, 0x83, 0xe2, 0x03)
		if err := machine.emitConditionalJump(0x84, rounded); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0xff, 0xc0)
		if err := machine.bind(rounded); err != nil {
			return err
		}
	} else {
		machine.code = append(machine.code, 0x48, 0xc1, 0xe8, 0x02)
	}
	machine.code = append(machine.code, 0x48, 0x8d, 0x04, 0x40)
	return nil
}

func (machine *directMachine) emitBase64DecodeELF(url bool) error {
	invalid, done := machine.newLabel(), machine.newLabel()
	machine.code = append(machine.code, 0x50, 0x48, 0x8b, 0x00)
	if err := machine.emitBase64DecodedCapacity(url); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x50, 0x48, 0x83, 0xc0, 0x08)
	if err := machine.emitConditionalJump(0x82, machine.trapLabel); err != nil {
		return err
	}
	if err := machine.emitELFHeapAllocCall(); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x59, 0x48, 0x89, 0x08)
	if err := machine.emitBase64DecodeContents(invalid, url); err != nil {
		return err
	}
	if err := machine.emitBoxCall(0); err != nil {
		return err
	}
	if err := machine.emitJump(done); err != nil {
		return err
	}
	if err := machine.bind(invalid); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x83, 0xc4, 0x08)
	message := "invalid base64"
	if url {
		message = "invalid base64url input"
	}
	machine.emitStringAddress(message)
	if err := machine.emitBoxCall(1); err != nil {
		return err
	}
	return machine.bind(done)
}

func (lowerer *kirPEMachine) emitBase64Decode(argument MIRRef, url bool) error {
	if err := lowerer.emitExpr(argument); err != nil {
		return err
	}
	machine := lowerer.machine
	invalid, done := machine.newLabel(), machine.newLabel()
	machine.code = append(machine.code, 0x50, 0x48, 0x8b, 0x00)
	machine.windowsStackDepth += 8
	defer func() { machine.windowsStackDepth -= 8 }()
	if err := machine.emitBase64DecodedCapacity(url); err != nil {
		return err
	}
	if err := lowerer.emitByteBufferFromLength(); err != nil {
		return err
	}
	if err := machine.emitBase64DecodeContents(invalid, url); err != nil {
		return err
	}
	machine.windowsStackDepth -= 8
	err := lowerer.emitBox(0)
	machine.windowsStackDepth += 8
	if err != nil {
		return err
	}
	if err := machine.emitJump(done); err != nil {
		return err
	}
	if err := machine.bind(invalid); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x83, 0xc4, 0x08)
	message := "invalid base64"
	if url {
		message = "invalid base64url input"
	}
	machine.emitStringAddress(message)
	machine.windowsStackDepth -= 8
	err = lowerer.emitBox(1)
	machine.windowsStackDepth += 8
	if err != nil {
		return err
	}
	return machine.bind(done)
}
