package kry

// Search the array on the stack for the value in RAX. Consume the array
// pointer and return the first matching index, or -1 when absent.
func (machine *directMachine) emitArraySearch(element string) error {
	machine.code = append(machine.code,
		0x50,                   // push target
		0x48, 0x83, 0xec, 0x10, // reserve index and scratch
		0x48, 0xc7, 0x04, 0x24, 0, 0, 0, 0, // index = 0
	)
	loop, found, missing, done := machine.newLabel(), machine.newLabel(), machine.newLabel(), machine.newLabel()
	if err := machine.bind(loop); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x48, 0x8b, 0x44, 0x24, 0x18, // rax = array
		0x48, 0x8b, 0x0c, 0x24, // rcx = index
		0x48, 0x3b, 0x08, // cmp index, length
	)
	if err := machine.emitConditionalJump(0x83, missing); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x48, 0x8b, 0x44, 0xc8, 0x08, // rax = array[index]
		0x48, 0x8b, 0x4c, 0x24, 0x10, // rcx = target
	)
	if element == "String" {
		if err := machine.emitStringEqualInline(false); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x85, 0xc0)
		if err := machine.emitConditionalJump(0x85, found); err != nil {
			return err
		}
	} else if element == "Float" {
		// Compare numerically so that positive and negative zero match.
		machine.code = append(machine.code, 0x66, 0x48, 0x0f, 0x6e, 0xc0, 0x66, 0x48, 0x0f, 0x6e, 0xc9, 0x66, 0x0f, 0x2e, 0xc1)
		if err := machine.emitConditionalJump(0x84, found); err != nil {
			return err
		}
	} else {
		machine.code = append(machine.code, 0x48, 0x39, 0xc8)
		if err := machine.emitConditionalJump(0x84, found); err != nil {
			return err
		}
	}
	machine.code = append(machine.code, 0x48, 0xff, 0x04, 0x24) // ++index
	if err := machine.emitJump(loop); err != nil {
		return err
	}
	if err := machine.bind(found); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x8b, 0x04, 0x24) // rax = index
	if err := machine.emitJump(done); err != nil {
		return err
	}
	if err := machine.bind(missing); err != nil {
		return err
	}
	machine.emitMoveImmediate(^uint64(0))
	if err := machine.bind(done); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x83, 0xc4, 0x20)
	return nil
}

func (machine *directMachine) emitSearchContains() error {
	machine.code = append(machine.code, 0x48, 0x83, 0xf8, 0xff, 0x0f, 0x95, 0xc0, 0x48, 0x0f, 0xb6, 0xc0)
	return nil
}
