package kry

import "fmt"

// The base is in RAX and the exponent is in RCX.
func (machine *directMachine) emitFloatPow(failure int) error {
	if !machine.floatPowUsed {
		machine.floatPowUsed = true
		machine.floatPowLabel = machine.newLabel()
		after := machine.newLabel()
		if err := machine.emitJump(after); err != nil {
			return err
		}
		if err := machine.bind(machine.floatPowLabel); err != nil {
			return err
		}
		machine.code = append(machine.code, floatPowMachineCode[:]...)
		if err := machine.bind(after); err != nil {
			return err
		}
	}
	if err := machine.emitLabelCall(machine.floatPowLabel); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x89, 0xc1, 0x48, 0xc1, 0xe9, 0x34, 0x81, 0xe1, 0xff, 0x07, 0, 0, 0x81, 0xf9, 0xff, 0x07, 0, 0)
	return machine.emitConditionalJump(0x84, failure)
}

func (machine *directMachine) emitFloatTrig(operation string, failure int) error {
	mode, ok := map[string]byte{"sin": 0, "cos": 1, "tan": 2}[operation]
	if !ok {
		return fmt.Errorf("unsupported trigonometric operation %q", operation)
	}
	if !machine.floatTrigUsed {
		machine.floatTrigUsed = true
		machine.floatTrigLabel = machine.newLabel()
		after := machine.newLabel()
		if err := machine.emitJump(after); err != nil {
			return err
		}
		if err := machine.bind(machine.floatTrigLabel); err != nil {
			return err
		}
		machine.code = append(machine.code, floatTrigMachineCode[:]...)
		if err := machine.bind(after); err != nil {
			return err
		}
	}
	machine.code = append(machine.code, 0xba, mode, 0, 0, 0)
	if err := machine.emitLabelCall(machine.floatTrigLabel); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x89, 0xc1, 0x48, 0xc1, 0xe9, 0x34, 0x81, 0xe1, 0xff, 0x07, 0, 0, 0x81, 0xf9, 0xff, 0x07, 0, 0)
	return machine.emitConditionalJump(0x84, failure)
}

func (machine *directMachine) emitFloatExp(failure int) error {
	if !machine.floatExpUsed {
		machine.floatExpUsed = true
		machine.floatExpLabel = machine.newLabel()
		after := machine.newLabel()
		if err := machine.emitJump(after); err != nil {
			return err
		}
		if err := machine.bind(machine.floatExpLabel); err != nil {
			return err
		}
		machine.code = append(machine.code, floatExpMachineCode[:]...)
		if err := machine.bind(after); err != nil {
			return err
		}
	}
	if err := machine.emitLabelCall(machine.floatExpLabel); err != nil {
		return err
	}
	// Reject infinity after scaling, including the upper boundary.
	machine.code = append(machine.code, 0x48, 0x89, 0xc1, 0x48, 0xc1, 0xe9, 0x34, 0x81, 0xe1, 0xff, 0x07, 0, 0, 0x81, 0xf9, 0xff, 0x07, 0, 0)
	return machine.emitConditionalJump(0x84, failure)
}

// atan2 receives y in RAX and x in RCX. Both operations share one worker.
func (machine *directMachine) emitFloatAtan(twoArguments bool) error {
	if !machine.floatAtanUsed {
		machine.floatAtanUsed = true
		machine.floatAtanLabel = machine.newLabel()
		after := machine.newLabel()
		if err := machine.emitJump(after); err != nil {
			return err
		}
		if err := machine.bind(machine.floatAtanLabel); err != nil {
			return err
		}
		machine.code = append(machine.code, floatAtanMachineCode[:]...)
		if err := machine.bind(after); err != nil {
			return err
		}
	}
	mode := byte(0)
	if twoArguments {
		mode = 1
	}
	machine.code = append(machine.code, 0xba, mode, 0, 0, 0)
	return machine.emitLabelCall(machine.floatAtanLabel)
}

// Logarithms share a binary64 worker between the direct ELF and PE backends.
func (machine *directMachine) emitFloatLog(operation string, failure int) error {
	mode, ok := map[string]byte{"log": 0, "log10": 1, "log2": 2}[operation]
	if !ok {
		return fmt.Errorf("unsupported logarithm %q", operation)
	}
	// Positive finite floats have a positive signed bit representation.
	machine.code = append(machine.code, 0x48, 0x85, 0xc0)
	if err := machine.emitConditionalJump(0x8e, failure); err != nil {
		return err
	}
	if !machine.floatLogUsed {
		machine.floatLogUsed = true
		machine.floatLogLabel = machine.newLabel()
		after := machine.newLabel()
		if err := machine.emitJump(after); err != nil {
			return err
		}
		if err := machine.bind(machine.floatLogLabel); err != nil {
			return err
		}
		machine.code = append(machine.code, floatLogMachineCode[:]...)
		if err := machine.bind(after); err != nil {
			return err
		}
	}
	machine.code = append(machine.code, 0xba, mode, 0, 0, 0)
	return machine.emitLabelCall(machine.floatLogLabel)
}

