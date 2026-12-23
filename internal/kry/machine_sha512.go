package kry

import "encoding/binary"

// SHA-384 and SHA-512 share the 128-byte block compression function.
// The generated code uses a fixed-size stack frame for its schedule and state.
func (m *directMachine) emitSHA512Runtime() error {
	if err := m.bind(m.sha384Label); err != nil {
		return err
	}
	m.code = append(m.code, 0x31, 0xf6)
	common := m.newLabel()
	if err := m.emitJump(common); err != nil {
		return err
	}
	if err := m.bind(m.sha512Label); err != nil {
		return err
	}
	m.code = append(m.code, 0xbe, 1, 0, 0, 0)
	if err := m.bind(common); err != nil {
		return err
	}

	next, full, tail, second := m.newLabel(), m.newLabel(), m.newLabel(), m.newLabel()
	length, compress, output, sizeReady := m.newLabel(), m.newLabel(), m.newLabel(), m.newLabel()
	init384, initialized := m.newLabel(), m.newLabel()
	emit32 := func(v uint32) {
		var b [4]byte
		binary.LittleEndian.PutUint32(b[:], v)
		m.code = append(m.code, b[:]...)
	}
	emit64 := func(v uint64) {
		var b [8]byte
		binary.LittleEndian.PutUint64(b[:], v)
		m.code = append(m.code, b[:]...)
	}
	stack := func(op, reg byte, offset int) {
		m.code = append(m.code, 0x48, op, 0x84|reg<<3, 0x24)
		emit32(uint32(offset))
	}
	load := func(reg byte, offset int) { stack(0x8b, reg, offset) }
	store := func(reg byte, offset int) { stack(0x89, reg, offset) }
	mov := func(dst, src byte) { m.code = append(m.code, 0x48, 0x89, 0xc0|src<<3|dst) }
	alu := func(op, dst, src byte) { m.code = append(m.code, 0x48, op, 0xc0|src<<3|dst) }
	rotate := func(reg, n byte) { m.code = append(m.code, 0x48, 0xc1, 0xc8|reg, n) }
	shift := func(reg, n byte) { m.code = append(m.code, 0x48, 0xc1, 0xe8|reg, n) }
	bswap := func(reg byte) { m.code = append(m.code, 0x48, 0x0f, 0xc8|reg) }
	zeroBlock := func() {
		m.code = append(m.code, 0x31, 0xc0, 0x48, 0x8d, 0xbc, 0x24)
		emit32(640)
		m.code = append(m.code, 0xb9, 16, 0, 0, 0, 0xf3, 0x48, 0xab)
	}
	blockAddress := func() { m.code = append(m.code, 0x48, 0x8d, 0xac, 0x24); emit32(640) }
	initState := func(state [8]uint64) {
		for i, v := range state {
			m.code = append(m.code, 0x48, 0xb8)
			emit64(v)
			store(0, 768+8*i)
		}
	}

	m.code = append(m.code,
		0x41, 0x54, 0x41, 0x55, 0x41, 0x56, 0x41, 0x57, 0x53, 0x55,
		0x48, 0x81, 0xec, 0x90, 3, 0, 0, // 912 bytes
		0x49, 0x89, 0xfc, 0x4d, 0x8b, 0x2c, 0x24, 0x4d, 0x89, 0xee, 0x49, 0x83, 0xc4, 8,
		0x45, 0x31, 0xff,
	)
	store(6, 896) // variant flag in RSI
	m.code = append(m.code, 0x48, 0x85, 0xf6)
	if err := m.emitConditionalJump(0x84, init384); err != nil {
		return err
	}
	initState([8]uint64{0x6a09e667f3bcc908, 0xbb67ae8584caa73b, 0x3c6ef372fe94f82b, 0xa54ff53a5f1d36f1, 0x510e527fade682d1, 0x9b05688c2b3e6c1f, 0x1f83d9abfb41bd6b, 0x5be0cd19137e2179})
	if err := m.emitJump(initialized); err != nil {
		return err
	}
	if err := m.bind(init384); err != nil {
		return err
	}
	initState([8]uint64{0xcbbb9d5dc1059ed8, 0x629a292a367cd507, 0x9159015a3070dd17, 0x152fecd8f70e5939, 0x67332667ffc00b31, 0x8eb44a8768581511, 0xdb0c2e0d64f98fa7, 0x47b5481dbefa4fa4})
	if err := m.bind(initialized); err != nil {
		return err
	}
	if err := m.bind(next); err != nil {
		return err
	}
	m.code = append(m.code, 0x49, 0x81, 0xfd, 128, 0, 0, 0)
	if err := m.emitConditionalJump(0x83, full); err != nil {
		return err
	}
	if err := m.emitJump(tail); err != nil {
		return err
	}
	if err := m.bind(full); err != nil {
		return err
	}
	m.code = append(m.code, 0x4c, 0x89, 0xe5, 0x49, 0x81, 0xc4, 128, 0, 0, 0, 0x49, 0x81, 0xed, 128, 0, 0, 0)
	if err := m.emitJump(compress); err != nil {
		return err
	}
	if err := m.bind(tail); err != nil {
		return err
	}
	zeroBlock()
	m.code = append(m.code, 0x48, 0x8d, 0xbc, 0x24)
	emit32(640)
	m.code = append(m.code, 0x4c, 0x89, 0xe6, 0x4c, 0x89, 0xe9, 0xf3, 0xa4, 0xc6, 0x07, 0x80, 0x41, 0xbf, 2, 0, 0, 0, 0x49, 0x83, 0xfd, 112)
	if err := m.emitConditionalJump(0x82, length); err != nil {
		return err
	}
	m.code = append(m.code, 0x41, 0xbf, 1, 0, 0, 0)
	blockAddress()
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
	// SHA-512 encodes the bit length as a 128-bit big-endian integer.
	m.code = append(m.code, 0x4c, 0x89, 0xf0, 0x48, 0xc1, 0xe8, 61)
	bswap(0)
	store(0, 752)
	m.code = append(m.code, 0x4c, 0x89, 0xf0, 0x48, 0xc1, 0xe0, 3)
	bswap(0)
	store(0, 760)
	blockAddress()
	if err := m.bind(compress); err != nil {
		return err
	}
	for i := 0; i < 16; i++ {
		m.code = append(m.code, 0x48, 0x8b, 0x85)
		emit32(uint32(8 * i))
		bswap(0)
		store(0, 8*i)
	}
	for i := 16; i < 80; i++ {
		load(0, 8*(i-15))
		mov(1, 0)
		rotate(1, 1)
		mov(2, 0)
		rotate(2, 8)
		alu(0x31, 1, 2)
		mov(2, 0)
		shift(2, 7)
		alu(0x31, 1, 2)
		load(0, 8*(i-2))
		mov(2, 0)
		rotate(2, 19)
		mov(3, 0)
		rotate(3, 61)
		alu(0x31, 2, 3)
		mov(3, 0)
		shift(3, 6)
		alu(0x31, 2, 3)
		alu(0x01, 2, 1)
		stack(0x03, 2, 8*(i-7))
		stack(0x03, 2, 8*(i-16))
		store(2, 8*i)
	}
	for i := 0; i < 8; i++ {
		load(0, 768+8*i)
		store(0, 832+8*i)
	}
	slots := [8]int{832, 840, 848, 856, 864, 872, 880, 888}
	for i, k := range nativeSHA512Constants {
		a, b, c, d, e, f, g, h := slots[0], slots[1], slots[2], slots[3], slots[4], slots[5], slots[6], slots[7]
		load(0, h)
		load(1, e)
		mov(2, 1)
		rotate(1, 14)
		rotate(2, 18)
		alu(0x31, 1, 2)
		load(2, e)
		rotate(2, 41)
		alu(0x31, 1, 2)
		alu(0x01, 0, 1)
		load(1, e)
		stack(0x23, 1, f)
		load(2, e)
		m.code = append(m.code, 0x48, 0xf7, 0xd2)
		stack(0x23, 2, g)
		alu(0x31, 1, 2)
		alu(0x01, 0, 1)
		m.code = append(m.code, 0x48, 0xbb)
		emit64(k)
		alu(0x01, 0, 3)
		stack(0x03, 0, 8*i)
		load(1, a)
		mov(2, 1)
		rotate(1, 28)
		rotate(2, 34)
		alu(0x31, 1, 2)
		load(2, a)
		rotate(2, 39)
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
		stack(0x03, 0, 768+8*i)
		store(0, 768+8*i)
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
	if err := m.bind(output); err != nil {
		return err
	}
	for i := 0; i < 8; i++ {
		load(0, 768+8*i)
		bswap(0)
		store(0, 640+8*i)
	}
	m.code = append(m.code, 0x48, 0x8d, 0xbc, 0x24)
	emit32(640)
	load(0, 896)
	m.code = append(m.code, 0x85, 0xc0, 0xbe, 48, 0, 0, 0)
	if err := m.emitConditionalJump(0x84, sizeReady); err != nil {
		return err
	}
	m.code = append(m.code, 0xbe, 64, 0, 0, 0)
	if err := m.bind(sizeReady); err != nil {
		return err
	}
	if err := m.emitLabelCall(m.stringAllocLabel); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x81, 0xc4, 0x90, 3, 0, 0, 0x5d, 0x5b, 0x41, 0x5f, 0x41, 0x5e, 0x41, 0x5d, 0x41, 0x5c, 0xc3)
	return nil
}
