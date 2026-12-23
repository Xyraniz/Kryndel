// Atomic file writes and streaming copies for the direct PE backend.
package kry

func (m *directMachine) emitWindowsFSWriteRuntime() error {
	copyError, bytesError := m.newLabel(), m.newLabel()
	common, worker, failed, invalid, denied, boxed, done := m.newLabel(), m.newLabel(), m.newLabel(), m.newLabel(), m.newLabel(), m.newLabel(), m.newLabel()

	if err := m.bind(m.fsWriteBytesLabel); err != nil {
		return err
	}
	if err := m.emitJump(common); err != nil {
		return err
	}
	if err := m.bind(m.fsCopyFileLabel); err != nil {
		return err
	}
	if err := m.bind(common); err != nil {
		return err
	}
	// Preserve the mode across Win32 calls and build the worker's import table.
	m.code = append(m.code, 0x52, 0x41, 0x54, 0x48, 0x81, 0xec, 0x80, 0, 0, 0)
	for index, imported := range []int{
		peImportGetProcessHeap, peImportHeapAlloc, peImportHeapFree, peImportMultiByteToWideChar,
		peImportGetFullPathNameW, peImportCreateDirectoryW, peImportGetFileAttributesW, peImportGetLastError,
		peImportCreateFileW, peImportReadFile, peImportWriteFile, peImportFlushFileBuffers,
		peImportCloseHandle, peImportMoveFileExW, peImportDeleteFileW, peImportBCryptGenRandom,
	} {
		m.code = append(m.code, 0x48, 0x8b, 0x05)
		displacement := len(m.code)
		m.code = append(m.code, 0, 0, 0, 0)
		m.peImportRefs = append(m.peImportRefs, peImportRef{displacement: displacement, instructionEnd: len(m.code), importIndex: imported})
		m.code = append(m.code, 0x48, 0x89, 0x44, 0x24, byte(index*8))
	}
	m.code = append(m.code, 0x49, 0x89, 0xe4, 0xe8)
	if err := m.emitLabelDisplacement(worker); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x81, 0xc4, 0x80, 0, 0, 0, 0x41, 0x5c, 0x5a)
	m.code = append(m.code, 0x48, 0x83, 0xf8, 0xfd)
	if err := m.emitConditionalJump(0x84, m.trapLabel); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x85, 0xc0)
	if err := m.emitConditionalJump(0x85, failed); err != nil {
		return err
	}
	if err := m.emitBoxCall(0); err != nil {
		return err
	}
	if err := m.emitJump(done); err != nil {
		return err
	}
	if err := m.bind(failed); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x83, 0xf8, 0xfc)
	if err := m.emitConditionalJump(0x84, invalid); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x83, 0xf8, 0xfb)
	if err := m.emitConditionalJump(0x84, denied); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x83, 0xfa, 0x02)
	if err := m.emitConditionalJump(0x84, copyError); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x83, 0xfa, 0x01)
	if err := m.emitConditionalJump(0x84, bytesError); err != nil {
		return err
	}
	m.emitStringAddress("fs_write_text failed")
	if err := m.emitJump(boxed); err != nil {
		return err
	}
	if err := m.bind(bytesError); err != nil {
		return err
	}
	m.emitStringAddress("fs_write_bytes failed")
	if err := m.emitJump(boxed); err != nil {
		return err
	}
	if err := m.bind(copyError); err != nil {
		return err
	}
	m.emitStringAddress("fs_copy_file failed")
	if err := m.emitJump(boxed); err != nil {
		return err
	}
	if err := m.bind(invalid); err != nil {
		return err
	}
	m.emitStringAddress("invalid UTF-8")
	if err := m.emitJump(boxed); err != nil {
		return err
	}
	if err := m.bind(denied); err != nil {
		return err
	}
	m.emitStringAddress("path denied by sandbox")
	if err := m.bind(boxed); err != nil {
		return err
	}
	if err := m.emitBoxCall(1); err != nil {
		return err
	}
	if err := m.bind(done); err != nil {
		return err
	}
	m.code = append(m.code, 0xc3)
	if err := m.bind(worker); err != nil {
		return err
	}
	m.code = append(m.code, fsWriteWindowsMachineCode[:]...)
	return nil
}
