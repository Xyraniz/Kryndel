// Yield the current native thread to the operating system scheduler.
package kry

func (m *directMachine) emitYieldNow() error {
	if m.windowsABI {
		frame := 32 + (16-m.windowsStackDepth%16)%16
		m.code = append(m.code, 0x48, 0x83, 0xec, byte(frame))
		m.emitPEImportedCall(peImportSwitchToThread)
		m.code = append(m.code, 0x48, 0x83, 0xc4, byte(frame))
	} else {
		m.code = append(m.code, 0xb8, 24, 0, 0, 0, 0x0f, 0x05)
	}
	m.code = append(m.code, 0x31, 0xc0)
	return nil
}
