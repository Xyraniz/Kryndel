package kry

import "encoding/binary"

// Emit MD5 for legacy compatibility using baseline x86-64 instructions.
func (m *directMachine) emitMD5Runtime() error {
	if err := m.bind(m.md5Label); err != nil {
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
	initial := [4]uint32{0x67452301, 0xefcdab89, 0x98badcfe, 0x10325476}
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
		0x4c, 0x89, 0xf0, 0x48, 0xc1, 0xe0, 3,
		0x48, 0x89, 0x84, 0x24, 0x38, 1, 0, 0,
		0x48, 0x8d, 0xac, 0x24, 0, 1, 0, 0,
	)
	if err := m.bind(compress); err != nil {
		return err
	}
	for i := 0; i < 16; i++ {
		m.code = append(m.code, 0x8b, 0x85)
		emit32(uint32(4 * i))
		store(0, 4*i)
	}
	for i := 0; i < 4; i++ {
		load(0, 320+4*i)
		store(0, 352+4*i)
	}
	constants := [64]uint32{0xd76aa478, 0xe8c7b756, 0x242070db, 0xc1bdceee, 0xf57c0faf, 0x4787c62a, 0xa8304613, 0xfd469501, 0x698098d8, 0x8b44f7af, 0xffff5bb1, 0x895cd7be, 0x6b901122, 0xfd987193, 0xa679438e, 0x49b40821, 0xf61e2562, 0xc040b340, 0x265e5a51, 0xe9b6c7aa, 0xd62f105d, 0x02441453, 0xd8a1e681, 0xe7d3fbc8, 0x21e1cde6, 0xc33707d6, 0xf4d50d87, 0x455a14ed, 0xa9e3e905, 0xfcefa3f8, 0x676f02d9, 0x8d2a4c8a, 0xfffa3942, 0x8771f681, 0x6d9d6122, 0xfde5380c, 0xa4beea44, 0x4bdecfa9, 0xf6bb4b60, 0xbebfbc70, 0x289b7ec6, 0xeaa127fa, 0xd4ef3085, 0x04881d05, 0xd9d4d039, 0xe6db99e5, 0x1fa27cf8, 0xc4ac5665, 0xf4292244, 0x432aff97, 0xab9423a7, 0xfc93a039, 0x655b59c3, 0x8f0ccc92, 0xffeff47d, 0x85845dd1, 0x6fa87e4f, 0xfe2ce6e0, 0xa3014314, 0x4e0811a1, 0xf7537e82, 0xbd3af235, 0x2ad7d2bb, 0xeb86d391}
	rotations := [4][4]byte{{7, 12, 17, 22}, {5, 9, 14, 20}, {4, 11, 16, 23}, {6, 10, 15, 21}}
	slots := [4]int{352, 356, 360, 364}
	for i, k := range constants {
		a, b, c, d := slots[0], slots[1], slots[2], slots[3]
		load(0, a)
		load(1, b)
		g := i
		switch i / 16 {
		case 0:
			stack(0x23, 1, c)
			load(2, b)
			m.code = append(m.code, 0xf7, 0xd2)
			stack(0x23, 2, d)
			alu(0x09, 1, 2)
		case 1:
			g = (5*i + 1) % 16
			stack(0x23, 1, d)
			load(2, d)
			m.code = append(m.code, 0xf7, 0xd2)
			stack(0x23, 2, c)
			alu(0x09, 1, 2)
		case 2:
			g = (3*i + 5) % 16
			stack(0x33, 1, c)
			stack(0x33, 1, d)
		case 3:
			g = (7 * i) % 16
			load(2, d)
			m.code = append(m.code, 0xf7, 0xd2)
			alu(0x09, 1, 2)
			stack(0x33, 1, c)
		}
		alu(0x01, 0, 1)
		stack(0x03, 0, 4*g)
		m.code = append(m.code, 0x05)
		emit32(k)
		m.code = append(m.code, 0xc1, 0xc0, rotations[i/16][i%4])
		stack(0x03, 0, b)
		store(0, a)
		slots = [4]int{d, a, b, c}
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
	for i := 0; i < 4; i++ {
		load(0, 320+4*i)
		store(0, 256+4*i)
	}
	m.code = append(m.code, 0x48, 0x8d, 0xbc, 0x24, 0, 1, 0, 0, 0xbe, 16, 0, 0, 0)
	if err := m.emitLabelCall(m.stringAllocLabel); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x81, 0xc4, 0x80, 1, 0, 0, 0x5d, 0x5b, 0x41, 0x5f, 0x41, 0x5e, 0x41, 0x5d, 0x41, 0x5c, 0xc3)
	return nil
}
