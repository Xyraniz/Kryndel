package kry

import "encoding/binary"

// The stack holds the count followed by the String. Return the output byte
// length in RAX, branching to the corresponding error for invalid requests.
func (machine *directMachine) emitStringRepeatLength(limit int, badCount, tooLarge int) error {
	machine.code = append(machine.code, 0x4c, 0x8b, 0x04, 0x24, 0x49, 0x81, 0xf8, 0x40, 0x42, 0x0f, 0x00)
	if err := machine.emitConditionalJump(0x87, badCount); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x8b, 0x4c, 0x24, 0x08, 0x49, 0x8b, 0x01, 0x49, 0x0f, 0xaf, 0xc0)
	if err := machine.emitConditionalJump(0x80, tooLarge); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0xba)
	var max [8]byte
	binary.LittleEndian.PutUint64(max[:], uint64(int64(limit)))
	machine.code = append(machine.code, max[:]...)
	machine.code = append(machine.code, 0x48, 0x39, 0xd0)
	return machine.emitConditionalJump(0x8f, tooLarge) // signed greater
}

// Fill the String at RAX from the count and source on the stack.
func (machine *directMachine) emitStringRepeatContents() error {
	outer, inner, advance, done := machine.newLabel(), machine.newLabel(), machine.newLabel(), machine.newLabel()
	machine.code = append(machine.code, 0x4c, 0x8b, 0x04, 0x24, 0x4c, 0x8b, 0x4c, 0x24, 0x08, 0x4d, 0x8b, 0x11, 0x45, 0x31, 0xdb, 0x31, 0xd2)
	machine.code = append(machine.code, 0x4d, 0x85, 0xd2)
	if err := machine.emitConditionalJump(0x84, done); err != nil {
		return err
	}
	if err := machine.bind(outer); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4d, 0x39, 0xc3)
	if err := machine.emitConditionalJump(0x83, done); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x31, 0xff)
	if err := machine.bind(inner); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x39, 0xd7)
	if err := machine.emitConditionalJump(0x83, advance); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x41, 0x0f, 0xb6, 0x74, 0x39, 0x08, 0x40, 0x88, 0x74, 0x10, 0x08, 0x48, 0xff, 0xc7, 0x48, 0xff, 0xc2)
	if err := machine.emitJump(inner); err != nil {
		return err
	}
	if err := machine.bind(advance); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc3)
	if err := machine.emitJump(outer); err != nil {
		return err
	}
	if err := machine.bind(done); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x83, 0xc4, 0x10)
	return nil
}

// An immutable String can be reused when repetition leaves it unchanged.
func (machine *directMachine) emitStringRepeatReuse(reuse int) error {
	machine.code = append(machine.code, 0x48, 0x83, 0x3c, 0x24, 0x01)
	if err := machine.emitConditionalJump(0x84, reuse); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x8b, 0x54, 0x24, 0x08, 0x48, 0x83, 0x3a, 0x00)
	return machine.emitConditionalJump(0x84, reuse)
}

func (builder *kirDirectBuilder) emitStringRepeat(args []*KIRExpr) error {
	machine := builder.machine
	for _, argument := range args {
		if err := builder.emitExpr(argument); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50)
	}
	badCount, tooLarge, reuse, done := machine.newLabel(), machine.newLabel(), machine.newLabel(), machine.newLabel()
	if err := machine.emitStringRepeatLength(builder.limits.MaxStringBytes, badCount, tooLarge); err != nil {
		return err
	}
	if err := machine.emitStringRepeatReuse(reuse); err != nil {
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
	if err := machine.emitStringRepeatContents(); err != nil {
		return err
	}
	if err := machine.emitBoxCall(0); err != nil {
		return err
	}
	if err := machine.emitJump(done); err != nil {
		return err
	}
	if err := machine.bind(reuse); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x83, 0xc4, 0x08, 0x58)
	if err := machine.emitBoxCall(0); err != nil {
		return err
	}
	if err := machine.emitJump(done); err != nil {
		return err
	}
	for _, failure := range []struct {
		label   int
		message string
	}{{badCount, "repeat count out of range"}, {tooLarge, "repeated string exceeds limit"}} {
		if err := machine.bind(failure.label); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x83, 0xc4, 0x10)
		machine.emitStringAddress(failure.message)
		if err := machine.emitBoxCall(1); err != nil {
			return err
		}
		if err := machine.emitJump(done); err != nil {
			return err
		}
	}
	return machine.bind(done)
}

func (lowerer *kirPEMachine) emitStringRepeat(args []MIRRef) error {
	machine := lowerer.machine
	for _, argument := range args {
		if err := lowerer.emitExpr(argument); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50)
		machine.windowsStackDepth += 8
	}
	defer func() { machine.windowsStackDepth -= 16 }()
	badCount, tooLarge, reuse, done := machine.newLabel(), machine.newLabel(), machine.newLabel(), machine.newLabel()
	if err := machine.emitStringRepeatLength(lowerer.maxStringBytes, badCount, tooLarge); err != nil {
		return err
	}
	if err := machine.emitStringRepeatReuse(reuse); err != nil {
		return err
	}
	if err := lowerer.emitByteBufferFromLength(); err != nil {
		return err
	}
	if err := machine.emitStringRepeatContents(); err != nil {
		return err
	}
	machine.windowsStackDepth -= 16
	err := lowerer.emitBox(0)
	machine.windowsStackDepth += 16
	if err != nil {
		return err
	}
	if err := machine.emitJump(done); err != nil {
		return err
	}
	if err := machine.bind(reuse); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x83, 0xc4, 0x08, 0x58)
	machine.windowsStackDepth -= 16
	err = lowerer.emitBox(0)
	machine.windowsStackDepth += 16
	if err != nil {
		return err
	}
	if err := machine.emitJump(done); err != nil {
		return err
	}
	for _, failure := range []struct {
		label   int
		message string
	}{{badCount, "repeat count out of range"}, {tooLarge, "repeated string exceeds limit"}} {
		if err := machine.bind(failure.label); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x83, 0xc4, 0x10)
		machine.emitStringAddress(failure.message)
		machine.windowsStackDepth -= 16
		err = lowerer.emitBox(1)
		machine.windowsStackDepth += 16
		if err != nil {
			return err
		}
		if err := machine.emitJump(done); err != nil {
			return err
		}
	}
	return machine.bind(done)
}
