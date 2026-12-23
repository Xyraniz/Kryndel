package kry

func (builder *kirDirectBuilder) emitStringIndex(args []*KIRExpr) error {
	machine := builder.machine
	if err := builder.emitExpr(args[0]); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x50)
	if err := builder.emitExpr(args[1]); err != nil {
		return err
	}
	if err := machine.emitStringPredicate("index_of"); err != nil {
		return err
	}
	missing, done := machine.newLabel(), machine.newLabel()
	machine.code = append(machine.code, 0x48, 0x85, 0xc0)
	if err := machine.emitConditionalJump(0x88, missing); err != nil {
		return err
	}
	if err := machine.emitBoxCall(1); err != nil {
		return err
	}
	if err := machine.emitJump(done); err != nil {
		return err
	}
	if err := machine.bind(missing); err != nil {
		return err
	}
	machine.emitMoveImmediate(0)
	return machine.bind(done)
}

func (lowerer *kirPEMachine) emitStringIndex(args []MIRRef) error {
	machine := lowerer.machine
	if err := lowerer.emitExpr(args[0]); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x50)
	machine.windowsStackDepth += 8
	err := lowerer.emitExpr(args[1])
	machine.windowsStackDepth -= 8
	if err != nil {
		return err
	}
	if err := machine.emitStringPredicate("index_of"); err != nil {
		return err
	}
	missing, done := machine.newLabel(), machine.newLabel()
	machine.code = append(machine.code, 0x48, 0x85, 0xc0)
	if err := machine.emitConditionalJump(0x88, missing); err != nil {
		return err
	}
	if err := lowerer.emitBox(1); err != nil {
		return err
	}
	if err := machine.emitJump(done); err != nil {
		return err
	}
	if err := machine.bind(missing); err != nil {
		return err
	}
	machine.emitMoveImmediate(0)
	return machine.bind(done)
}
