package kry

// Write through an exclusive temporary file in the destination directory.
// The final rename keeps a failed write from truncating the destination.
func (m *directMachine) emitAtomicFSWriteRuntime() error {
	if err := m.bind(m.fsWriteBytesLabel); err != nil {
		return err
	}
	invalid := m.newLabel()
	mkdirLoop, nextDir, dirsDone := m.newLabel(), m.newLabel(), m.newLabel()
	checkMissing, create := m.newLabel(), m.newLabel()
	findParent, parentReady := m.newLabel(), m.newLabel()
	hexLoop, digit := m.newLabel(), m.newLabel()
	writeLoop, writeDone, writeRetry := m.newLabel(), m.newLabel(), m.newLabel()
	closeFail, unlinkFail, failed := m.newLabel(), m.newLabel(), m.newLabel()
	bytesError, errorReady, finish := m.newLabel(), m.newLabel(), m.newLabel()
	symlinkDenied := m.newLabel()
	m.code = append(m.code,
		0x41, 0x54, 0x41, 0x55, 0x41, 0x56, 0x41, 0x57, 0x53, 0x55, 0x52,
		0x49, 0x89, 0xfc, 0x49, 0x89, 0xf5, // r12=path, r13=data, saved rdx=kind
		0x48, 0x81, 0xec, 0xa0, 0x20, 0, 0, // two path buffers and stat
		0x4d, 0x8b, 0x34, 0x24, // r14=path length
		0x49, 0x81, 0xfe, 0xa0, 0x0f, 0, 0, // at most 4000 bytes
	)
	if err := m.emitConditionalJump(0x87, failed); err != nil {
		return err
	}
	if err := m.emitFSWritePath(invalid); err != nil {
		return err
	}
	m.code = append(m.code, 0xbb, 1, 0, 0, 0)
	if err := m.bind(mkdirLoop); err != nil {
		return err
	}
	m.code = append(m.code, 0x4c, 0x39, 0xf3)
	if err := m.emitConditionalJump(0x83, dirsDone); err != nil {
		return err
	}
	m.code = append(m.code, 0x80, 0x3c, 0x1c, 0x2f)
	if err := m.emitConditionalJump(0x85, nextDir); err != nil {
		return err
	}
	m.code = append(m.code, 0x80, 0x7c, 0x1c, 0xff, 0x2f)
	if err := m.emitConditionalJump(0x84, nextDir); err != nil {
		return err
	}
	m.code = append(m.code,
		0xc6, 0x04, 0x1c, 0, 0x48, 0x89, 0xe7,
		0xbe, 0xed, 1, 0, 0, 0xb8, 0x53, 0, 0, 0, 0x0f, 0x05, // mkdir
		0xc6, 0x04, 0x1c, 0x2f, 0x48, 0x85, 0xc0,
	)
	if err := m.emitConditionalJump(0x89, nextDir); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x83, 0xf8, 0xef) // EEXIST
	if err := m.emitConditionalJump(0x85, failed); err != nil {
		return err
	}
	if err := m.bind(nextDir); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0xff, 0xc3)
	if err := m.emitJump(mkdirLoop); err != nil {
		return err
	}
	if err := m.bind(dirsDone); err != nil {
		return err
	}
	// lstat the destination and reject a symlink.
	m.code = append(m.code,
		0x48, 0x89, 0xe7, 0x48, 0x8d, 0xb4, 0x24, 0, 0x20, 0, 0,
		0xb8, 6, 0, 0, 0, 0x0f, 0x05, 0x48, 0x85, 0xc0,
	)
	if err := m.emitConditionalJump(0x88, checkMissing); err != nil {
		return err
	}
	m.code = append(m.code, 0x8b, 0x84, 0x24, 0x18, 0x20, 0, 0, 0x25, 0, 0xf0, 0, 0, 0x3d, 0, 0xa0, 0, 0)
	if err := m.emitConditionalJump(0x84, symlinkDenied); err != nil {
		return err
	}
	if err := m.emitJump(create); err != nil {
		return err
	}
	if err := m.bind(checkMissing); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x83, 0xf8, 0xfe)
	if err := m.emitConditionalJump(0x85, failed); err != nil {
		return err
	}
	if err := m.bind(create); err != nil {
		return err
	}
	m.code = append(m.code, 0x4c, 0x89, 0xf1) // rcx=path length
	if err := m.bind(findParent); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x85, 0xc9)
	if err := m.emitConditionalJump(0x84, parentReady); err != nil {
		return err
	}
	m.code = append(m.code, 0x80, 0x7c, 0x0c, 0xff, 0x2f)
	if err := m.emitConditionalJump(0x84, parentReady); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0xff, 0xc9)
	if err := m.emitJump(findParent); err != nil {
		return err
	}
	if err := m.bind(parentReady); err != nil {
		return err
	}
	m.code = append(m.code,
		0x4c, 0x8d, 0xbc, 0x24, 0, 0x10, 0, 0, // r15=temp path
		0x4c, 0x89, 0xff, 0x48, 0x89, 0xe6, 0xf3, 0xa4,
	)
	for _, character := range []byte(".kryndel-write-") {
		m.code = append(m.code, 0xc6, 0x07, character, 0x48, 0xff, 0xc7)
	}
	// Preserve the end of the temporary name while getrandom uses RDI.
	m.code = append(m.code, 0x48, 0x89, 0xfd)
	// Use a random suffix so concurrent writers do not share a temporary path.
	m.code = append(m.code,
		0x48, 0x8d, 0xbc, 0x24, 0, 0x20, 0, 0, 0xbe, 8, 0, 0, 0,
		0x31, 0xd2, 0xb8, 0x3e, 1, 0, 0, 0x0f, 0x05, 0x48, 0x83, 0xf8, 8,
	)
	if err := m.emitConditionalJump(0x85, failed); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x89, 0xef) // restore the suffix destination
	m.code = append(m.code, 0x48, 0x8b, 0x9c, 0x24, 0, 0x20, 0, 0, 0xb9, 16, 0, 0, 0)
	if err := m.bind(hexLoop); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0xc1, 0xc3, 4, 0x48, 0x89, 0xd8, 0x83, 0xe0, 15, 0x3c, 9)
	if err := m.emitConditionalJump(0x86, digit); err != nil {
		return err
	}
	m.code = append(m.code, 0x04, 39)
	if err := m.bind(digit); err != nil {
		return err
	}
	m.code = append(m.code, 0x04, 48, 0xaa, 0xff, 0xc9)
	if err := m.emitConditionalJump(0x85, hexLoop); err != nil {
		return err
	}
	m.code = append(m.code,
		0xc6, 0x07, 0, 0x4c, 0x89, 0xff,
		0xbe, 0xc1, 0, 2, 0, 0xba, 0x80, 1, 0, 0, 0xb8, 2, 0, 0, 0, 0x0f, 0x05,
		0x48, 0x85, 0xc0,
	)
	if err := m.emitConditionalJump(0x88, failed); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x89, 0xc3, 0x31, 0xed) // fd and offset
	copyStream := m.newLabel()
	if m.fsCopyFileUsed {
		m.code = append(m.code, 0x48, 0x83, 0xbc, 0x24, 0xa0, 0x20, 0, 0, 2)
		if err := m.emitConditionalJump(0x84, copyStream); err != nil {
			return err
		}
	}
	if err := m.bind(writeLoop); err != nil {
		return err
	}
	m.code = append(m.code, 0x49, 0x3b, 0x6d, 0)
	if err := m.emitConditionalJump(0x83, writeDone); err != nil {
		return err
	}
	m.code = append(m.code,
		0x48, 0x89, 0xdf, 0x49, 0x8d, 0x74, 0x2d, 0x08,
		0x49, 0x8b, 0x55, 0, 0x48, 0x29, 0xea, 0xb8, 1, 0, 0, 0, 0x0f, 0x05,
		0x48, 0x83, 0xf8, 0xfc,
	)
	if err := m.emitConditionalJump(0x84, writeRetry); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x85, 0xc0)
	if err := m.emitConditionalJump(0x8e, closeFail); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x01, 0xc5)
	if err := m.bind(writeRetry); err != nil {
		return err
	}
	if err := m.emitJump(writeLoop); err != nil {
		return err
	}
	if m.fsCopyFileUsed {
		if err := m.bind(copyStream); err != nil {
			return err
		}
		if err := m.emitLabelCall(m.fsCopyStreamLabel); err != nil {
			return err
		}
		m.code = append(m.code, 0x48, 0x85, 0xc0)
		if err := m.emitConditionalJump(0x85, closeFail); err != nil {
			return err
		}
	}
	if err := m.bind(writeDone); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x89, 0xdf, 0xb8, 74, 0, 0, 0, 0x0f, 0x05, 0x48, 0x85, 0xc0)
	if err := m.emitConditionalJump(0x88, closeFail); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x89, 0xdf, 0xb8, 3, 0, 0, 0, 0x0f, 0x05, 0x48, 0x85, 0xc0)
	if err := m.emitConditionalJump(0x88, unlinkFail); err != nil {
		return err
	}
	m.code = append(m.code, 0x4c, 0x89, 0xff, 0x48, 0x89, 0xe6, 0xb8, 82, 0, 0, 0, 0x0f, 0x05, 0x48, 0x85, 0xc0)
	if err := m.emitConditionalJump(0x88, unlinkFail); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x81, 0xc4, 0xa8, 0x20, 0, 0, 0x5d, 0x5b, 0x41, 0x5f, 0x41, 0x5e, 0x41, 0x5d, 0x41, 0x5c)
	m.emitMoveImmediate(0)
	if err := m.emitBoxCall(0); err != nil {
		return err
	}
	m.code = append(m.code, 0xc3)
	if err := m.bind(closeFail); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x89, 0xdf, 0xb8, 3, 0, 0, 0, 0x0f, 0x05)
	if err := m.bind(unlinkFail); err != nil {
		return err
	}
	m.code = append(m.code, 0x4c, 0x89, 0xff, 0xb8, 87, 0, 0, 0, 0x0f, 0x05)
	if err := m.emitJump(failed); err != nil {
		return err
	}
	if err := m.bind(symlinkDenied); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x81, 0xc4, 0xa8, 0x20, 0, 0, 0x5d, 0x5b, 0x41, 0x5f, 0x41, 0x5e, 0x41, 0x5d, 0x41, 0x5c)
	m.emitStringAddress("path denied by sandbox")
	if err := m.emitJump(finish); err != nil {
		return err
	}
	if err := m.bind(invalid); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x81, 0xc4, 0xa8, 0x20, 0, 0, 0x5d, 0x5b, 0x41, 0x5f, 0x41, 0x5e, 0x41, 0x5d, 0x41, 0x5c)
	m.emitStringAddress("path contains NUL")
	if err := m.emitJump(finish); err != nil {
		return err
	}
	if err := m.bind(failed); err != nil {
		return err
	}
	m.code = append(m.code,
		0x4c, 0x8b, 0x94, 0x24, 0xa0, 0x20, 0, 0, // saved kind
		0x48, 0x81, 0xc4, 0xa8, 0x20, 0, 0, 0x5d, 0x5b, 0x41, 0x5f, 0x41, 0x5e, 0x41, 0x5d, 0x41, 0x5c,
		0x4d, 0x85, 0xd2,
	)
	if m.fsCopyFileUsed {
		copyError := m.newLabel()
		m.code = append(m.code, 0x49, 0x83, 0xfa, 2)
		if err := m.emitConditionalJump(0x85, copyError); err != nil {
			return err
		}
		m.emitStringAddress("fs_copy_file failed")
		if err := m.emitJump(errorReady); err != nil {
			return err
		}
		if err := m.bind(copyError); err != nil {
			return err
		}
		m.code = append(m.code, 0x4d, 0x85, 0xd2)
	}
	if err := m.emitConditionalJump(0x84, bytesError); err != nil {
		return err
	}
	m.emitStringAddress("fs_write_text failed")
	if err := m.emitJump(errorReady); err != nil {
		return err
	}
	if err := m.bind(bytesError); err != nil {
		return err
	}
	m.emitStringAddress("fs_write_bytes failed")
	if err := m.bind(errorReady); err != nil {
		return err
	}
	if err := m.bind(finish); err != nil {
		return err
	}
	if err := m.emitBoxCall(1); err != nil {
		return err
	}
	m.code = append(m.code, 0xc3)
	return nil
}
