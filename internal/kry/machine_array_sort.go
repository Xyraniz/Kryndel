package kry

// Sort a private array copy in RAX. The heap uses O(1) additional storage.
func (machine *directMachine) emitArraySort(element string) error {
	machine.code = append(machine.code,
		0x48, 0x83, 0xec, 0x30, // reserve state
		0x48, 0x89, 0x04, 0x24, // array
		0x48, 0x8b, 0x08, 0x48, 0x89, 0x4c, 0x24, 0x08, // heap size
		0x48, 0xd1, 0xe9, 0x48, 0x89, 0x4c, 0x24, 0x20, // next parent
	)
	build, extract, sift := machine.newLabel(), machine.newLabel(), machine.newLabel()
	childChosen, siftDone, done := machine.newLabel(), machine.newLabel(), machine.newLabel()
	machine.code = append(machine.code, 0x48, 0x83, 0x7c, 0x24, 0x08, 0x02)
	if err := machine.emitConditionalJump(0x82, done); err != nil {
		return err
	}
	if err := machine.bind(build); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x8b, 0x4c, 0x24, 0x20, 0x48, 0x85, 0xc9)
	if err := machine.emitConditionalJump(0x84, extract); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0xff, 0xc9, 0x48, 0x89, 0x4c, 0x24, 0x20, 0x48, 0x89, 0x4c, 0x24, 0x10)
	if err := machine.emitJump(sift); err != nil {
		return err
	}
	if err := machine.bind(extract); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x8b, 0x4c, 0x24, 0x08, 0x48, 0xff, 0xc9)
	if err := machine.emitConditionalJump(0x84, done); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x48, 0x89, 0x4c, 0x24, 0x08, // smaller heap
		0x48, 0x89, 0x4c, 0x24, 0x18, // last index
		0x48, 0xc7, 0x44, 0x24, 0x10, 0, 0, 0, 0, // root = 0
	)
	machine.emitArraySortSwap()
	if err := machine.bind(sift); err != nil {
		return err
	}
	// child = 2*root+1, with root at +16 and child at +24.
	machine.code = append(machine.code, 0x48, 0x8b, 0x44, 0x24, 0x10, 0x48, 0x8d, 0x4c, 0x00, 0x01,
		0x48, 0x3b, 0x4c, 0x24, 0x08)
	if err := machine.emitConditionalJump(0x83, siftDone); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x89, 0x4c, 0x24, 0x18, 0x48, 0xff, 0xc1, 0x48, 0x3b, 0x4c, 0x24, 0x08)
	if err := machine.emitConditionalJump(0x83, childChosen); err != nil {
		return err
	}
	// Select the larger child.
	machine.code = append(machine.code,
		0x4c, 0x8b, 0x04, 0x24, 0x48, 0x8b, 0x54, 0x24, 0x18,
		0x49, 0x8b, 0x44, 0xd0, 0x08, 0x48, 0xff, 0xc2, 0x49, 0x8b, 0x4c, 0xd0, 0x08,
	)
	if err := machine.emitArraySortLess(element); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x85, 0xc0)
	if err := machine.emitConditionalJump(0x84, childChosen); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0xff, 0x44, 0x24, 0x18)
	if err := machine.bind(childChosen); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x4c, 0x8b, 0x04, 0x24, 0x48, 0x8b, 0x54, 0x24, 0x10, 0x48, 0x8b, 0x4c, 0x24, 0x18,
		0x49, 0x8b, 0x44, 0xd0, 0x08, 0x49, 0x8b, 0x4c, 0xc8, 0x08,
	)
	if err := machine.emitArraySortLess(element); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x85, 0xc0)
	if err := machine.emitConditionalJump(0x84, siftDone); err != nil {
		return err
	}
	machine.emitArraySortSwap()
	machine.code = append(machine.code, 0x48, 0x8b, 0x44, 0x24, 0x18, 0x48, 0x89, 0x44, 0x24, 0x10)
	if err := machine.emitJump(sift); err != nil {
		return err
	}
	if err := machine.bind(siftDone); err != nil {
		return err
	}
	if err := machine.emitJump(build); err != nil {
		return err
	}
	if err := machine.bind(done); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x8b, 0x04, 0x24, 0x48, 0x83, 0xc4, 0x30)
	return nil
}

func (machine *directMachine) emitArraySortSwap() {
	machine.code = append(machine.code,
		0x4c, 0x8b, 0x04, 0x24, 0x48, 0x8b, 0x54, 0x24, 0x10, 0x48, 0x8b, 0x4c, 0x24, 0x18,
		0x49, 0x8b, 0x44, 0xd0, 0x08, 0x4d, 0x8b, 0x4c, 0xc8, 0x08,
		0x4d, 0x89, 0x4c, 0xd0, 0x08, 0x49, 0x89, 0x44, 0xc8, 0x08,
	)
}

// Compare RAX and RCX, leaving a Bool in RAX.
func (machine *directMachine) emitArraySortLess(element string) error {
	if element != "String" {
		condition := byte(0x9c) // setl
		if element != "Int" {
			condition = 0x92 // setb
		}
		machine.code = append(machine.code, 0x48, 0x39, 0xc8, 0x0f, condition, 0xc0, 0x48, 0x0f, 0xb6, 0xc0)
		return nil
	}
	loop, lengths, less, notLess, done := machine.newLabel(), machine.newLabel(), machine.newLabel(), machine.newLabel(), machine.newLabel()
	machine.code = append(machine.code, 0x49, 0x89, 0xc0, 0x49, 0x89, 0xc9, 0x4d, 0x8b, 0x10, 0x4d, 0x8b, 0x19, 0x31, 0xd2)
	if err := machine.bind(loop); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x39, 0xd2)
	if err := machine.emitConditionalJump(0x83, lengths); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x39, 0xda)
	if err := machine.emitConditionalJump(0x83, notLess); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x41, 0x8a, 0x44, 0x10, 0x08, 0x41, 0x3a, 0x44, 0x11, 0x08)
	if err := machine.emitConditionalJump(0x82, less); err != nil {
		return err
	}
	if err := machine.emitConditionalJump(0x87, notLess); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0xff, 0xc2)
	if err := machine.emitJump(loop); err != nil {
		return err
	}
	if err := machine.bind(lengths); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4d, 0x39, 0xda)
	if err := machine.emitConditionalJump(0x82, less); err != nil {
		return err
	}
	if err := machine.bind(notLess); err != nil {
		return err
	}
	machine.emitMoveImmediate(0)
	if err := machine.emitJump(done); err != nil {
		return err
	}
	if err := machine.bind(less); err != nil {
		return err
	}
	machine.emitMoveImmediate(1)
	return machine.bind(done)
}
