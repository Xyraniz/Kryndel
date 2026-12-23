package kry

import "encoding/binary"

var nativeSHA256Constants = [64]uint32{
	0x428a2f98, 0x71374491, 0xb5c0fbcf, 0xe9b5dba5, 0x3956c25b, 0x59f111f1, 0x923f82a4, 0xab1c5ed5,
	0xd807aa98, 0x12835b01, 0x243185be, 0x550c7dc3, 0x72be5d74, 0x80deb1fe, 0x9bdc06a7, 0xc19bf174,
	0xe49b69c1, 0xefbe4786, 0x0fc19dc6, 0x240ca1cc, 0x2de92c6f, 0x4a7484aa, 0x5cb0a9dc, 0x76f988da,
	0x983e5152, 0xa831c66d, 0xb00327c8, 0xbf597fc7, 0xc6e00bf3, 0xd5a79147, 0x06ca6351, 0x14292967,
	0x27b70a85, 0x2e1b2138, 0x4d2c6dfc, 0x53380d13, 0x650a7354, 0x766a0abb, 0x81c2c92e, 0x92722c85,
	0xa2bfe8a1, 0xa81a664b, 0xc24b8b70, 0xc76c51a3, 0xd192e819, 0xd6990624, 0xf40e3585, 0x106aa070,
	0x19a4c116, 0x1e376c08, 0x2748774c, 0x34b0bcb5, 0x391c0cb3, 0x4ed8aa4a, 0x5b9cca4f, 0x682e6ff3,
	0x748f82ee, 0x78a5636f, 0x84c87814, 0x8cc70208, 0x90befffa, 0xa4506ceb, 0xbef9a3f7, 0xc67178f2,
}

