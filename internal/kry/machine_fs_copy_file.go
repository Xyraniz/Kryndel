package kry

// Copy through the atomic writer with a fixed-size buffer. The source stays
// open until the destination has been renamed, including when paths coincide.
func (m *directMachine) emitFSCopyFileRuntime() error {
	if err := m.bind(m.fsCopyFileLabel); err != nil {
		return err
	}
	var emitErr error
	bind := func(l int) {
		if emitErr == nil {
			emitErr = m.bind(l)
		}
	}
	jump := func(l int) {
		if emitErr == nil {
			emitErr = m.emitJump(l)
		}
	}
	cond := func(op byte, l int) {
		if emitErr == nil {
			emitErr = m.emitConditionalJump(op, l)
		}
	}
	call := func(l int) {
		if emitErr == nil {
			emitErr = m.emitLabelCall(l)
		}
	}
	source, opened, statFailed, directory := m.newLabel(), m.newLabel(), m.newLabel(), m.newLabel()
	tooLong, openFailed, pathError, finish, closeSource := m.newLabel(), m.newLabel(), m.newLabel(), m.newLabel(), m.newLabel()
	// r12=destination input, r14=resolved source, rbx=source fd.
	m.code = append(m.code, 0x53, 0x41, 0x54, 0x41, 0x55, 0x41, 0x56, 0x41, 0x57, 0x49, 0x89, 0xf4)
	call(m.fsAbsolutePathLabel)
	m.code = append(m.code, 0x48, 0x83, 0x38, 0)
	cond(0x84, source)
	jump(finish)
	bind(source)
	m.code = append(m.code, 0x4c, 0x8b, 0x70, 8, 0x48, 0x81, 0xec, 0xa0, 0x10, 0, 0,
		0x49, 0x8b, 0x0e, 0x48, 0x81, 0xf9, 0, 0x10, 0, 0)
	cond(0x83, tooLong)
	m.code = append(m.code, 0x49, 0x8d, 0x76, 8, 0x48, 0x89, 0xe7, 0xf3, 0xa4, 0xc6, 0x07, 0,
		0x48, 0x89, 0xe7, 0xbe, 0, 0, 8, 0, 0x31, 0xd2, 0xb8, 2, 0, 0, 0, 0x0f, 0x05,
		0x48, 0x85, 0xc0)
	cond(0x88, openFailed)
	m.code = append(m.code, 0x48, 0x89, 0xc3, 0x48, 0x89, 0xdf, 0x48, 0x8d, 0xb4, 0x24, 0, 0x10, 0, 0,
		0xb8, 5, 0, 0, 0, 0x0f, 0x05, 0x48, 0x85, 0xc0)
	cond(0x88, statFailed)
	m.code = append(m.code, 0x8b, 0x84, 0x24, 0x18, 0x10, 0, 0, 0x25, 0, 0xf0, 0, 0, 0x3d, 0, 0x40, 0, 0)
	cond(0x85, opened)
	bind(directory)
	m.code = append(m.code, 0x41, 0xbd, 21, 0, 0, 0) // EISDIR
	m.emitStringAddress("read ")
	jump(pathError)
	bind(statFailed)
	// Preserve the errno before closing the source.
	m.code = append(m.code, 0x48, 0xf7, 0xd8, 0x49, 0x89, 0xc5)
	m.emitStringAddress("stat ")
	jump(pathError)
	bind(tooLong)
	m.code = append(m.code, 0x41, 0xbd, 36, 0, 0, 0)
	m.emitStringAddress("open ")
	// No fd was opened on this path.
	m.code = append(m.code, 0x48, 0x81, 0xc4, 0xa0, 0x10, 0, 0, 0x4d, 0x89, 0xf4, 0x48, 0x89, 0xc7)
	call(m.fsPathErrorLabel)
	jump(finish)
	bind(openFailed)
	m.code = append(m.code, 0x48, 0xf7, 0xd8, 0x49, 0x89, 0xc5)
	m.emitStringAddress("open ")
	m.code = append(m.code, 0x48, 0x81, 0xc4, 0xa0, 0x10, 0, 0, 0x4d, 0x89, 0xf4, 0x48, 0x89, 0xc7)
	call(m.fsPathErrorLabel)
	jump(finish)
	bind(pathError)
	m.code = append(m.code, 0x49, 0x89, 0xc4, 0x48, 0x89, 0xdf, 0xb8, 3, 0, 0, 0, 0x0f, 0x05,
		0x48, 0x81, 0xc4, 0xa0, 0x10, 0, 0, 0x4c, 0x89, 0xe7, 0x4d, 0x89, 0xf4)
	call(m.fsPathErrorLabel)
	jump(finish)
	bind(opened)
	m.code = append(m.code, 0x48, 0x81, 0xc4, 0xa0, 0x10, 0, 0, 0x4c, 0x89, 0xe7)
	call(m.fsAbsolutePathLabel)
	m.code = append(m.code, 0x48, 0x83, 0x38, 0)
	cond(0x85, closeSource)
	m.code = append(m.code, 0x48, 0x8b, 0x78, 8, 0x48, 0x89, 0xde, 0xba, 2, 0, 0, 0)
	call(m.fsWriteBytesLabel)
	bind(closeSource)
	m.code = append(m.code, 0x49, 0x89, 0xc4, 0x48, 0x89, 0xdf, 0xb8, 3, 0, 0, 0, 0x0f, 0x05, 0x4c, 0x89, 0xe0)
	bind(finish)
	m.code = append(m.code, 0x41, 0x5f, 0x41, 0x5e, 0x41, 0x5d, 0x41, 0x5c, 0x5b, 0xc3)
	if emitErr != nil {
		return emitErr
	}
	return m.emitFSCopyStreamRuntime()
}

