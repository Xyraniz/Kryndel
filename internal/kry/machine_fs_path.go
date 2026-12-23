package kry

// Normalize a path lexically before creating parent directories. The input
// is the String at r12, its length is in r14, and the output starts at rsp.
func (m *directMachine) emitFSWritePath(invalid int) error {
	outer, slash, scan, component := m.newLabel(), m.newLabel(), m.newLabel(), m.newLabel()
	parentCheck, parent, back, last := m.newLabel(), m.newLabel(), m.newLabel(), m.newLabel()
	pop, rootCheck, appendPart, separator := m.newLabel(), m.newLabel(), m.newLabel(), m.newLabel()
	copyPart, copied, done, nonEmpty := m.newLabel(), m.newLabel(), m.newLabel(), m.newLabel()
	m.code = append(m.code, 0x31, 0xdb, 0x31, 0xed) // input index, output length
	m.code = append(m.code, 0x4d, 0x85, 0xf6)
	if err := m.emitConditionalJump(0x84, outer); err != nil {
		return err
	}
	m.code = append(m.code, 0x41, 0x80, 0x7c, 0x24, 0x08, 0x2f)
	if err := m.emitConditionalJump(0x85, outer); err != nil {
		return err
	}
	m.code = append(m.code, 0xc6, 0x04, 0x24, 0x2f, 0xbd, 1, 0, 0, 0)
	if err := m.bind(outer); err != nil {
		return err
	}
	m.code = append(m.code, 0x4c, 0x39, 0xf3)
	if err := m.emitConditionalJump(0x83, done); err != nil {
		return err
	}
	m.code = append(m.code, 0x41, 0x8a, 0x54, 0x1c, 0x08, 0x84, 0xd2)
	if err := m.emitConditionalJump(0x84, invalid); err != nil {
		return err
	}
	m.code = append(m.code, 0x80, 0xfa, 0x2f)
	if err := m.emitConditionalJump(0x84, slash); err != nil {
		return err
	}
	m.code = append(m.code, 0x49, 0x89, 0xdf) // component start
	if err := m.bind(scan); err != nil {
		return err
	}
	m.code = append(m.code, 0x4c, 0x39, 0xf3)
	if err := m.emitConditionalJump(0x83, component); err != nil {
		return err
	}
	m.code = append(m.code, 0x41, 0x8a, 0x54, 0x1c, 0x08, 0x84, 0xd2)
	if err := m.emitConditionalJump(0x84, invalid); err != nil {
		return err
	}
	m.code = append(m.code, 0x80, 0xfa, 0x2f)
	if err := m.emitConditionalJump(0x84, component); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0xff, 0xc3)
	if err := m.emitJump(scan); err != nil {
		return err
	}
	if err := m.bind(slash); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0xff, 0xc3)
	if err := m.emitJump(outer); err != nil {
		return err
	}
	if err := m.bind(component); err != nil {
		return err
	}
	m.code = append(m.code, 0x49, 0x89, 0xd9, 0x4d, 0x29, 0xf9, 0x49, 0x83, 0xf9, 1)
	if err := m.emitConditionalJump(0x85, parentCheck); err != nil {
		return err
	}
	m.code = append(m.code, 0x43, 0x80, 0x7c, 0x3c, 0x08, 0x2e)
	if err := m.emitConditionalJump(0x84, outer); err != nil {
		return err
	}
	if err := m.bind(parentCheck); err != nil {
		return err
	}
	m.code = append(m.code, 0x49, 0x83, 0xf9, 2)
	if err := m.emitConditionalJump(0x85, appendPart); err != nil {
		return err
	}
	m.code = append(m.code, 0x66, 0x43, 0x81, 0x7c, 0x3c, 0x08, 0x2e, 0x2e)
	if err := m.emitConditionalJump(0x84, parent); err != nil {
		return err
	}
	if err := m.emitJump(appendPart); err != nil {
		return err
	}
	if err := m.bind(parent); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x85, 0xed)
	if err := m.emitConditionalJump(0x84, appendPart); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x83, 0xfd, 1)
	if err := m.emitConditionalJump(0x85, back); err != nil {
		return err
	}
	m.code = append(m.code, 0x80, 0x3c, 0x24, 0x2f)
	if err := m.emitConditionalJump(0x84, outer); err != nil {
		return err
	}
	if err := m.bind(back); err != nil {
		return err
	}
	m.code = append(m.code, 0x49, 0x89, 0xea) // r10 = output length
	backLoop := m.newLabel()
	if err := m.bind(backLoop); err != nil {
		return err
	}
	m.code = append(m.code, 0x4d, 0x85, 0xd2)
	if err := m.emitConditionalJump(0x84, last); err != nil {
		return err
	}
	m.code = append(m.code, 0x42, 0x80, 0x7c, 0x14, 0xff, 0x2f)
	if err := m.emitConditionalJump(0x84, last); err != nil {
		return err
	}
	m.code = append(m.code, 0x49, 0xff, 0xca)
	if err := m.emitJump(backLoop); err != nil {
		return err
	}
	if err := m.bind(last); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x89, 0xe9, 0x4c, 0x29, 0xd1, 0x48, 0x83, 0xf9, 2)
	if err := m.emitConditionalJump(0x85, pop); err != nil {
		return err
	}
	m.code = append(m.code, 0x66, 0x42, 0x81, 0x3c, 0x14, 0x2e, 0x2e)
	if err := m.emitConditionalJump(0x84, appendPart); err != nil {
		return err
	}
	if err := m.bind(pop); err != nil {
		return err
	}
	m.code = append(m.code, 0x4c, 0x89, 0xd5, 0x48, 0x85, 0xed)
	if err := m.emitConditionalJump(0x84, rootCheck); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0xff, 0xcd)
	if err := m.emitConditionalJump(0x85, outer); err != nil {
		return err
	}
	if err := m.bind(rootCheck); err != nil {
		return err
	}
	m.code = append(m.code, 0x80, 0x3c, 0x24, 0x2f)
	if err := m.emitConditionalJump(0x85, outer); err != nil {
		return err
	}
	m.code = append(m.code, 0xbd, 1, 0, 0, 0)
	if err := m.emitJump(outer); err != nil {
		return err
	}
	if err := m.bind(appendPart); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x85, 0xed)
	if err := m.emitConditionalJump(0x84, copyPart); err != nil {
		return err
	}
	m.code = append(m.code, 0x80, 0x7c, 0x2c, 0xff, 0x2f)
	if err := m.emitConditionalJump(0x84, separator); err != nil {
		return err
	}
	m.code = append(m.code, 0xc6, 0x04, 0x2c, 0x2f, 0x48, 0xff, 0xc5)
	if err := m.bind(separator); err != nil {
		return err
	}
	if err := m.bind(copyPart); err != nil {
		return err
	}
	m.code = append(m.code, 0x49, 0x39, 0xdf)
	if err := m.emitConditionalJump(0x83, copied); err != nil {
		return err
	}
	m.code = append(m.code, 0x43, 0x8a, 0x54, 0x3c, 0x08, 0x88, 0x14, 0x2c, 0x49, 0xff, 0xc7, 0x48, 0xff, 0xc5)
	if err := m.emitJump(copyPart); err != nil {
		return err
	}
	if err := m.bind(copied); err != nil {
		return err
	}
	if err := m.emitJump(outer); err != nil {
		return err
	}
	if err := m.bind(done); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x85, 0xed)
	if err := m.emitConditionalJump(0x85, nonEmpty); err != nil {
		return err
	}
	m.code = append(m.code, 0xc6, 0x04, 0x24, 0x2e, 0xbd, 1, 0, 0, 0)
	if err := m.bind(nonEmpty); err != nil {
		return err
	}
	m.code = append(m.code, 0xc6, 0x04, 0x2c, 0, 0x49, 0x89, 0xee, 0x31, 0xdb)
	return nil
}
