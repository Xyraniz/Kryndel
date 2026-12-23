package kry

import "encoding/binary"

// Emit SHA-1 for legacy compatibility using baseline x86-64 instructions.
func (m *directMachine) emitSHA1Runtime() error {
	if err := m.bind(m.sha1Label); err != nil {
		return err
	}
	m.code = append(m.code, 0x31, 0xf6) // no prefix
	prefixLabel := m.newLabel()
	if err := m.bind(prefixLabel); err != nil {
		return err
	}
	next, full, tail, length := m.newLabel(), m.newLabel(), m.newLabel(), m.newLabel()
	compress, second, output, prefixDone := m.newLabel(), m.newLabel(), m.newLabel(), m.newLabel()
	emit32 := func(v uint32) {
		var b [4]byte
		binary.LittleEndian.PutUint32(b[:], v)
		m.code = append(m.code, b[:]...)
	}
	stack := func(op, reg byte, offset int) {
		m.code = append(m.code, op, 0x84|reg<<3, 0x24)
		emit32(uint32(offset))
	}
	load := func(reg byte, offset int) { stack(0x8b, reg, offset) }
	store := func(reg byte, offset int) { stack(0x89, reg, offset) }
	alu := func(op, dst, src byte) { m.code = append(m.code, op, 0xc0|src<<3|dst) }
	zeroBlock := func() {
		m.code = append(m.code, 0x31, 0xc0, 0x48, 0x8d, 0xbc, 0x24, 0, 1, 0, 0, 0xb9, 8, 0, 0, 0, 0xf3, 0x48, 0xab)
	}
	m.code = append(m.code,
		0x41, 0x54, 0x41, 0x55, 0x41, 0x56, 0x41, 0x57, 0x53, 0x55,
		0x48, 0x81, 0xec, 0x80, 1, 0, 0,
		0x4c, 0x8d, 0x67, 8, 0x4c, 0x8b, 0x2f, 0x4d, 0x89, 0xee, 0x45, 0x31, 0xff,
		0x48, 0x89, 0xf5, // optional 64-byte prefix in rbp
	)
	initial := [5]uint32{0x67452301, 0xefcdab89, 0x98badcfe, 0x10325476, 0xc3d2e1f0}
	for i, v := range initial {
		m.code = append(m.code, 0xc7, 0x84, 0x24)
		emit32(uint32(320 + 4*i))
		emit32(v)
	}
	m.code = append(m.code, 0x48, 0x85, 0xed)
	if err := m.emitConditionalJump(0x84, next); err != nil {
		return err
	}
	m.code = append(m.code, 0x49, 0x83, 0xc6, 64, 0x41, 0xbf, 3, 0, 0, 0)
	if err := m.emitJump(compress); err != nil {
		return err
	}
	if err := m.bind(next); err != nil {
		return err
	}
	m.code = append(m.code, 0x49, 0x83, 0xfd, 64)
	if err := m.emitConditionalJump(0x83, full); err != nil {
		return err
	}
	if err := m.emitJump(tail); err != nil {
		return err
	}
	if err := m.bind(full); err != nil {
		return err
	}
	m.code = append(m.code, 0x4c, 0x89, 0xe5, 0x49, 0x83, 0xc4, 64, 0x49, 0x83, 0xed, 64)
	if err := m.emitJump(compress); err != nil {
		return err
	}
	if err := m.bind(tail); err != nil {
		return err
	}
	zeroBlock()
	m.code = append(m.code,
		0x48, 0x8d, 0xbc, 0x24, 0, 1, 0, 0, 0x4c, 0x89, 0xe6, 0x4c, 0x89, 0xe9,
		0xf3, 0xa4, 0xc6, 0x07, 0x80, 0x41, 0xbf, 2, 0, 0, 0,
		0x49, 0x83, 0xfd, 56,
	)
	if err := m.emitConditionalJump(0x82, length); err != nil {
		return err
	}
	m.code = append(m.code, 0x41, 0xbf, 1, 0, 0, 0, 0x48, 0x8d, 0xac, 0x24, 0, 1, 0, 0)
	if err := m.emitJump(compress); err != nil {
		return err
	}
	if err := m.bind(second); err != nil {
		return err
	}
	zeroBlock()
	m.code = append(m.code, 0x41, 0xbf, 2, 0, 0, 0)
	if err := m.bind(length); err != nil {
		return err
	}
	m.code = append(m.code,
		0x4c, 0x89, 0xf0, 0x48, 0xc1, 0xe0, 3, 0x48, 0x0f, 0xc8,
		0x48, 0x89, 0x84, 0x24, 0x38, 1, 0, 0,
		0x48, 0x8d, 0xac, 0x24, 0, 1, 0, 0,
	)
	if err := m.bind(compress); err != nil {
		return err
	}
	for i := 0; i < 16; i++ {
		m.code = append(m.code, 0x8b, 0x85)
		emit32(uint32(4 * i))
		m.code = append(m.code, 0x0f, 0xc8)
		store(0, 4*i)
	}
	for i := 16; i < 80; i++ {
		load(0, 4*(i-3))
		stack(0x33, 0, 4*(i-8))
		stack(0x33, 0, 4*(i-14))
		stack(0x33, 0, 4*(i-16))
		m.code = append(m.code, 0xc1, 0xc0, 1)
		store(0, 4*i)
	}
	for i := 0; i < 5; i++ {
		load(0, 320+4*i)
		store(0, 352+4*i)
	}
	slots := [5]int{352, 356, 360, 364, 368}
	for i := 0; i < 80; i++ {
		a, b, c, d, e := slots[0], slots[1], slots[2], slots[3], slots[4]
		load(0, a)
		m.code = append(m.code, 0xc1, 0xc0, 5)
		load(1, b)
		switch {
		case i < 20:
			stack(0x23, 1, c)
			load(2, b)
			m.code = append(m.code, 0xf7, 0xd2)
			stack(0x23, 2, d)
			alu(0x09, 1, 2)
		case i < 40 || i >= 60:
			stack(0x33, 1, c)
			stack(0x33, 1, d)
		default:
			stack(0x23, 1, c)
			load(2, b)
			stack(0x23, 2, d)
			alu(0x09, 1, 2)
			load(2, c)
			stack(0x23, 2, d)
			alu(0x09, 1, 2)
		}
		alu(0x01, 0, 1)
		stack(0x03, 0, e)
		stack(0x03, 0, 4*i)
		k := uint32(0x5a827999)
		switch {
		case i < 20:
		case i < 40:
			k = 0x6ed9eba1
		case i < 60:
			k = 0x8f1bbcdc
		default:
			k = 0xca62c1d6
		}
		m.code = append(m.code, 0x05)
		emit32(k)
		store(0, e)
		load(0, b)
		m.code = append(m.code, 0xc1, 0xc0, 30)
		store(0, b)
		slots = [5]int{e, a, b, c, d}
	}
	for i, slot := range slots {
		load(0, slot)
		stack(0x03, 0, 320+4*i)
		store(0, 320+4*i)
	}
	m.code = append(m.code, 0x49, 0x83, 0xff, 3)
	if err := m.emitConditionalJump(0x84, prefixDone); err != nil {
		return err
	}
	m.code = append(m.code, 0x49, 0x83, 0xff, 0)
	if err := m.emitConditionalJump(0x84, next); err != nil {
		return err
	}
	m.code = append(m.code, 0x49, 0x83, 0xff, 1)
	if err := m.emitConditionalJump(0x84, second); err != nil {
		return err
	}
	if err := m.emitJump(output); err != nil {
		return err
	}
	if err := m.bind(prefixDone); err != nil {
		return err
	}
	m.code = append(m.code, 0x45, 0x31, 0xff)
	if err := m.emitJump(next); err != nil {
		return err
	}
	if err := m.bind(output); err != nil {
		return err
	}
	for i := 0; i < 5; i++ {
		load(0, 320+4*i)
		m.code = append(m.code, 0x0f, 0xc8)
		store(0, 256+4*i)
	}
	m.code = append(m.code, 0x48, 0x8d, 0xbc, 0x24, 0, 1, 0, 0, 0xbe, 20, 0, 0, 0)
	if err := m.emitLabelCall(m.stringAllocLabel); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x81, 0xc4, 0x80, 1, 0, 0, 0x5d, 0x5b, 0x41, 0x5f, 0x41, 0x5e, 0x41, 0x5d, 0x41, 0x5c, 0xc3)
	return nil
}
