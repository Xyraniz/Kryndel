package kry

// Both native targets keep integer expression values in RAX.
func directIntegerNumericType(typ string) bool {
	switch typ {
	case "Int", "UInt8", "UInt16", "UInt32", "UInt64":
		return true
	default:
		return false
	}
}

func (machine *directMachine) emitIntegerAbs(typ string, failure int) error {
	if typ != "Int" {
		return nil
	}
	done := machine.newLabel()
	machine.code = append(machine.code, 0x48, 0x85, 0xc0)           // test rax, rax
	if err := machine.emitConditionalJump(0x89, done); err != nil { // jns
		return err
	}
	machine.code = append(machine.code, 0x48, 0xf7, 0xd8)              // neg rax
	if err := machine.emitConditionalJump(0x80, failure); err != nil { // jo
		return err
	}
	return machine.bind(done)
}

// The left operand is on the stack and the right operand is in RAX.
func (machine *directMachine) emitIntegerMinMax(operation, typ string) error {
	machine.code = append(machine.code, 0x48, 0x89, 0xc1, 0x58, 0x48, 0x39, 0xc8) // rcx=right, rax=left, cmp rax, rcx
	keepLeft := byte(0x8c)                                                        // jl
	if operation == "max" {
		keepLeft = 0x8f // jg
	}
	if typ != "Int" {
		keepLeft = 0x82 // jb
		if operation == "max" {
			keepLeft = 0x87 // ja
		}
	}
	done := machine.newLabel()
	if err := machine.emitConditionalJump(keepLeft, done); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x89, 0xc8) // mov rax, rcx
	return machine.bind(done)
}

// The Int array pointer is in RAX. Jump to empty for an empty array, or
// leave the selected value in RAX.
func (machine *directMachine) emitIntegerArrayExtremum(maximum bool, empty int) error {
	machine.code = append(machine.code, 0x48, 0x8b, 0x08, 0x48, 0x85, 0xc9)
	loop, found := machine.newLabel(), machine.newLabel()
	if err := machine.emitConditionalJump(0x84, empty); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x8d, 0x50, 0x10, 0x48, 0x8b, 0x40, 0x08, 0x48, 0xff, 0xc9)
	if err := machine.emitConditionalJump(0x84, found); err != nil {
		return err
	}
	if err := machine.bind(loop); err != nil {
		return err
	}
	condition := byte(0x4f) // cmovg selects the smaller value
	if maximum {
		condition = 0x4c // cmovl selects the larger value
	}
	machine.code = append(machine.code, 0x48, 0x3b, 0x02, 0x48, 0x0f, condition, 0x02, 0x48, 0x83, 0xc2, 0x08, 0x48, 0xff, 0xc9)
	if err := machine.emitConditionalJump(0x85, loop); err != nil {
		return err
	}
	return machine.bind(found)
}