// r13 is the source fd and rbx the destination fd. Syscalls preserve r8/r9.
func (m *directMachine) emitFSCopyStreamRuntime() error {
	if err := m.bind(m.fsCopyStreamLabel); err != nil {
		return err
	}
	read, write, next, done, failed := m.newLabel(), m.newLabel(), m.newLabel(), m.newLabel(), m.newLabel()
	m.code = append(m.code, 0x48, 0x81, 0xec, 0, 0, 1, 0) // 64 KiB
	if err := m.bind(read); err != nil {
		return err
	}
	m.code = append(m.code, 0x4c, 0x89, 0xef, 0x48, 0x89, 0xe6, 0xba, 0, 0, 1, 0, 0x31, 0xc0, 0x0f, 0x05,
		0x48, 0x83, 0xf8, 0xfc)
	if err := m.emitConditionalJump(0x84, read); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x85, 0xc0)
	if err := m.emitConditionalJump(0x8c, failed); err != nil {
		return err
	}
	if err := m.emitConditionalJump(0x84, done); err != nil {
		return err
	}
	m.code = append(m.code, 0x49, 0x89, 0xc0, 0x45, 0x31, 0xc9)
	if err := m.bind(write); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x89, 0xdf, 0x4a, 0x8d, 0x34, 0x0c, 0x4c, 0x89, 0xc2, 0x4c, 0x29, 0xca,
		0xb8, 1, 0, 0, 0, 0x0f, 0x05, 0x48, 0x83, 0xf8, 0xfc)
	if err := m.emitConditionalJump(0x84, write); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x85, 0xc0)
	if err := m.emitConditionalJump(0x8e, failed); err != nil {
		return err
	}
	m.code = append(m.code, 0x49, 0x01, 0xc1, 0x4d, 0x39, 0xc1)
	if err := m.emitConditionalJump(0x82, write); err != nil {
		return err
	}
	if err := m.bind(next); err != nil {
		return err
	}
	if err := m.emitJump(read); err != nil {
		return err
	}
	if err := m.bind(done); err != nil {
		return err
	}
	m.code = append(m.code, 0x31, 0xc0)
	if err := m.bind(failed); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x81, 0xc4, 0, 0, 1, 0, 0xc3)
	return nil
}
