package kry

import "fmt"

// The haystack is on the stack and the needle is in RAX.
func (machine *directMachine) emitStringPredicate(mode string) error {
	if mode != "contains" && mode != "starts_with" && mode != "ends_with" {
		return fmt.Errorf("direct backend does not lower string predicate %q", mode)
	}
	// r8=haystack, r9=needle, r10=haystack length, r11=needle length.
	machine.code = append(machine.code, 0x48, 0x89, 0xc1, 0x58, 0x49, 0x89, 0xc0, 0x49, 0x89, 0xc9, 0x4d, 0x8b, 0x10, 0x4d, 0x8b, 0x19)
	falseLabel := machine.newLabel()
	foundLabel := machine.newLabel()
	doneLabel := machine.newLabel()
	machine.code = append(machine.code, 0x4d, 0x39, 0xda) // cmp haystack length, needle length
	if err := machine.emitConditionalJump(0x82, falseLabel); err != nil {
		return err
	}
	if mode == "ends_with" {
		machine.code = append(machine.code, 0x4c, 0x89, 0xd2, 0x4c, 0x29, 0xda) // rdx = haystack length - needle length
	} else {
		machine.code = append(machine.code, 0x48, 0x31, 0xd2) // rdx = 0
	}
	innerLabel := machine.newLabel()
	mismatchLabel := machine.newLabel()
	outerLabel := innerLabel
	if mode == "contains" {
		outerLabel = machine.newLabel()
		if err := machine.bind(outerLabel); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x4c, 0x89, 0xd0, 0x4c, 0x29, 0xd8, 0x48, 0x39, 0xc2) // compare index with last valid start
		if err := machine.emitConditionalJump(0x87, falseLabel); err != nil {
			return err
		}
	}
	machine.code = append(machine.code, 0x31, 0xc9) // rcx=0 for this candidate start
	if err := machine.bind(innerLabel); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x39, 0xd9) // cmp rcx, r11
	if err := machine.emitConditionalJump(0x84, foundLabel); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x48, 0x89, 0xd0, 0x48, 0x01, 0xc8, // rax = candidate + index
		0x41, 0x8a, 0x44, 0x00, 0x08, // al = haystack[rax]
		0x41, 0x3a, 0x44, 0x09, 0x08, // cmp al, needle[rcx]
	)
	if err := machine.emitConditionalJump(0x85, mismatchLabel); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0xff, 0xc1)
	if err := machine.emitJump(innerLabel); err != nil {
		return err
	}
	if err := machine.bind(mismatchLabel); err != nil {
		return err
	}
	if mode == "contains" {
		machine.code = append(machine.code, 0x48, 0xff, 0xc2)
		if err := machine.emitJump(outerLabel); err != nil {
			return err
		}
	} else {
		if err := machine.emitJump(falseLabel); err != nil {
			return err
		}
	}
	if err := machine.bind(foundLabel); err != nil {
		return err
	}
	machine.emitMoveImmediate(1)
	if err := machine.emitJump(doneLabel); err != nil {
		return err
	}
	if err := machine.bind(falseLabel); err != nil {
		return err
	}
	machine.emitMoveImmediate(0)
	return machine.bind(doneLabel)
}
