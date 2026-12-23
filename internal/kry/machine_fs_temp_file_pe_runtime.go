// Securely create a unique temporary file in the Windows temporary directory.
package kry

func (m *directMachine) emitWindowsTempFileRuntime() error {
	if err := m.bind(m.fsTempFileLabel); err != nil {
		return err
	}
	worker, failed, done := m.newLabel(), m.newLabel(), m.newLabel()
	m.code = append(m.code, 0x57) // preserve prefix while obtaining the temporary directory
	m.windowsStackDepth += 8
	if err := m.emitLabelCall(m.fsTempDirLabel); err != nil {
		return err
	}
	m.windowsStackDepth -= 8
	m.code = append(m.code, 0x48, 0x89, 0xc7, 0x5e, 0x41, 0x54, 0x48, 0x83, 0xec, 80)
	for index, imported := range []int{
		peImportGetProcessHeap, peImportHeapAlloc, peImportHeapFree, peImportMultiByteToWideChar,
		peImportGetFullPathNameW, peImportBCryptGenRandom, peImportCreateFileW, peImportCloseHandle,
		peImportGetLastError, peImportDeleteFileW,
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
	m.code = append(m.code, 0x48, 0x83, 0xc4, 80, 0x41, 0x5c, 0x48, 0x83, 0xfa, 0xfd)
	if err := m.emitConditionalJump(0x84, m.trapLabel); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x85, 0xd2)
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
	m.emitStringAddress("fs_temp_file failed")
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
	m.code = append(m.code, fsTempFileWindowsMachineCode[:]...)
	return nil
}