// Float values are stored as IEEE 754 binary64 bits in ordinary word slots.
// RAX holds the left operand and RCX the right operand.
func (machine *directMachine) emitFloatBinary(operator string, zeroFailure, finiteFailure int) error {
	machine.code = append(machine.code,
		0x66, 0x48, 0x0f, 0x6e, 0xc0, // movq xmm0, rax
		0x66, 0x48, 0x0f, 0x6e, 0xc9) // movq xmm1, rcx
	if condition, ok := map[string]byte{"==": 0x94, "!=": 0x95, "<": 0x92, "<=": 0x96, ">": 0x97, ">=": 0x93}[operator]; ok {
		// All language Float values are finite, so unordered comparisons cannot occur.
		machine.code = append(machine.code, 0x66, 0x0f, 0x2e, 0xc1, 0x0f, condition, 0xc0, 0x48, 0x0f, 0xb6, 0xc0)
		return nil
	}
	opcode, ok := map[string]byte{"+": 0x58, "-": 0x5c, "*": 0x59, "/": 0x5e}[operator]
	if !ok {
		return fmt.Errorf("direct backend cannot lower Float operator %q", operator)
	}
	if operator == "/" {
		// Ignore the sign bit to recognize both positive and negative zero.
		machine.code = append(machine.code, 0x48, 0x89, 0xc8, 0x48, 0xd1, 0xe0, 0x48, 0x85, 0xc0)
		if err := machine.emitConditionalJump(0x84, zeroFailure); err != nil {
			return err
		}
	}
	machine.code = append(machine.code, 0xf2, 0x0f, opcode, 0xc1, 0x66, 0x48, 0x0f, 0x7e, 0xc0)
	// An exponent of 0x7ff denotes infinity or NaN.
	machine.code = append(machine.code, 0x48, 0x89, 0xc1, 0x48, 0xc1, 0xe9, 0x34, 0x81, 0xe1, 0xff, 0x07, 0, 0, 0x81, 0xf9, 0xff, 0x07, 0, 0)
	return machine.emitConditionalJump(0x84, finiteFailure)
}

func (machine *directMachine) emitFloatNegate() {
	machine.code = append(machine.code, 0x48, 0x0f, 0xba, 0xf8, 0x3f) // btc rax, 63
}

func (machine *directMachine) emitFloatFromInt() {
	// cvtsi2sd xmm0, rax; movq rax, xmm0
	machine.code = append(machine.code, 0xf2, 0x48, 0x0f, 0x2a, 0xc0, 0x66, 0x48, 0x0f, 0x7e, 0xc0)
}

func (machine *directMachine) emitIntFromFloat(failure int) error {
	// Compare against the inclusive lower and exclusive upper Int boundaries.
	machine.code = append(machine.code, 0x66, 0x48, 0x0f, 0x6e, 0xc0, 0x48, 0xba, 0, 0, 0, 0, 0, 0, 0xe0, 0xc3,
		0x66, 0x48, 0x0f, 0x6e, 0xca, 0x66, 0x0f, 0x2e, 0xc1)
	if err := machine.emitConditionalJump(0x82, failure); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0xba, 0, 0, 0, 0, 0, 0, 0xe0, 0x43,
		0x66, 0x48, 0x0f, 0x6e, 0xca, 0x66, 0x0f, 0x2e, 0xc1)
	if err := machine.emitConditionalJump(0x83, failure); err != nil {
		return err
	}
	machine.code = append(machine.code, 0xf2, 0x48, 0x0f, 0x2c, 0xc0) // cvttsd2si rax, xmm0
	return nil
}

func (machine *directMachine) emitFloatSqrt(failure int) error {
	// Compare against +0.0, allowing -0.0.
	machine.code = append(machine.code, 0x66, 0x48, 0x0f, 0x6e, 0xc0, 0x66, 0x0f, 0xef, 0xc9, 0x66, 0x0f, 0x2e, 0xc1)
	if err := machine.emitConditionalJump(0x82, failure); err != nil {
		return err
	}
	machine.code = append(machine.code, 0xf2, 0x0f, 0x51, 0xc0, 0x66, 0x48, 0x0f, 0x7e, 0xc0)
	return nil
}

func (machine *directMachine) emitFloatAbs() {
	machine.code = append(machine.code, 0x48, 0x0f, 0xba, 0xf0, 0x3f) // btr rax, 63
}

