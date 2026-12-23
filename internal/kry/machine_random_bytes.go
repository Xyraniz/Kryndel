package kry

func (m *directMachine) emitRandomBytesRuntime() error {
	if err := m.bind(m.randomBytesLabel); err != nil {
		return err
	}
	loop, retry, ready := m.newLabel(), m.newLabel(), m.newLabel()
	invalid, failed, cleanupError := m.newLabel(), m.newLabel(), m.newLabel()
	m.code = append(m.code,
		0x41, 0x54, 0x41, 0x55, 0x48, 0x81, 0xec, 0, 4, 0, 0,
		0x49, 0x89, 0xfc, 0x45, 0x31, 0xed, // r12=length, r13=written
		0x49, 0x83, 0xfc, 1,
	)
	if err := m.emitConditionalJump(0x8c, invalid); err != nil {
		return err
	}
	m.code = append(m.code, 0x49, 0x81, 0xfc, 0, 4, 0, 0)
	if err := m.emitConditionalJump(0x8f, invalid); err != nil {
		return err
	}
	if err := m.bind(loop); err != nil {
		return err
	}
	m.code = append(m.code, 0x4d, 0x39, 0xe5)
	if err := m.emitConditionalJump(0x83, ready); err != nil {
		return err
	}
	m.code = append(m.code,
		0x4a, 0x8d, 0x3c, 0x2c, 0x4c, 0x89, 0xe6, 0x4c, 0x29, 0xee,
		0x31, 0xd2, 0xb8, 0x3e, 1, 0, 0, 0x0f, 0x05, 0x48, 0x83, 0xf8, 0xfc,
	)
	if err := m.emitConditionalJump(0x84, retry); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x85, 0xc0)
	if err := m.emitConditionalJump(0x8e, failed); err != nil {
		return err
	}
	m.code = append(m.code, 0x49, 0x01, 0xc5)
	if err := m.bind(retry); err != nil {
		return err
	}
	if err := m.emitJump(loop); err != nil {
		return err
	}
	if err := m.bind(ready); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x89, 0xe7, 0x4c, 0x89, 0xe6)
	if err := m.emitLabelCall(m.stringAllocLabel); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x81, 0xc4, 0, 4, 0, 0, 0x41, 0x5d, 0x41, 0x5c)
	if err := m.emitBoxCall(0); err != nil {
		return err
	}
	m.code = append(m.code, 0xc3)
	if err := m.bind(invalid); err != nil {
		return err
	}
	m.emitStringAddress("random bytes length must be between 1 and 1024")
	if err := m.emitJump(cleanupError); err != nil {
		return err
	}
	if err := m.bind(failed); err != nil {
		return err
	}
	m.emitStringAddress("crypto_random_bytes failed")
	if err := m.bind(cleanupError); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x81, 0xc4, 0, 4, 0, 0, 0x41, 0x5d, 0x41, 0x5c)
	if err := m.emitBoxCall(1); err != nil {
		return err
	}
	m.code = append(m.code, 0xc3)
	return nil
}
