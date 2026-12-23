// Windows filesystem metadata for the direct PE backend.
package kry

func (m *directMachine) emitWindowsFSStatRuntime() error {
	if err := m.bind(m.fsStatLabel); err != nil {
		return err
	}
	worker, numeric, failed, modified, done, predicate := m.newLabel(), m.newLabel(), m.newLabel(), m.newLabel(), m.newLabel(), m.newLabel()
	m.code = append(m.code, 0x41, 0x54, 0x48, 0x83, 0xec, 80)
	for index, imported := range []int{
		peImportGetProcessHeap, peImportHeapAlloc, peImportHeapFree, peImportMultiByteToWideChar,
		peImportGetFullPathNameW, peImportGetFileAttributesW, peImportCreateFileW, peImportGetFileInformationByHandle,
		peImportCloseHandle, peImportGetLastError,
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
	m.code = append(m.code, 0x48, 0x83, 0xfe, fsStatExists)
	if err := m.emitConditionalJump(0x84, predicate); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x83, 0xfe, fsStatSize)
	if err := m.emitConditionalJump(0x83, numeric); err != nil {
		return err
	}
	if err := m.bind(predicate); err != nil {
		return err
	}
	// Predicates return the status sentinel for fs_exists errors.
	m.code = append(m.code, 0x48, 0x85, 0xd2)
	if err := m.emitConditionalJump(0x84, done); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x89, 0xd0)
	if err := m.emitJump(done); err != nil {
		return err
	}
	if err := m.bind(numeric); err != nil {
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
	m.code = append(m.code, 0x48, 0x83, 0xfe, fsStatModified)
	if err := m.emitConditionalJump(0x84, modified); err != nil {
		return err
	}
	m.emitStringAddress("fs_file_size failed")
	boxed := m.newLabel()
	if err := m.emitJump(boxed); err != nil {
		return err
	}
	if err := m.bind(modified); err != nil {
		return err
	}
	m.emitStringAddress("fs_file_modified_time failed")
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
	m.code = append(m.code, fsStatWindowsMachineCode[:]...)
	return nil
}
