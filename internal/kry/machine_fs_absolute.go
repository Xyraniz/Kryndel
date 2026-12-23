package kry

// Resolve a Linux path using the same working-directory preference as os.Getwd.
// The input is a String in RDI and the result is a boxed Result[String,String].
func (m *directMachine) emitFSAbsolutePathRuntime() error {
	if err := m.bind(m.fsAbsolutePathLabel); err != nil {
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
	scan, pathReady, absolute, invalid := m.newLabel(), m.newLabel(), m.newLabel(), m.newLabel()
	envLoop, envNext, pwd, cwd, pwdLength := m.newLabel(), m.newLabel(), m.newLabel(), m.newLabel(), m.newLabel()
	cwdReady, join, failedCwd, success, failure := m.newLabel(), m.newLabel(), m.newLabel(), m.newLabel(), m.newLabel()
	m.code = append(m.code,
		0x53, 0x55, 0x41, 0x54, 0x41, 0x55, 0x41, 0x56, // save rbx, rbp, r12, r13, r14
		0x48, 0x81, 0xec, 0x00, 0x12, 0, 0, // 4608 bytes of scratch
		0x49, 0x89, 0xfc, 0x49, 0x8b, 0x0c, 0x24, 0x31, 0xdb,
	)
	bind(scan)
	m.code = append(m.code, 0x48, 0x39, 0xcb)
	cond(0x83, pathReady)
	m.code = append(m.code, 0x41, 0x80, 0x7c, 0x1c, 8, 0)
	cond(0x84, invalid)
	m.code = append(m.code, 0x48, 0xff, 0xc3)
	jump(scan)
	bind(pathReady)
	m.code = append(m.code, 0x48, 0x85, 0xc9)
	cond(0x84, envLoop)
	m.code = append(m.code, 0x41, 0x80, 0x7c, 0x24, 8, '/')
	cond(0x84, absolute)
	bind(envLoop)
	// PWD is used only when absolute and referring to the current directory.
	m.code = append(m.code, 0x4d, 0x8b, 0x6f, 0xa8) // r13 = envp
	envEntry := m.newLabel()
	bind(envEntry)
	m.code = append(m.code, 0x49, 0x8b, 0x5d, 0, 0x48, 0x85, 0xdb)
	cond(0x84, cwd)
	for offset, value := range []byte{'P', 'W', 'D', '='} {
		m.code = append(m.code, 0x80, 0x7b, byte(offset), value)
		cond(0x85, envNext)
	}
	jump(pwd)
	bind(envNext)
	m.code = append(m.code, 0x49, 0x83, 0xc5, 8)
	jump(envEntry)
	bind(pwd)
	m.code = append(m.code, 0x48, 0x83, 0xc3, 4, 0x80, 0x3b, '/')
	cond(0x85, cwd)
	// stat(PWD), stat(".") and compare device and inode.
	m.code = append(m.code, 0x48, 0x89, 0xdf, 0x48, 0x8d, 0xb4, 0x24, 0, 0x10, 0, 0,
		0xb8, 4, 0, 0, 0, 0x0f, 0x05, 0x48, 0x85, 0xc0)
	cond(0x88, cwd)
	m.code = append(m.code, 0x66, 0xc7, 0x84, 0x24, 0x48, 0x11, 0, 0, '.', 0,
		0x48, 0x8d, 0xbc, 0x24, 0x48, 0x11, 0, 0,
		0x48, 0x8d, 0xb4, 0x24, 0x90, 0x10, 0, 0,
		0xb8, 4, 0, 0, 0, 0x0f, 0x05, 0x48, 0x85, 0xc0)
	cond(0x88, cwd)
	for _, offset := range []byte{0, 8} {
		m.code = append(m.code, 0x48, 0x8b, 0x84, 0x24, offset, 0x10, 0, 0,
			0x48, 0x3b, 0x84, 0x24, offset+0x90, 0x10, 0, 0)
		cond(0x85, cwd)
	}
	m.code = append(m.code, 0x31, 0xf6)
	bind(pwdLength)
	m.code = append(m.code, 0x80, 0x3c, 0x33, 0)
	cond(0x84, cwdReady)
	m.code = append(m.code, 0x48, 0xff, 0xc6)
	jump(pwdLength)
	bind(cwdReady)
	m.code = append(m.code, 0x48, 0x89, 0xdf)
	call(m.stringAllocLabel)
	jump(join)
	bind(cwd)
	// Linux getcwd returns the byte count including the terminator.
	m.code = append(m.code, 0x48, 0x89, 0xe7, 0xbe, 0, 0x10, 0, 0, 0xb8, 79, 0, 0, 0,
		0x0f, 0x05, 0x48, 0x85, 0xc0)
	cond(0x88, failedCwd)
	m.code = append(m.code, 0x48, 0x89, 0xc6, 0x48, 0xff, 0xce, 0x48, 0x89, 0xe7)
	call(m.stringAllocLabel)
	bind(join)
	// Join(cwd, path) using a one-element array in scratch space.
	m.code = append(m.code, 0x48, 0xc7, 0x84, 0x24, 0x30, 0x11, 0, 0, 1, 0, 0, 0,
		0x4c, 0x89, 0xa4, 0x24, 0x38, 0x11, 0, 0, 0x48, 0x89, 0xc7)
	joinCall := m.newLabel()
	jump(joinCall)
	bind(absolute)
	// An absolute input needs only cleaning, with no working-directory lookup.
	m.code = append(m.code, 0x48, 0xc7, 0x84, 0x24, 0x30, 0x11, 0, 0, 0, 0, 0, 0,
		0x4c, 0x89, 0xe7)
	bind(joinCall)
	m.code = append(m.code, 0x48, 0x8d, 0xb4, 0x24, 0x30, 0x11, 0, 0)
	call(m.fsJoinPathLabel)
	jump(success)
	bind(failedCwd)
	// Resolve ignores the Getwd error and cleans the empty result.
	m.emitStringAddress(".")
	jump(success)
	bind(invalid)
	m.emitStringAddress("path contains NUL")
	jump(failure)
	bind(success)
	m.code = append(m.code, 0x48, 0x81, 0xc4, 0x00, 0x12, 0, 0, 0x41, 0x5e, 0x41, 0x5d, 0x41, 0x5c, 0x5d, 0x5b)
	if err := m.emitBoxCall(0); err != nil {
		return err
	}
	m.code = append(m.code, 0xc3)
	bind(failure)
	m.code = append(m.code, 0x48, 0x81, 0xc4, 0x00, 0x12, 0, 0, 0x41, 0x5e, 0x41, 0x5d, 0x41, 0x5c, 0x5d, 0x5b)
	if err := m.emitBoxCall(1); err != nil {
		return err
	}
	m.code = append(m.code, 0xc3)
	return emitErr
}
