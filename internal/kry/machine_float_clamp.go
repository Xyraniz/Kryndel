package kry

// The Float stack contains upper, lower, value. All arguments are evaluated
// before bounds validation so the call preserves left-to-right evaluation.
func (machine *directMachine) emitFloatClamp(failure int) error {
	machine.code = append(machine.code,
		0x5a, 0x59, 0x58, // rdx = upper, rcx = lower, rax = value
		0x66, 0x48, 0x0f, 0x6e, 0xc1, // xmm0 = lower
		0x66, 0x48, 0x0f, 0x6e, 0xca, // xmm1 = upper
		0x66, 0x0f, 0x2e, 0xc1, // compare lower with upper
	)
	if err := machine.emitConditionalJump(0x87, failure); err != nil { // ja
		return err
	}

	lower, upper, done := machine.newLabel(), machine.newLabel(), machine.newLabel()
	machine.code = append(machine.code,
		0x66, 0x48, 0x0f, 0x6e, 0xc0, // xmm0 = value
		0x66, 0x48, 0x0f, 0x6e, 0xc1, // xmm1 = lower
		0x66, 0x0f, 0x2e, 0xc1, // compare value with lower
	)
	if err := machine.emitConditionalJump(0x82, lower); err != nil { // jb
		return err
	}
	machine.code = append(machine.code,
		0x66, 0x48, 0x0f, 0x6e, 0xc0, // xmm0 = value
		0x66, 0x48, 0x0f, 0x6e, 0xca, // xmm1 = upper
		0x66, 0x0f, 0x2e, 0xc1, // compare value with upper
	)
	if err := machine.emitConditionalJump(0x87, upper); err != nil { // ja
		return err
	}
	if err := machine.emitJump(done); err != nil {
		return err
	}
	if err := machine.bind(lower); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x89, 0xc8) // rax = lower
	if err := machine.emitJump(done); err != nil {
		return err
	}
	if err := machine.bind(upper); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x89, 0xd0) // rax = upper
	return machine.bind(done)
}

func (builder *kirDirectBuilder) emitFloatClampCall(expression *KIRExpr, args []*KIRExpr) error {
	for _, argument := range args {
		if err := builder.emitExpr(argument); err != nil {
			return err
		}
		builder.machine.code = append(builder.machine.code, 0x50)
	}
	return builder.machine.emitFloatClamp(builder.diag(expression, CatRuntime, "clamp lower bound exceeds upper bound"))
}

func (lowerer *kirPEMachine) emitFloatClampCall(args []MIRRef) error {
	machine := lowerer.machine
	depth := machine.windowsStackDepth
	defer func() { machine.windowsStackDepth = depth }()
	for _, argument := range args {
		if err := lowerer.emitExpr(argument); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50)
		machine.windowsStackDepth += 8
	}
	machine.windowsStackDepth = depth
	return machine.emitFloatClamp(lowerer.runtimeFailureLabel("clamp lower bound exceeds upper bound"))
}
