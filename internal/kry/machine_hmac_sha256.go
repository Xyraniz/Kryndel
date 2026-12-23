package kry

// Hash the inner and outer pads as SHA-256 prefixes. The message stays in
// its original buffer, including for large inputs.
func (m *directMachine) emitHMACSHA256Runtime() error {
	if err := m.bind(m.hmacSHA256Label); err != nil {
		return err
	}
	keyReady, padLoop, padByte, padStore := m.newLabel(), m.newLabel(), m.newLabel(), m.newLabel()
	outerLoop, outerDone := m.newLabel(), m.newLabel()
	m.code = append(m.code,
		0x41, 0x54, 0x41, 0x55, 0x53,
		0x48, 0x83, 0xec, 64,
		0x49, 0x89, 0xfc, 0x49, 0x89, 0xf5, // r12=key, r13=message
		0x49, 0x83, 0x3c, 0x24, 64,
	)
	if err := m.emitConditionalJump(0x86, keyReady); err != nil {
		return err
	}
	m.code = append(m.code, 0x4c, 0x89, 0xe7)
	if err := m.emitLabelCall(m.sha256Label); err != nil {
		return err
	}
	m.code = append(m.code, 0x49, 0x89, 0xc4)
	if err := m.bind(keyReady); err != nil {
		return err
	}
	m.code = append(m.code, 0x31, 0xdb)
	if err := m.bind(padLoop); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x83, 0xfb, 64)
	if err := m.emitConditionalJump(0x83, padByte); err != nil {
		return err
	}
	m.code = append(m.code, 0x31, 0xc0, 0x49, 0x3b, 0x1c, 0x24)
	if err := m.emitConditionalJump(0x83, padStore); err != nil {
		return err
	}
	m.code = append(m.code, 0x41, 0x8a, 0x44, 0x1c, 0x08)
	if err := m.bind(padStore); err != nil {
		return err
	}
	m.code = append(m.code, 0x34, 0x36, 0x88, 0x04, 0x1c, 0x48, 0xff, 0xc3)
	if err := m.emitJump(padLoop); err != nil {
		return err
	}
	if err := m.bind(padByte); err != nil {
		return err
	}
	m.code = append(m.code, 0x4c, 0x89, 0xef, 0x48, 0x89, 0xe6)
	if err := m.emitLabelCall(m.sha256PrefixLabel); err != nil {
		return err
	}
	m.code = append(m.code, 0x49, 0x89, 0xc5, 0x31, 0xdb)
	if err := m.bind(outerLoop); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x83, 0xfb, 64)
	if err := m.emitConditionalJump(0x83, outerDone); err != nil {
		return err
	}
	m.code = append(m.code, 0x80, 0x34, 0x1c, 0x6a, 0x48, 0xff, 0xc3)
	if err := m.emitJump(outerLoop); err != nil {
		return err
	}
	if err := m.bind(outerDone); err != nil {
		return err
	}
	m.code = append(m.code, 0x4c, 0x89, 0xef, 0x48, 0x89, 0xe6)
	if err := m.emitLabelCall(m.sha256PrefixLabel); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x83, 0xc4, 64, 0x5b, 0x41, 0x5d, 0x41, 0x5c, 0xc3)
	return nil
}