// Emit SHA-256 using baseline x86-64 instructions. The schedule, block,
// chaining state and working state occupy 384 bytes of stack space.
func (m *directMachine) emitSHA256Runtime() error {
	if err := m.bind(m.sha256Label); err != nil {
		return err
	}
	m.code = append(m.code, 0x31, 0xf6) // no prefix
	if err := m.bind(m.sha256PrefixLabel); err != nil {
		return err
	}
	m.code = append(m.code, 0x31, 0xd2) // no destination object
	if err := m.bind(m.sha256IntoLabel); err != nil {
		return err
	}
	// RDX optionally points to a writable 40-byte result object. Keeping it
	// outside the working frame lets callers reuse storage across hashes.
	m.code = append(m.code, 0x52)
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
	mov := func(dst, src byte) { m.code = append(m.code, 0x89, 0xc0|src<<3|dst) }
	alu := func(op, dst, src byte) { m.code = append(m.code, op, 0xc0|src<<3|dst) }
	rotate := func(reg, count byte) { m.code = append(m.code, 0xc1, 0xc8|reg, count) }
	shift := func(reg, count byte) { m.code = append(m.code, 0xc1, 0xe8|reg, count) }
	zeroBlock := func() {
		m.code = append(m.code, 0x31, 0xc0, 0x48, 0x8d, 0xbc, 0x24, 0, 1, 0, 0, 0xb9, 8, 0, 0, 0, 0xf3, 0x48, 0xab)
	}
	m.code = append(m.code,
		0x41, 0x54, 0x41, 0x55, 0x41, 0x56, 0x41, 0x57, 0x53, 0x55,
		0x48, 0x81, 0xec, 0x80, 1, 0, 0,
		0x4c, 0x8d, 0x67, 8, 0x4c, 0x8b, 0x2f, 0x4d, 0x89, 0xee, 0x45, 0x31, 0xff,
		0x48, 0x89, 0xf5, // optional 64-byte prefix in rbp
	)
	initial := [8]uint32{0x6a09e667, 0xbb67ae85, 0x3c6ef372, 0xa54ff53a, 0x510e527f, 0x9b05688c, 0x1f83d9ab, 0x5be0cd19}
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
	// Read big-endian words from the current block at rbp.
	for i := 0; i < 16; i++ {
		m.code = append(m.code, 0x8b, 0x85)
		emit32(uint32(4 * i))
		m.code = append(m.code, 0x0f, 0xc8)
		store(0, 4*i)
	}
	for i := 16; i < 64; i++ {
		load(0, 4*(i-15))
		mov(1, 0)
		rotate(1, 7)
		mov(2, 0)
		rotate(2, 18)
		alu(0x31, 1, 2)
		mov(2, 0)
		shift(2, 3)
		alu(0x31, 1, 2)
		load(0, 4*(i-2))
		mov(2, 0)
		rotate(2, 17)
		mov(3, 0)
		rotate(3, 19)
		alu(0x31, 2, 3)
		mov(3, 0)
		shift(3, 10)
		alu(0x31, 2, 3)
		alu(0x01, 2, 1)
		stack(0x03, 2, 4*(i-7))
		stack(0x03, 2, 4*(i-16))
		store(2, 4*i)
	}
	for i := 0; i < 8; i++ {
		load(0, 320+4*i)
		store(0, 352+4*i)
	}
	slots := [8]int{352, 356, 360, 364, 368, 372, 376, 380}
	for i, k := range nativeSHA256Constants {
		a, b, c, d, e, f, g, h := slots[0], slots[1], slots[2], slots[3], slots[4], slots[5], slots[6], slots[7]
		load(0, h)
		load(1, e)
		mov(2, 1)
		rotate(1, 6)
		rotate(2, 11)
		alu(0x31, 1, 2)
		load(2, e)
		rotate(2, 25)
		alu(0x31, 1, 2)
		alu(0x01, 0, 1)
		load(1, e)
		stack(0x23, 1, f)
		load(2, e)
		m.code = append(m.code, 0xf7, 0xd2) // ~e
		stack(0x23, 2, g)
		alu(0x31, 1, 2)
		alu(0x01, 0, 1)
		m.code = append(m.code, 0x05)
		emit32(k)
		stack(0x03, 0, 4*i)
		load(1, a)
		mov(2, 1)
		rotate(1, 2)
		rotate(2, 13)
		alu(0x31, 1, 2)
		load(2, a)
		rotate(2, 22)
		alu(0x31, 1, 2)
		load(2, a)
		stack(0x23, 2, b)
		load(3, a)
		stack(0x23, 3, c)
		alu(0x31, 2, 3)
		load(3, b)
		stack(0x23, 3, c)
		alu(0x31, 2, 3)
		alu(0x01, 1, 2)
		alu(0x01, 1, 0)
		store(1, h)
		stack(0x03, 0, d)
		store(0, d)
		slots = [8]int{h, a, b, c, d, e, f, g}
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
	for i := 0; i < 8; i++ {
		load(0, 320+4*i)
		m.code = append(m.code, 0x0f, 0xc8)
		store(0, 256+4*i)
	}
	allocated, finish := m.newLabel(), m.newLabel()
	m.code = append(m.code, 0x48, 0x8b, 0x94, 0x24, 0xb0, 1, 0, 0, 0x48, 0x85, 0xd2) // saved destination
	if err := m.emitConditionalJump(0x84, allocated); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0xc7, 0x02, 32, 0, 0, 0)
	for offset := 0; offset < 32; offset += 8 {
		m.code = append(m.code, 0x48, 0x8b, 0x84, 0x24, byte(offset), 1, 0, 0,
			0x48, 0x89, 0x82, byte(8+offset), 0, 0, 0)
	}
	m.code = append(m.code, 0x48, 0x89, 0xd0)
	if err := m.emitJump(finish); err != nil {
		return err
	}
	if err := m.bind(allocated); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x8d, 0xbc, 0x24, 0, 1, 0, 0, 0xbe, 32, 0, 0, 0)
	if err := m.emitLabelCall(m.stringAllocLabel); err != nil {
		return err
	}
	if err := m.bind(finish); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x81, 0xc4, 0x80, 1, 0, 0, 0x5d, 0x5b, 0x41, 0x5f, 0x41, 0x5e, 0x41, 0x5d, 0x41, 0x5c, 0x48, 0x83, 0xc4, 8, 0xc3)
	return nil
}