func (machine *directMachine) emitFloatSign() error {
	zero, negative, done := machine.newLabel(), machine.newLabel(), machine.newLabel()
	machine.code = append(machine.code, 0x48, 0x89, 0xc2, 0x48, 0xd1, 0xe0, 0x48, 0x85, 0xc0)
	if err := machine.emitConditionalJump(0x84, zero); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x85, 0xd2)
	if err := machine.emitConditionalJump(0x88, negative); err != nil {
		return err
	}
	machine.emitMoveImmediate(1)
	if err := machine.emitJump(done); err != nil {
		return err
	}
	if err := machine.bind(negative); err != nil {
		return err
	}
	machine.emitMoveImmediate(^uint64(0))
	if err := machine.emitJump(done); err != nil {
		return err
	}
	if err := machine.bind(zero); err != nil {
		return err
	}
	machine.emitMoveImmediate(0)
	return machine.bind(done)
}

// The left operand is on the stack and the right operand is in RAX.
func (machine *directMachine) emitFloatMinMax(operation string) error {
	machine.code = append(machine.code, 0x48, 0x89, 0xc1, 0x58, 0x66, 0x48, 0x0f, 0x6e, 0xc0,
		0x66, 0x48, 0x0f, 0x6e, 0xc9, 0x66, 0x0f, 0x2e, 0xc1)
	done := machine.newLabel()
	condition := byte(0x82) // jb for min
	if operation == "max" {
		condition = 0x87 // ja
	}
	if err := machine.emitConditionalJump(condition, done); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x89, 0xc8)
	return machine.bind(done)
}

// Round a finite Float to Int using SSE2. The runtime accepts +2^63 for
// floor/ceil/round and the x64 conversion returns the Int minimum there.
func (machine *directMachine) emitFloatRounding(operation string, failure int) error {
	machine.code = append(machine.code, 0x66, 0x48, 0x0f, 0x6e, 0xc0, // xmm0 = input
		0xf2, 0x48, 0x0f, 0x2c, 0xc0) // rax = trunc(input), including the boundary sentinel
	if operation == "trunc" {
		machine.code = append(machine.code, 0xf2, 0x48, 0x0f, 0x2c, 0xc0)
		return nil
	}
	machine.code = append(machine.code, 0x48, 0xba, 0, 0, 0, 0, 0, 0, 0xe0, 0xc3,
		0x66, 0x48, 0x0f, 0x6e, 0xca, 0x66, 0x0f, 0x2e, 0xc1)
	if err := machine.emitConditionalJump(0x82, failure); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0xba, 0, 0, 0, 0, 0, 0, 0xe0, 0x43,
		0x66, 0x48, 0x0f, 0x6e, 0xca, 0x66, 0x0f, 0x2e, 0xc1)
	if err := machine.emitConditionalJump(0x87, failure); err != nil {
		return err
	}
	done := machine.newLabel()
	if err := machine.emitConditionalJump(0x84, done); err != nil { // +2^63
		return err
	}
	machine.code = append(machine.code, 0xf2, 0x48, 0x0f, 0x2c, 0xc0, // rax = trunc(input)
		0xf2, 0x48, 0x0f, 0x2a, 0xc8) // xmm1 = float(rax)
	if operation == "floor" || operation == "ceil" {
		machine.code = append(machine.code, 0x66, 0x0f, 0x2e, 0xc1)
		condition := byte(0x83) // input >= trunc
		adjust := byte(0xc8)    // dec rax
		if operation == "ceil" {
			condition, adjust = 0x86, 0xc0 // input <= trunc, inc rax
		}
		if err := machine.emitConditionalJump(condition, done); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0xff, adjust)
		return machine.bind(done)
	}
	// Round halves away from zero. The subtraction is exact for finite values
	// in this range, including values whose truncated integer is zero.
	machine.code = append(machine.code, 0xf2, 0x0f, 0x5c, 0xc1, 0x66, 0x48, 0x0f, 0x7e, 0xc2,
		0x48, 0x89, 0xd1, 0x48, 0x0f, 0xba, 0xf2, 0x3f, 0x49, 0xb8, 0, 0, 0, 0, 0, 0, 0xe0, 0x3f,
		0x4c, 0x39, 0xc2)
	if err := machine.emitConditionalJump(0x82, done); err != nil {
		return err
	}
	negative := machine.newLabel()
	machine.code = append(machine.code, 0x48, 0x85, 0xc9)
	if err := machine.emitConditionalJump(0x88, negative); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0xff, 0xc0)
	if err := machine.emitJump(done); err != nil {
		return err
	}
	if err := machine.bind(negative); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0xff, 0xc8)
	return machine.bind(done)
}
