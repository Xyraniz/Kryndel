package kry

// Create one directory after resolving the path. Errors use Go's Linux
// PathError spelling so callers can inspect the same result as the interpreter.
func (m *directMachine) emitFSCreateDirRuntime() error {
	if err := m.bind(m.fsCreateDirLabel); err != nil {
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
	resolved, tooLong, failed := m.newLabel(), m.newLabel(), m.newLabel()
	success := m.newLabel()
	call(m.fsAbsolutePathLabel)
	m.code = append(m.code, 0x48, 0x83, 0x38, 0)
	cond(0x84, resolved)
	m.code = append(m.code, 0xc3) // propagate path resolution error
	bind(resolved)
	m.code = append(m.code,
		0x53, 0x41, 0x54, 0x41, 0x55, // save rbx, r12, r13
		0x4c, 0x8b, 0x60, 8, // r12 = resolved path
		0x48, 0x81, 0xec, 0, 0x10, 0, 0, // PATH_MAX bytes
		0x49, 0x8b, 0x0c, 0x24, 0x48, 0x81, 0xf9, 0, 0x10, 0, 0,
	)
	cond(0x83, tooLong)
	m.code = append(m.code,
		0x49, 0x8d, 0x74, 0x24, 8, 0x48, 0x89, 0xe7, 0xf3, 0xa4, 0xc6, 0x07, 0,
		0x48, 0x89, 0xe7, 0xbe, 0xed, 1, 0, 0, 0xb8, 83, 0, 0, 0, 0x0f, 0x05,
		0x48, 0x85, 0xc0,
	)
	cond(0x89, success)
	m.code = append(m.code, 0x48, 0xf7, 0xd8, 0x49, 0x89, 0xc5)
	jump(failed)
	bind(tooLong)
	m.code = append(m.code, 0x41, 0xbd, 36, 0, 0, 0) // ENAMETOOLONG
	bind(failed)
	m.code = append(m.code, 0x48, 0x81, 0xc4, 0, 0x10, 0, 0)
	m.emitStringAddress("mkdir ")
	m.code = append(m.code, 0x48, 0x89, 0xc7)
	call(m.fsPathErrorLabel)
	m.code = append(m.code, 0x41, 0x5d, 0x41, 0x5c, 0x5b, 0xc3)
	bind(success)
	m.code = append(m.code, 0x48, 0x81, 0xc4, 0, 0x10, 0, 0, 0x41, 0x5d, 0x41, 0x5c, 0x5b, 0x31, 0xc0)
	if err := m.emitBoxCall(0); err != nil {
		return err
	}
	m.code = append(m.code, 0xc3)
	return emitErr
}
