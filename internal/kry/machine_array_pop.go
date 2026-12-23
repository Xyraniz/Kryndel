package kry

// Return the last element of an array as Option[T], leaving the array intact.
func (machine *directMachine) emitArrayLast() (int, int, error) {
	empty, done := machine.newLabel(), machine.newLabel()
	machine.code = append(machine.code, 0x48, 0x8b, 0x08, 0x48, 0x85, 0xc9)
	if err := machine.emitConditionalJump(0x84, empty); err != nil {
		return 0, 0, err
	}
	// The header occupies one word, so index length-1 is at offset length*8.
	machine.code = append(machine.code, 0x48, 0x8b, 0x04, 0xc8)
	return empty, done, nil
}

func (machine *directMachine) emitArrayLastEmpty(empty, done int) error {
	if err := machine.emitJump(done); err != nil {
		return err
	}
	if err := machine.bind(empty); err != nil {
		return err
	}
	machine.emitMoveImmediate(0)
	return machine.bind(done)
}

func (builder *kirDirectBuilder) emitArrayPop(argument *KIRExpr) error {
	if err := builder.emitExpr(argument); err != nil {
		return err
	}
	machine := builder.machine
	empty, done, err := machine.emitArrayLast()
	if err != nil {
		return err
	}
	if err := machine.emitBoxCall(1); err != nil {
		return err
	}
	return machine.emitArrayLastEmpty(empty, done)
}

func (lowerer *kirPEMachine) emitArrayPop(argument MIRRef) error {
	if err := lowerer.emitExpr(argument); err != nil {
		return err
	}
	machine := lowerer.machine
	empty, done, err := machine.emitArrayLast()
	if err != nil {
		return err
	}
	if err := lowerer.emitBox(1); err != nil {
		return err
	}
	return machine.emitArrayLastEmpty(empty, done)
}
