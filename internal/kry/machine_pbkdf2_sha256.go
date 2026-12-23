package kry

import "fmt"

// PBKDF2 reuses its HMAC pads and digest objects for every iteration.
func (m *directMachine) emitPBKDF2SHA256Runtime() error {
	if err := m.bind(m.pbkdf2SHA256Label); err != nil {
		return err
	}
	iterations, length := m.newLabel(), m.newLabel()
	if err := m.emitLabelCall(m.pbkdf2SHA256Worker); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x85, 0xc0)
	if err := m.emitConditionalJump(0x84, iterations); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x83, 0xf8, 1)
	if err := m.emitConditionalJump(0x84, length); err != nil {
		return err
	}
	if err := m.emitBoxCall(0); err != nil {
		return err
	}
	m.code = append(m.code, 0xc3)
	if err := m.bind(iterations); err != nil {
		return err
	}
	m.emitStringAddress("PBKDF2 iterations must be at least 1")
	if err := m.emitBoxCall(1); err != nil {
		return err
	}
	m.code = append(m.code, 0xc3)
	if err := m.bind(length); err != nil {
		return err
	}
	m.emitStringAddress("PBKDF2 length must be between 1 and 1048576")
	if err := m.emitBoxCall(1); err != nil {
		return err
	}
	m.code = append(m.code, 0xc3)
	if err := m.bind(m.pbkdf2SHA256Worker); err != nil {
		return err
	}
	position := 0
	for _, fixup := range pbkdf2SHA256Fixups {
		if fixup.offset < position || fixup.offset+4 > len(pbkdf2SHA256MachineCode) {
			return fmt.Errorf("invalid PBKDF2 worker relocation")
		}
		m.code = append(m.code, pbkdf2SHA256MachineCode[position:fixup.offset]...)
		label := m.sha256IntoLabel
		if fixup.symbol == "heap_alloc" {
			label = m.heapAllocLabel
		} else if fixup.symbol != "sha_into" {
			return fmt.Errorf("unknown PBKDF2 worker symbol %q", fixup.symbol)
		}
		if err := m.emitLabelDisplacement(label); err != nil {
			return err
		}
		position = fixup.offset + 4
	}
	m.code = append(m.code, pbkdf2SHA256MachineCode[position:]...)
	return nil
}
