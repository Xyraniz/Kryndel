package kry

// Remove a file or empty directory using the same unlink/rmdir error
// selection as os.Remove. Only the resolved path is passed to the kernel.
func (m *directMachine) emitFSRemoveFileRuntime() error {
	if err := m.bind(m.fsRemoveFileLabel); err != nil {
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
	resolved, tooLong, unlink, rmdir := m.newLabel(), m.newLabel(), m.newLabel(), m.newLabel()
	failed, success := m.newLabel(), m.newLabel()
	call(m.fsAbsolutePathLabel)
	m.code = append(m.code, 0x48, 0x83, 0x38, 0)
	cond(0x84, resolved)
	m.code = append(m.code, 0xc3)
	bind(resolved)
	m.code = append(m.code, 0x53, 0x41, 0x54, 0x41, 0x55,
		0x4c, 0x8b, 0x60, 8, 0x48, 0x81, 0xec, 0, 0x10, 0, 0,
		0x49, 0x8b, 0x0c, 0x24, 0x48, 0x81, 0xf9, 0, 0x10, 0, 0)
	cond(0x83, tooLong)
	m.code = append(m.code, 0x49, 0x8d, 0x74, 0x24, 8, 0x48, 0x89, 0xe7, 0xf3, 0xa4, 0xc6, 0x07, 0)
	bind(unlink)
	m.code = append(m.code, 0x48, 0x89, 0xe7, 0xb8, 87, 0, 0, 0, 0x0f, 0x05, 0x48, 0x83, 0xf8, 0xfc)
	cond(0x84, unlink) // EINTR
	m.code = append(m.code, 0x48, 0x85, 0xc0)
	cond(0x89, success)
	m.code = append(m.code, 0x48, 0xf7, 0xd8, 0x49, 0x89, 0xc5)
	bind(rmdir)
	m.code = append(m.code, 0x48, 0x89, 0xe7, 0xb8, 84, 0, 0, 0, 0x0f, 0x05, 0x48, 0x83, 0xf8, 0xfc)
	cond(0x84, rmdir)
	m.code = append(m.code, 0x48, 0x85, 0xc0)
	cond(0x89, success)
	m.code = append(m.code, 0x48, 0x83, 0xf8, 0xec) // ENOTDIR keeps unlink error
	cond(0x84, failed)
	m.code = append(m.code, 0x48, 0xf7, 0xd8, 0x49, 0x89, 0xc5)
	jump(failed)
	bind(tooLong)
	m.code = append(m.code, 0x41, 0xbd, 36, 0, 0, 0)
	bind(failed)
	m.code = append(m.code, 0x48, 0x81, 0xc4, 0, 0x10, 0, 0)
	m.emitStringAddress("remove ")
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
