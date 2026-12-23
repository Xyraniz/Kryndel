package kry

// Move a resolved path using Linux rename. Match os.Rename's check for an
// existing destination directory before calling the kernel.
func (m *directMachine) emitFSMoveFileRuntime() error {
	if err := m.bind(m.fsMoveFileLabel); err != nil {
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
	resolvedOld, resolvedNew, resolveError := m.newLabel(), m.newLabel(), m.newLabel()
	tooLong, rename, failed, exists, success := m.newLabel(), m.newLabel(), m.newLabel(), m.newLabel(), m.newLabel()
	oldStatFailed, different := m.newLabel(), m.newLabel()
	// Preserve the caller's registers and resolve each argument in order.
	m.code = append(m.code, 0x53, 0x41, 0x54, 0x41, 0x55, 0x41, 0x56, 0x49, 0x89, 0xf6)
	call(m.fsAbsolutePathLabel)
	m.code = append(m.code, 0x48, 0x83, 0x38, 0)
	cond(0x84, resolvedOld)
	jump(resolveError)
	bind(resolvedOld)
	m.code = append(m.code, 0x4c, 0x8b, 0x60, 8, 0x4c, 0x89, 0xf7)
	call(m.fsAbsolutePathLabel)
	m.code = append(m.code, 0x48, 0x83, 0x38, 0)
	cond(0x84, resolvedNew)
	jump(resolveError)
	bind(resolvedNew)
	m.code = append(m.code, 0x4c, 0x8b, 0x70, 8,
		0x48, 0x81, 0xec, 0, 0x22, 0, 0) // 8704 bytes for paths and stat results
	// Copy the two length-prefixed paths to NUL-terminated buffers.
	for index := 0; index < 2; index++ {
		if index == 0 {
			m.code = append(m.code, 0x49, 0x8b, 0x0c, 0x24)
		} else {
			m.code = append(m.code, 0x49, 0x8b, 0x0e)
		}
		m.code = append(m.code, 0x48, 0x81, 0xf9, 0, 0x10, 0, 0)
		cond(0x83, tooLong)
		if index == 0 {
			m.code = append(m.code, 0x49, 0x8d, 0x74, 0x24, 8, 0x48, 0x89, 0xe7)
		} else {
			m.code = append(m.code, 0x49, 0x8d, 0x76, 8, 0x48, 0x8d, 0xbc, 0x24, 0, 0x10, 0, 0)
		}
		m.code = append(m.code, 0xf3, 0xa4, 0xc6, 0x07, 0)
	}
	// lstat(newpath). A symlink to a directory does not count as a directory.
	m.code = append(m.code, 0x48, 0x8d, 0xbc, 0x24, 0, 0x10, 0, 0,
		0x48, 0x8d, 0xb4, 0x24, 0, 0x20, 0, 0, 0xb8, 6, 0, 0, 0, 0x0f, 0x05, 0x48, 0x85, 0xc0)
	cond(0x88, rename)
	m.code = append(m.code, 0x8b, 0x84, 0x24, 0x18, 0x20, 0, 0, 0x25, 0, 0xf0, 0, 0, 0x3d, 0, 0x40, 0, 0)
	cond(0x85, rename)
	// lstat(oldpath), giving its error priority if both paths are invalid.
	m.code = append(m.code, 0x48, 0x89, 0xe7, 0x48, 0x8d, 0xb4, 0x24, 0xa0, 0x20, 0, 0,
		0xb8, 6, 0, 0, 0, 0x0f, 0x05, 0x48, 0x85, 0xc0)
	cond(0x88, oldStatFailed)
	// Equal path strings always produce EEXIST for a directory.
	m.code = append(m.code, 0x49, 0x8b, 0x0c, 0x24, 0x49, 0x3b, 0x0e)
	cond(0x85, different)
	m.code = append(m.code, 0x48, 0x89, 0xe6, 0x48, 0x8d, 0xbc, 0x24, 0, 0x10, 0, 0, 0xf3, 0xa6)
	cond(0x84, exists)
	bind(different)
	// Compare device and inode to handle two names for the same directory.
	for _, offset := range []byte{0, 8} {
		m.code = append(m.code, 0x48, 0x8b, 0x84, 0x24, offset, 0x20, 0, 0,
			0x48, 0x3b, 0x84, 0x24, offset+0xa0, 0x20, 0, 0)
		cond(0x85, exists)
	}
	bind(rename)
	// Retry rename on EINTR.
	retry := m.newLabel()
	bind(retry)
	m.code = append(m.code, 0x48, 0x89, 0xe7, 0x48, 0x8d, 0xb4, 0x24, 0, 0x10, 0, 0,
		0xb8, 82, 0, 0, 0, 0x0f, 0x05, 0x48, 0x83, 0xf8, 0xfc)
	cond(0x84, retry)
	m.code = append(m.code, 0x48, 0x85, 0xc0)
	cond(0x89, success)
	bind(oldStatFailed)
	m.code = append(m.code, 0x48, 0xf7, 0xd8, 0x49, 0x89, 0xc5)
	jump(failed)
	bind(exists)
	m.code = append(m.code, 0x41, 0xbd, 17, 0, 0, 0)
	jump(failed)
	bind(tooLong)
	m.code = append(m.code, 0x41, 0xbd, 36, 0, 0, 0)
	bind(failed)
	m.code = append(m.code, 0x48, 0x81, 0xc4, 0, 0x22, 0, 0)
	// LinkError prints both paths separated by a space.
	m.emitStringAddress(" ")
	m.code = append(m.code, 0x48, 0x89, 0xc6, 0x4c, 0x89, 0xe7)
	call(m.stringConcatLabel)
	m.code = append(m.code, 0x48, 0x89, 0xc7, 0x4c, 0x89, 0xf6)
	call(m.stringConcatLabel)
	m.code = append(m.code, 0x49, 0x89, 0xc4)
	m.emitStringAddress("rename ")
	m.code = append(m.code, 0x48, 0x89, 0xc7)
	call(m.fsPathErrorLabel)
	jump(resolveError)
	bind(success)
	m.code = append(m.code, 0x48, 0x81, 0xc4, 0, 0x22, 0, 0, 0x31, 0xc0)
	if err := m.emitBoxCall(0); err != nil {
		return err
	}
	bind(resolveError)
	m.code = append(m.code, 0x41, 0x5e, 0x41, 0x5d, 0x41, 0x5c, 0x5b, 0xc3)
	return emitErr
}
