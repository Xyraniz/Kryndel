package kry

// Look up a name in the Linux entry environment. Negative return values
// distinguish invalid names and invalid UTF-8 values from Option.None.
func (m *directMachine) emitEnvGetRuntime() error {
	if err := m.bind(m.envGetLabel); err != nil {
		return err
	}
	nameLoop, nameReady, entry, compare := m.newLabel(), m.newLabel(), m.newLabel(), m.newLabel()
	next, found, valueLoop, valueReady := m.newLabel(), m.newLabel(), m.newLabel(), m.newLabel()
	none, invalidName, invalidValue, cleanup := m.newLabel(), m.newLabel(), m.newLabel(), m.newLabel()
	equals, advanceName := m.newLabel(), m.newLabel()
	m.code = append(m.code, 0x41, 0x54, 0x41, 0x55, 0x41, 0x56, 0x53, 0x49, 0x89, 0xfc, 0x31, 0xdb, 0x45, 0x31, 0xf6)
	if err := m.bind(nameLoop); err != nil {
		return err
	}
	m.code = append(m.code, 0x49, 0x3b, 0x1c, 0x24)
	if err := m.emitConditionalJump(0x83, nameReady); err != nil {
		return err
	}
	m.code = append(m.code, 0x41, 0x8a, 0x44, 0x1c, 8, 0x84, 0xc0)
	if err := m.emitConditionalJump(0x84, invalidName); err != nil {
		return err
	}
	m.code = append(m.code, 0x3c, 0x3d)
	if err := m.emitConditionalJump(0x84, equals); err != nil {
		return err
	}
	if err := m.emitJump(advanceName); err != nil {
		return err
	}
	if err := m.bind(equals); err != nil {
		return err
	}
	m.code = append(m.code, 0x41, 0xbe, 1, 0, 0, 0)
	if err := m.bind(advanceName); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0xff, 0xc3)
	if err := m.emitJump(nameLoop); err != nil {
		return err
	}
	if err := m.bind(nameReady); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x85, 0xdb)
	if err := m.emitConditionalJump(0x84, none); err != nil {
		return err
	}
	m.code = append(m.code, 0x4d, 0x85, 0xf6)
	if err := m.emitConditionalJump(0x85, none); err != nil {
		return err
	}
	m.code = append(m.code, 0x4d, 0x8b, 0x6f, 0xa8) // envp from the entry frame
	if err := m.bind(entry); err != nil {
		return err
	}
	m.code = append(m.code, 0x4d, 0x8b, 0x75, 0, 0x4d, 0x85, 0xf6)
	if err := m.emitConditionalJump(0x84, none); err != nil {
		return err
	}
	m.code = append(m.code, 0x31, 0xdb)
	if err := m.bind(compare); err != nil {
		return err
	}
	m.code = append(m.code, 0x49, 0x3b, 0x1c, 0x24)
	if err := m.emitConditionalJump(0x83, found); err != nil {
		return err
	}
	m.code = append(m.code, 0x41, 0x8a, 0x04, 0x1e, 0x41, 0x8a, 0x54, 0x1c, 8, 0x38, 0xd0)
	if err := m.emitConditionalJump(0x85, next); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0xff, 0xc3)
	if err := m.emitJump(compare); err != nil {
		return err
	}
	if err := m.bind(found); err != nil {
		return err
	}
	m.code = append(m.code, 0x41, 0x80, 0x3c, 0x1e, 0x3d)
	if err := m.emitConditionalJump(0x85, next); err != nil {
		return err
	}
	m.code = append(m.code, 0x4d, 0x8d, 0x74, 0x1e, 1, 0x31, 0xdb)
	if err := m.bind(valueLoop); err != nil {
		return err
	}
	m.code = append(m.code, 0x41, 0x80, 0x3c, 0x1e, 0)
	if err := m.emitConditionalJump(0x84, valueReady); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0xff, 0xc3)
	if err := m.emitJump(valueLoop); err != nil {
		return err
	}
	if err := m.bind(valueReady); err != nil {
		return err
	}
	m.code = append(m.code, 0x4c, 0x89, 0xf7, 0x48, 0x89, 0xde)
	if err := m.emitLabelCall(m.stringAllocLabel); err != nil {
		return err
	}
	if err := m.emitValidateUTF8(invalidValue); err != nil {
		return err
	}
	if err := m.emitBoxCall(1); err != nil {
		return err
	}
	if err := m.emitJump(cleanup); err != nil {
		return err
	}
	if err := m.bind(next); err != nil {
		return err
	}
	m.code = append(m.code, 0x49, 0x83, 0xc5, 8)
	if err := m.emitJump(entry); err != nil {
		return err
	}
	if err := m.bind(none); err != nil {
		return err
	}
	m.emitMoveImmediate(0)
	if err := m.emitJump(cleanup); err != nil {
		return err
	}
	if err := m.bind(invalidName); err != nil {
		return err
	}
	m.emitMoveImmediate(^uint64(0))
	if err := m.emitJump(cleanup); err != nil {
		return err
	}
	if err := m.bind(invalidValue); err != nil {
		return err
	}
	m.emitMoveImmediate(^uint64(1))
	if err := m.bind(cleanup); err != nil {
		return err
	}
	m.code = append(m.code, 0x5b, 0x41, 0x5e, 0x41, 0x5d, 0x41, 0x5c, 0xc3)
	return nil
}
