// Secure random bytes from the Windows system-preferred CNG generator.
package kry

func (m *directMachine) emitWindowsRandomBytesRuntime() error {
	if err := m.bind(m.randomBytesLabel); err != nil {
		return err
	}
	worker, invalid, failed, done := m.newLabel(), m.newLabel(), m.newLabel(), m.newLabel()
	m.code = append(m.code, 0x41, 0x54, 0x48, 0x83, 0xec, 48)
	for index, imported := range []int{
		peImportGetProcessHeap, peImportHeapAlloc, peImportHeapFree,
		peImportBCryptGenRandom,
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
	m.code = append(m.code, 0x48, 0x83, 0xc4, 48, 0x41, 0x5c, 0x48, 0x83, 0xfa, 0xfd)
	if err := m.emitConditionalJump(0x84, m.trapLabel); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x83, 0xfa, 0xff)
	if err := m.emitConditionalJump(0x84, invalid); err != nil {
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
	if err := m.bind(invalid); err != nil {
		return err
	}
	m.emitStringAddress("random bytes length must be between 1 and 1024")
	boxed := m.newLabel()
	if err := m.emitJump(boxed); err != nil {
		return err
	}
	if err := m.bind(failed); err != nil {
		return err
	}
	m.emitStringAddress("cryptographic random source failed")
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
	m.code = append(m.code, randomWindowsMachineCode[:]...)
	return nil
}
