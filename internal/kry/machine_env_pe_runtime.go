// Windows environment lookup uses a position-independent worker. Its import
// table lives on the stack, and all temporary UTF-16 buffers are released.
package kry

func (m *directMachine) emitWindowsEnvGetRuntime() error {
	if err := m.bind(m.envGetLabel); err != nil {
		return err
	}
	worker, done := m.newLabel(), m.newLabel()
	m.code = append(m.code, 0x41, 0x54, 0x48, 0x83, 0xec, 64) // save r12, reserve import table
	for index, imported := range []int{
		peImportGetProcessHeap, peImportHeapAlloc, peImportHeapFree,
		peImportMultiByteToWideChar, peImportWideCharToMultiByte,
		peImportGetEnvironmentVariableW, peImportSetLastError, peImportGetLastError,
	} {
		m.code = append(m.code, 0x48, 0x8b, 0x05) // mov rax, [rip+IAT]
		displacement := len(m.code)
		m.code = append(m.code, 0, 0, 0, 0)
		m.peImportRefs = append(m.peImportRefs, peImportRef{displacement: displacement, instructionEnd: len(m.code), importIndex: imported})
		m.code = append(m.code, 0x48, 0x89, 0x44, 0x24, byte(index*8))
	}
	m.code = append(m.code, 0x49, 0x89, 0xe4, 0xe8) // r12=table, call worker
	if err := m.emitLabelDisplacement(worker); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x83, 0xc4, 64, 0x41, 0x5c, 0x48, 0x83, 0xf8, 0xfd)
	if err := m.emitConditionalJump(0x84, m.trapLabel); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x85, 0xc0)
	if err := m.emitConditionalJump(0x8e, done); err != nil { // zero or error sentinel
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
	m.code = append(m.code, envWindowsMachineCode[:]...)
	return nil
}
