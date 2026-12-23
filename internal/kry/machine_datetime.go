package kry

import (
	"encoding/binary"
	"fmt"
)

// emitUnixMilliseconds reads the realtime clock and returns signed Unix milliseconds.
func (m *directMachine) emitUnixMilliseconds() error {
	if m.windowsABI {
		// FILETIME is a count of 100 ns intervals since 1601-01-01 UTC.
		frame := 48 + (16-m.windowsStackDepth%16)%16
		m.code = append(m.code, 0x48, 0x83, 0xec, byte(frame), 0x48, 0x8d, 0x4c, 0x24, 32)
		m.emitPEImportedCall(peImportGetSystemTimeAsFileTime)
		m.code = append(m.code, 0x48, 0x8b, 0x44, 0x24, 32, 0x48, 0x83, 0xc4, byte(frame), 0x48, 0xb9)
		var epoch [8]byte
		binary.LittleEndian.PutUint64(epoch[:], 116444736000000000)
		m.code = append(m.code, epoch[:]...)
		// Divide the signed difference by 10,000.
		m.code = append(m.code, 0x48, 0x29, 0xc8, 0x48, 0x99, 0xb9, 0x10, 0x27, 0, 0, 0x48, 0xf7, 0xf9)
		// UnixMilli rounds down for timestamps before the epoch.
		ready := m.newLabel()
		m.code = append(m.code, 0x48, 0x85, 0xd2)
		if err := m.emitConditionalJump(0x89, ready); err != nil {
			return err
		}
		m.code = append(m.code, 0x48, 0xff, 0xc8)
		if err := m.bind(ready); err != nil {
			return err
		}
		return nil
	}
	// clock_gettime(CLOCK_REALTIME, &timespec) on Linux amd64.
	m.code = append(m.code, 0x48, 0x83, 0xec, 16, 0xb8, 0xe4, 0, 0, 0, 0x31, 0xff, 0x48, 0x89, 0xe6, 0x0f, 0x05, 0x48, 0x85, 0xc0)
	if err := m.emitConditionalJump(0x88, m.trapLabel); err != nil {
		return err
	}
	// Keep seconds * 1000 in R8 while converting nanoseconds to milliseconds.
	m.code = append(m.code, 0x48, 0x8b, 0x04, 0x24, 0x48, 0x69, 0xc0, 0xe8, 0x03, 0, 0, 0x49, 0x89, 0xc0,
		0x48, 0x8b, 0x44, 0x24, 8, 0x31, 0xd2, 0xb9, 0x40, 0x42, 0x0f, 0, 0x48, 0xf7, 0xf1,
		0x4c, 0x01, 0xc0, 0x48, 0x83, 0xc4, 16)
	return nil
}

// emitDateTimeNow reads UTC with subsecond precision and formats it as Go's RFC3339Nano.
func (m *directMachine) emitDateTimeNow() error {
	m.hostRuntimeUsed, m.heapAllocUsed, m.rfc3339NanoUsed = true, true, true
	if m.windowsABI {
		frame := 48 + (16-m.windowsStackDepth%16)%16
		m.code = append(m.code, 0x48, 0x83, 0xec, byte(frame), 0x48, 0x8d, 0x4c, 0x24, 32)
		m.emitPEImportedCall(peImportGetSystemTimeAsFileTime)
		m.code = append(m.code, 0x48, 0x8b, 0x44, 0x24, 32, 0x48, 0x83, 0xc4, byte(frame), 0x48, 0xb9)
		var epoch [8]byte
		binary.LittleEndian.PutUint64(epoch[:], 116444736000000000)
		m.code = append(m.code, epoch[:]...)
		m.code = append(m.code, 0x48, 0x29, 0xc8, 0x48, 0x99, 0xb9, 0x80, 0x96, 0x98, 0, 0x48, 0xf7, 0xf9)
		ready := m.newLabel()
		m.code = append(m.code, 0x48, 0x85, 0xd2)
		if err := m.emitConditionalJump(0x89, ready); err != nil {
			return err
		}
		m.code = append(m.code, 0x48, 0xff, 0xc8, 0x48, 0x01, 0xca)
		if err := m.bind(ready); err != nil {
			return err
		}
		m.code = append(m.code, 0x48, 0x89, 0xc7, 0x48, 0x6b, 0xf2, 100)
	} else {
		m.code = append(m.code, 0x48, 0x83, 0xec, 16, 0xb8, 0xe4, 0, 0, 0, 0x31, 0xff, 0x48, 0x89, 0xe6, 0x0f, 0x05, 0x48, 0x85, 0xc0)
		if err := m.emitConditionalJump(0x88, m.trapLabel); err != nil {
			return err
		}
		m.code = append(m.code, 0x48, 0x8b, 0x3c, 0x24, 0x48, 0x8b, 0x74, 0x24, 8, 0x48, 0x83, 0xc4, 16)
	}
	return m.emitLabelCall(m.rfc3339NanoLabel)
}

func (m *directMachine) emitRFC3339NanoRuntime() error {
	if err := m.bind(m.rfc3339NanoLabel); err != nil {
		return err
	}
	position := 0
	for _, fixup := range rfc3339NanoFixups {
		if fixup.symbol != "string_alloc" || fixup.offset < position || fixup.offset+4 > len(rfc3339NanoMachineCode) {
			return fmt.Errorf("invalid RFC3339 formatter relocation")
		}
		m.code = append(m.code, rfc3339NanoMachineCode[position:fixup.offset]...)
		if err := m.emitLabelDisplacement(m.stringAllocLabel); err != nil {
			return err
		}
		position = fixup.offset + 4
	}
	m.code = append(m.code, rfc3339NanoMachineCode[position:]...)
	return nil
}
