package kry

// emitSleepMS accepts a signed millisecond count in RAX and returns a boxed
// Result[Nil,String]. Short waits allow the execution deadline to be checked
// even when the requested sleep is much longer than the wall-clock limit.
func (m *directMachine) emitSleepMS(negative int, checkDeadline func() error) error {
	loop, chunk, retry, done := m.newLabel(), m.newLabel(), m.newLabel(), m.newLabel()
	m.code = append(m.code, 0x48, 0x85, 0xc0)
	if err := m.emitConditionalJump(0x88, negative); err != nil {
		return err
	}
	// Match Go's time.Duration(milliseconds) conversion, including overflow.
	m.code = append(m.code, 0x48, 0x69, 0xc0, 0x40, 0x42, 0x0f, 0x00)
	frame := 64
	if m.windowsABI {
		frame += (16 - m.windowsStackDepth%16) % 16
		m.windowsStackDepth += frame
	}
	m.code = append(m.code, 0x48, 0x83, 0xec, byte(frame), 0x48, 0x89, 0x44, 0x24, 32)
	if err := m.bind(loop); err != nil {
		return err
	}
	if err := checkDeadline(); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x8b, 0x44, 0x24, 32, 0x48, 0x85, 0xc0)
	if err := m.emitConditionalJump(0x8e, done); err != nil {
		return err
	}
	// RAX holds the next wait in nanoseconds, capped at 10 ms.
	m.code = append(m.code, 0xb9, 0x80, 0x96, 0x98, 0x00, 0x48, 0x39, 0xc8)
	if err := m.emitConditionalJump(0x86, chunk); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x89, 0xc8)
	if err := m.bind(chunk); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x29, 0x44, 0x24, 32)
	if m.windowsABI {
		// Sleep takes whole milliseconds. Round a partial millisecond up.
		m.code = append(m.code, 0x48, 0x05, 0x3f, 0x42, 0x0f, 0x00, 0x31, 0xd2,
			0xb9, 0x40, 0x42, 0x0f, 0x00, 0x48, 0xf7, 0xf1, 0x89, 0xc1)
		m.emitPEImportedCall(peImportSleep)
	} else {
		// nanosleep({0, chunk}, &remaining), retrying interrupted waits.
		m.code = append(m.code, 0x48, 0x89, 0x44, 0x24, 48,
			0x48, 0xc7, 0x44, 0x24, 40, 0, 0, 0, 0)
		if err := m.bind(retry); err != nil {
			return err
		}
		m.code = append(m.code, 0x48, 0x8d, 0x7c, 0x24, 40, 0x48, 0x89, 0xfe,
			0xb8, 35, 0, 0, 0, 0x0f, 0x05, 0x48, 0x83, 0xf8, 0xfc)
		if err := m.emitConditionalJump(0x84, retry); err != nil {
			return err
		}
		m.code = append(m.code, 0x48, 0x85, 0xc0)
		if err := m.emitConditionalJump(0x88, m.trapLabel); err != nil {
			return err
		}
	}
	if err := m.emitJump(loop); err != nil {
		return err
	}
	if err := m.bind(done); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x83, 0xc4, byte(frame), 0x31, 0xc0)
	if m.windowsABI {
		m.windowsStackDepth -= frame
	}
	return m.emitBoxCall(0)
}
