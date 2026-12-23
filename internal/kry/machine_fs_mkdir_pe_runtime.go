// Directory creation for the direct PE backend.
package kry

func (m *directMachine) emitWindowsFSMkdirRuntime() error {
	common, worker, failed, recursiveError, boxed, done := m.newLabel(), m.newLabel(), m.newLabel(), m.newLabel(), m.newLabel(), m.newLabel()
	if err := m.bind(m.fsCreateDirLabel); err != nil {
		return err
	}
	m.code = append(m.code, 0x31, 0xf6)
	if err := m.emitJump(common); err != nil {
		return err
	}
	if err := m.bind(m.fsCreateDirAllLabel); err != nil {
		return err
	}
	m.code = append(m.code, 0xbe, 1, 0, 0, 0)
	if err := m.bind(common); err != nil {
		return err
	}
	m.code = append(m.code, 0x41, 0x54, 0x48, 0x83, 0xec, 64)
	for index, imported := range []int{
		peImportGetProcessHeap, peImportHeapAlloc, peImportHeapFree, peImportMultiByteToWideChar,
		peImportGetFullPathNameW, peImportCreateDirectoryW, peImportGetFileAttributesW, peImportGetLastError,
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
	m.code = append(m.code, 0x48, 0x83, 0xc4, 64, 0x41, 0x5c, 0x48, 0x83, 0xf8, 0xfd)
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
	m.code = append(m.code, 0x48, 0x85, 0xf6)
	if err := m.emitConditionalJump(0x85, recursiveError); err != nil {
		return err
	}
	m.emitStringAddress("fs_create_dir failed")
	if err := m.emitJump(boxed); err != nil {
		return err
	}
	if err := m.bind(recursiveError); err != nil {
		return err
	}
	m.emitStringAddress("fs_create_dir_all failed")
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
	m.code = append(m.code, fsMkdirWindowsMachineCode[:]...)
	return nil
}
