package kry

const (
	fsStatIsFile = iota
	fsStatIsDir
	fsStatSize
	fsStatModified
	fsStatExists
)

// The Linux amd64 stat structure stores st_mode at 24, st_size at 48,
// and st_mtim.tv_sec at 88. The existence check uses lstat.
func (m *directMachine) emitFSStatRuntime() error {
	if err := m.bind(m.fsStatLabel); err != nil {
		return err
	}
	scan, pathReady, failed := m.newLabel(), m.newLabel(), m.newLabel()
	numeric, size, numberReady := m.newLabel(), m.newLabel(), m.newLabel()
	file, booleanReady, booleanFailure := m.newLabel(), m.newLabel(), m.newLabel()
	sizeError, errorReady, cleanup := m.newLabel(), m.newLabel(), m.newLabel()
	invalidPath, emptyPath, statCall := m.newLabel(), m.newLabel(), m.newLabel()
	lstat, statDone, notExists, otherFailure := m.newLabel(), m.newLabel(), m.newLabel(), m.newLabel()
	m.code = append(m.code,
		0x41, 0x54, 0x41, 0x55, 0x53, 0x55, // save r12, r13, rbx, rbp
		0x49, 0x89, 0xfc, 0x49, 0x89, 0xf5, // path and operation
		0x49, 0x8d, 0x7c, 0x24, 0x08, 0x49, 0x8b, 0x34, 0x24,
	)
	if err := m.emitLabelCall(m.stringAllocLabel); err != nil {
		return err
	}
	m.code = append(m.code,
		0x48, 0x81, 0xec, 0x90, 0, 0, 0, // stat buffer
		0x49, 0x89, 0xc0, 0x4d, 0x8b, 0x08, 0x31, 0xd2,
	)
	if err := m.bind(scan); err != nil {
		return err
	}
	m.code = append(m.code, 0x4c, 0x39, 0xca)
	if err := m.emitConditionalJump(0x83, pathReady); err != nil {
		return err
	}
	m.code = append(m.code, 0x41, 0x80, 0x7c, 0x10, 0x08, 0)
	if err := m.emitConditionalJump(0x84, invalidPath); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0xff, 0xc2)
	if err := m.emitJump(scan); err != nil {
		return err
	}
	if err := m.bind(pathReady); err != nil {
		return err
	}
	m.code = append(m.code, 0x4d, 0x85, 0xc9) // empty paths resolve to the current directory
	if err := m.emitConditionalJump(0x84, emptyPath); err != nil {
		return err
	}
	m.code = append(m.code,
		0x41, 0xc6, 0x44, 0x10, 0x08, 0,
		0x49, 0x8d, 0x78, 0x08,
	)
	if err := m.emitJump(statCall); err != nil {
		return err
	}
	if err := m.bind(emptyPath); err != nil {
		return err
	}
	m.code = append(m.code, 0x66, 0xc7, 0x04, 0x24, 0x2e, 0, 0x48, 0x89, 0xe7)
	if err := m.bind(statCall); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x89, 0xe6, 0x49, 0x83, 0xfd, fsStatExists)
	if err := m.emitConditionalJump(0x84, lstat); err != nil {
		return err
	}
	m.code = append(m.code, 0xb8, 0x04, 0, 0, 0)
	if err := m.emitJump(statDone); err != nil {
		return err
	}
	if err := m.bind(lstat); err != nil {
		return err
	}
	m.code = append(m.code, 0xb8, 0x06, 0, 0, 0)
	if err := m.bind(statDone); err != nil {
		return err
	}
	m.code = append(m.code, 0x0f, 0x05, 0x48, 0x85, 0xc0)
	if err := m.emitConditionalJump(0x88, failed); err != nil {
		return err
	}
	m.code = append(m.code, 0x49, 0x83, 0xfd, fsStatExists)
	if err := m.emitConditionalJump(0x85, notExists); err != nil {
		return err
	}
	m.emitMoveImmediate(1)
	if err := m.emitJump(cleanup); err != nil {
		return err
	}
	// Continue with the remaining operations after handling lstat.
	if err := m.bind(notExists); err != nil {
		return err
	}
	m.code = append(m.code, 0x49, 0x83, 0xfd, 0x02)
	if err := m.emitConditionalJump(0x83, numeric); err != nil {
		return err
	}
	m.code = append(m.code, 0x8b, 0x44, 0x24, 0x18, 0x25, 0x00, 0xf0, 0, 0, 0x3d, 0x00, 0x40, 0, 0)
	if err := m.emitConditionalJump(0x85, file); err != nil {
		return err
	}
	m.code = append(m.code, 0x4c, 0x89, 0xe8) // directory = operation
	if err := m.emitJump(booleanReady); err != nil {
		return err
	}
	if err := m.bind(file); err != nil {
		return err
	}
	m.code = append(m.code, 0x4c, 0x89, 0xe8) // file = 1 - operation
	m.code = append(m.code, 0x48, 0x83, 0xf0, 0x01)
	if err := m.bind(booleanReady); err != nil {
		return err
	}
	if err := m.emitJump(cleanup); err != nil {
		return err
	}
	if err := m.bind(numeric); err != nil {
		return err
	}
	m.code = append(m.code, 0x49, 0x83, 0xfd, 0x02)
	if err := m.emitConditionalJump(0x84, size); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x8b, 0x44, 0x24, 0x58)
	if err := m.emitJump(numberReady); err != nil {
		return err
	}
	if err := m.bind(size); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x8b, 0x44, 0x24, 0x30)
	if err := m.bind(numberReady); err != nil {
		return err
	}
	// Return an Ok result for numeric metadata.
	m.code = append(m.code, 0x48, 0x81, 0xc4, 0x90, 0, 0, 0, 0x5d, 0x5b, 0x41, 0x5d, 0x41, 0x5c)
	if err := m.emitBoxCall(0); err != nil {
		return err
	}
	m.code = append(m.code, 0xc3)
	if err := m.bind(failed); err != nil {
		return err
	}
	m.code = append(m.code, 0x49, 0x83, 0xfd, fsStatExists)
	if err := m.emitConditionalJump(0x85, otherFailure); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x83, 0xf8, 0xfe)
	if err := m.emitConditionalJump(0x84, booleanFailure); err != nil {
		return err
	}
	m.emitMoveImmediate(^uint64(1)) // filesystem error
	if err := m.emitJump(cleanup); err != nil {
		return err
	}
	if err := m.bind(invalidPath); err != nil {
		return err
	}
	m.code = append(m.code, 0x49, 0x83, 0xfd, fsStatExists)
	if err := m.emitConditionalJump(0x85, failed); err != nil {
		return err
	}
	m.emitMoveImmediate(^uint64(0)) // invalid path
	if err := m.emitJump(cleanup); err != nil {
		return err
	}
	if err := m.bind(otherFailure); err != nil {
		return err
	}
	m.code = append(m.code, 0x49, 0x83, 0xfd, 0x02)
	if err := m.emitConditionalJump(0x82, booleanFailure); err != nil {
		return err
	}
	m.code = append(m.code, 0x49, 0x83, 0xfd, 0x02)
	if err := m.emitConditionalJump(0x84, sizeError); err != nil {
		return err
	}
	m.emitStringAddress("fs_file_modified_time failed")
	if err := m.emitJump(errorReady); err != nil {
		return err
	}
	if err := m.bind(sizeError); err != nil {
		return err
	}
	m.emitStringAddress("fs_file_size failed")
	if err := m.bind(errorReady); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x81, 0xc4, 0x90, 0, 0, 0, 0x5d, 0x5b, 0x41, 0x5d, 0x41, 0x5c)
	if err := m.emitBoxCall(1); err != nil {
		return err
	}
	m.code = append(m.code, 0xc3)
	if err := m.bind(booleanFailure); err != nil {
		return err
	}
	m.emitMoveImmediate(0)
	if err := m.bind(cleanup); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x81, 0xc4, 0x90, 0, 0, 0, 0x5d, 0x5b, 0x41, 0x5d, 0x41, 0x5c, 0xc3)
	return nil
}
