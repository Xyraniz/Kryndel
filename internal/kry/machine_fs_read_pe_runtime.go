// Bounded file reads for the direct PE backend.
package kry

func (m *directMachine) emitWindowsFSReadRuntime() error {
	if err := m.bind(m.fsReadTextLabel); err != nil {
		return err
	}
	worker, failed, limit, invalid, success, done := m.newLabel(), m.newLabel(), m.newLabel(), m.newLabel(), m.newLabel(), m.newLabel()
	ioError := m.newLabel()
	m.code = append(m.code, 0x41, 0x54, 0x48, 0x83, 0xec, 72)
	for index, imported := range []int{
		peImportGetProcessHeap, peImportHeapAlloc, peImportHeapFree, peImportMultiByteToWideChar,
		peImportCreateFileW, peImportGetFullPathNameW, peImportReadFile, peImportHeapReAlloc, peImportCloseHandle,
	} {
		m.code = append(m.code, 0x48, 0x8b, 0x05)
		displacement := len(m.code)
		m.code = append(m.code, 0, 0, 0, 0)
		m.peImportRefs = append(m.peImportRefs, peImportRef{displacement: displacement, instructionEnd: len(m.code), importIndex: imported})
		m.code = append(m.code, 0x48, 0x89, 0x44, 0x24, byte(index*8))
	}
	m.code = append(m.code, 0x49, 0x89, 0xe4)
	m.emitMoveImmediate(uint64(m.fsReadLimit))
	m.code = append(m.code, 0x48, 0x89, 0xc2, 0xe8)
	if err := m.emitLabelDisplacement(worker); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x83, 0xc4, 72, 0x41, 0x5c, 0x48, 0x83, 0xfa, 0xfd)
	if err := m.emitConditionalJump(0x84, m.trapLabel); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x83, 0xfa, 0xfe)
	if err := m.emitConditionalJump(0x84, limit); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x85, 0xd2)
	if err := m.emitConditionalJump(0x85, failed); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x85, 0xf6)
	if err := m.emitConditionalJump(0x85, success); err != nil {
		return err
	}
	if err := m.bind(success); err != nil {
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
	m.code = append(m.code, 0x48, 0x83, 0xfa, 0xfc)
	if err := m.emitConditionalJump(0x85, ioError); err != nil {
		return err
	}
	m.emitStringAddress("file is not valid UTF-8")
	if err := m.emitJump(invalid); err != nil {
		return err
	}
	if err := m.bind(ioError); err != nil {
		return err
	}
	bytesError := m.newLabel()
	m.code = append(m.code, 0x48, 0x85, 0xf6)
	if err := m.emitConditionalJump(0x85, bytesError); err != nil {
		return err
	}
	m.emitStringAddress("fs_read_text failed")
	if err := m.emitJump(invalid); err != nil {
		return err
	}
	if err := m.bind(bytesError); err != nil {
		return err
	}
	m.emitStringAddress("fs_read_bytes failed")
	if err := m.emitJump(invalid); err != nil {
		return err
	}
	if err := m.bind(limit); err != nil {
		return err
	}
	m.emitStringAddress("file exceeds configured input limit")
	if err := m.emitJump(invalid); err != nil {
		return err
	}
	if err := m.bind(invalid); err != nil {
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
	m.code = append(m.code, fsReadWindowsMachineCode[:]...)
	return nil
}
