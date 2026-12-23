// The direct PE backend parses the process command line with Windows quoting rules.
package kry

func (m *directMachine) emitWindowsProcessArgsRuntime() error {
	if err := m.bind(m.processArgsLabel); err != nil {
		return err
	}
	worker := m.newLabel()
	m.code = append(m.code, 0x41, 0x54, 0x48, 0x83, 0xec, 40)
	for index, imported := range []int{
		peImportGetProcessHeap, peImportHeapAlloc, peImportHeapFree,
		peImportGetCommandLineW, peImportWideCharToMultiByte,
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
	m.code = append(m.code, 0x48, 0x83, 0xc4, 40, 0x41, 0x5c, 0x48, 0x85, 0xc0)
	if err := m.emitConditionalJump(0x84, m.trapLabel); err != nil {
		return err
	}
	m.code = append(m.code, 0xc3)
	if err := m.bind(worker); err != nil {
		return err
	}
	m.code = append(m.code, processArgsWindowsMachineCode[:]...)
	return nil
}
