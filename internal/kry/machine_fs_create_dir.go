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
	success, messageReady, unknown := m.newLabel(), m.newLabel(), m.newLabel()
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
	for n := 1; n < len(nativeLinuxErrnoMessages); n++ {
		next := m.newLabel()
		m.code = append(m.code, 0x41, 0x81, 0xfd)
		m.code = append(m.code, byte(n), byte(n>>8), 0, 0)
		cond(0x85, next)
		m.emitStringAddress(nativeLinuxErrnoMessages[n])
		jump(messageReady)
		bind(next)
	}
	jump(unknown)
	bind(unknown)
	m.emitStringAddress("unknown error")
	bind(messageReady)
	// Form "mkdir <path>: <errno>" using the shared string concatenation helper.
	m.code = append(m.code, 0x48, 0x89, 0xc3)
	m.emitStringAddress(": ")
	m.code = append(m.code, 0x48, 0x89, 0xc7, 0x48, 0x89, 0xde)
	call(m.stringConcatLabel)
	m.code = append(m.code, 0x48, 0x89, 0xc3)
	m.emitStringAddress("mkdir ")
	m.code = append(m.code, 0x48, 0x89, 0xc7, 0x4c, 0x89, 0xe6)
	call(m.stringConcatLabel)
	m.code = append(m.code, 0x48, 0x89, 0xc7, 0x48, 0x89, 0xde)
	call(m.stringConcatLabel)
	m.code = append(m.code, 0x41, 0x5d, 0x41, 0x5c, 0x5b)
	if err := m.emitBoxCall(1); err != nil {
		return err
	}
	m.code = append(m.code, 0xc3)
	bind(success)
	m.code = append(m.code, 0x48, 0x81, 0xc4, 0, 0x10, 0, 0, 0x41, 0x5d, 0x41, 0x5c, 0x5b, 0x31, 0xc0)
	if err := m.emitBoxCall(0); err != nil {
		return err
	}
	m.code = append(m.code, 0xc3)
	return emitErr
}
