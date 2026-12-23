package kry

// Format a Linux PathError. RDI holds the operation prefix, R12 the path
// object and R13 the positive errno. Return a boxed error result.
func (m *directMachine) emitFSPathErrorRuntime() error {
	if err := m.bind(m.fsPathErrorLabel); err != nil {
		return err
	}
	var emitErr error
	bind := func(label int) {
		if emitErr == nil {
			emitErr = m.bind(label)
		}
	}
	jump := func(label int) {
		if emitErr == nil {
			emitErr = m.emitJump(label)
		}
	}
	cond := func(op byte, label int) {
		if emitErr == nil {
			emitErr = m.emitConditionalJump(op, label)
		}
	}
	call := func(label int) {
		if emitErr == nil {
			emitErr = m.emitLabelCall(label)
		}
	}
	ready := m.newLabel()
	m.code = append(m.code, 0x53, 0x41, 0x56, 0x49, 0x89, 0xfe) // save rbx and r14
	for n := 1; n < len(nativeLinuxErrnoMessages); n++ {
		next := m.newLabel()
		m.code = append(m.code, 0x41, 0x81, 0xfd, byte(n), byte(n>>8), 0, 0)
		cond(0x85, next)
		m.emitStringAddress(nativeLinuxErrnoMessages[n])
		jump(ready)
		bind(next)
	}
	m.emitStringAddress("unknown error")
	bind(ready)
	m.code = append(m.code, 0x48, 0x89, 0xc3)
	m.emitStringAddress(": ")
	m.code = append(m.code, 0x48, 0x89, 0xc7, 0x48, 0x89, 0xde)
	call(m.stringConcatLabel)
	m.code = append(m.code, 0x48, 0x89, 0xc3, 0x4c, 0x89, 0xf7, 0x4c, 0x89, 0xe6)
	call(m.stringConcatLabel)
	m.code = append(m.code, 0x48, 0x89, 0xc7, 0x48, 0x89, 0xde)
	call(m.stringConcatLabel)
	m.code = append(m.code, 0x41, 0x5e, 0x5b)
	if err := m.emitBoxCall(1); err != nil {
		return err
	}
	m.code = append(m.code, 0xc3)
	return emitErr
}
