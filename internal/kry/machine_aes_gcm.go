package kry

import "encoding/binary"

// The direct AES-GCM path uses AES-NI for AES-256 block operations. GHASH is
// emitted as a branchless baseline x86-64 routine, so it does not need PCLMUL.
// The helper checks AES-NI at runtime and returns a Result error on older CPUs.

func appendAESDisp(code []byte, displacement int32) []byte {
	var encoded [4]byte
	binary.LittleEndian.PutUint32(encoded[:], uint32(displacement))
	return append(code, encoded[:]...)
}

func (m *directMachine) emitAESXMMMem(prefix byte, opcode []byte, xmm, base byte, displacement int32) {
	if prefix != 0 {
		m.code = append(m.code, prefix)
	}
	rex := byte(0x40)
	if xmm&8 != 0 {
		rex |= 0x04
	}
	if base&8 != 0 {
		rex |= 0x01
	}
	if rex != 0x40 {
		m.code = append(m.code, rex)
	}
	m.code = append(m.code, opcode...)
	m.code = append(m.code, 0x80|((xmm&7)<<3)|(base&7))
	if base&7 == 4 {
		m.code = append(m.code, 0x24)
	}
	m.code = appendAESDisp(m.code, displacement)
}

func (m *directMachine) emitAESXMMReg(opcode []byte, destination, source byte) {
	m.code = append(m.code, opcode...)
	m.code = append(m.code, 0xc0|((destination&7)<<3)|(source&7))
}

func (m *directMachine) emitAESMovZX8(destination, base byte, displacement int32) {
	rex := byte(0x40)
	if destination&8 != 0 {
		rex |= 0x04
	}
	if base&8 != 0 {
		rex |= 0x01
	}
	if rex != 0x40 {
		m.code = append(m.code, rex)
	}
	m.code = append(m.code, 0x0f, 0xb6, 0x80|((destination&7)<<3)|(base&7))
	if base&7 == 4 {
		m.code = append(m.code, 0x24)
	}
	m.code = appendAESDisp(m.code, displacement)
}

func (m *directMachine) emitAESStore8(base, source byte, displacement int32) {
	rex := byte(0x40)
	if source&8 != 0 {
		rex |= 0x04
	}
	if base&8 != 0 {
		rex |= 0x01
	}
	if rex != 0x40 {
		m.code = append(m.code, rex)
	}
	m.code = append(m.code, 0x88, 0x80|((source&7)<<3)|(base&7))
	if base&7 == 4 {
		m.code = append(m.code, 0x24)
	}
	m.code = appendAESDisp(m.code, displacement)
}

func (m *directMachine) emitAESMemReg(opcode byte, wide bool, register, base byte, index int8, displacement int32) {
	rex := byte(0x40)
	if wide {
		rex |= 0x08
	}
	if register&8 != 0 {
		rex |= 0x04
	}
	if index >= 0 && byte(index)&8 != 0 {
		rex |= 0x02
	}
	if base&8 != 0 {
		rex |= 0x01
	}
	if rex != 0x40 {
		m.code = append(m.code, rex)
	}
	m.code = append(m.code, opcode, 0x80|((register&7)<<3)|(base&7))
	if index >= 0 || base&7 == 4 {
		indexBits := byte(4)
		if index >= 0 {
			indexBits = byte(index) & 7
		}
		m.code = append(m.code, (indexBits<<3)|(base&7))
	}
	m.code = appendAESDisp(m.code, displacement)
}

func (m *directMachine) emitAESMovZX8Index(destination, base, index byte) {
	rex := byte(0x40)
	if destination&8 != 0 {
		rex |= 0x04
	}
	if index&8 != 0 {
		rex |= 0x02
	}
	if base&8 != 0 {
		rex |= 0x01
	}
	if rex != 0x40 {
		m.code = append(m.code, rex)
	}
	m.code = append(m.code, 0x0f, 0xb6, 0x04|((destination&7)<<3), ((index&7)<<3)|(base&7))
}

func (m *directMachine) emitAESStore8Index(base, index, source byte) {
	rex := byte(0x40)
	if source&8 != 0 {
		rex |= 0x04
	}
	if index&8 != 0 {
		rex |= 0x02
	}
	if base&8 != 0 {
		rex |= 0x01
	}
	if rex != 0x40 {
		m.code = append(m.code, rex)
	}
	modRM := byte(0x04 | ((source & 7) << 3))
	if base&7 == 5 {
		// [rbp]/[r13] with mod=00 means disp32-only, so encode a zero disp8.
		modRM |= 0x40
	}
	m.code = append(m.code, 0x88, modRM, ((index&7)<<3)|(base&7))
	if base&7 == 5 {
		m.code = append(m.code, 0)
	}
}

func (m *directMachine) emitAESLEAIndex(destination, base, index byte) {
	rex := byte(0x48)
	if destination&8 != 0 {
		rex |= 0x04
	}
	if index&8 != 0 {
		rex |= 0x02
	}
	if base&8 != 0 {
		rex |= 0x01
	}
	m.code = append(m.code, rex, 0x8d, 0x04|((destination&7)<<3), ((index&7)<<3)|(base&7))
}

func (m *directMachine) emitAESLoadStack64(destination byte, offset int32) {
	m.emitAESMemReg(0x8b, true, destination, 4, -1, offset)
}

func (m *directMachine) emitAESStoreStack64(source byte, offset int32) {
	m.emitAESMemReg(0x89, true, source, 4, -1, offset)
}

func (m *directMachine) emitAESMovStackImm64(offset int32, value uint32) {
	m.code = append(m.code, 0x48, 0xc7, 0x84, 0x24)
	m.code = appendAESDisp(m.code, offset)
	var encoded [4]byte
	binary.LittleEndian.PutUint32(encoded[:], value)
	m.code = append(m.code, encoded[:]...)
}

func (m *directMachine) emitAESEncryptBlockRuntime() error {
	if err := m.bind(m.aesEncryptBlockLabel); err != nil {
		return err
	}
	// rdi=expanded 240-byte AES-256 key, rsi=input block, rdx=output block.
	m.emitAESXMMMem(0xf3, []byte{0x0f, 0x6f}, 0, 6, 0) // movdqu xmm0,[rsi]
	m.emitAESXMMMem(0xf3, []byte{0x0f, 0x6f}, 1, 7, 0) // movdqu xmm1,[rdi]
	m.emitAESXMMReg([]byte{0x66, 0x0f, 0xef}, 0, 1)
	for round := 1; round <= 14; round++ {
		m.emitAESXMMMem(0xf3, []byte{0x0f, 0x6f}, 1, 7, int32(round*16))
		if round == 14 {
			m.emitAESXMMReg([]byte{0x66, 0x0f, 0x38, 0xdd}, 0, 1) // aesenclast
		} else {
			m.emitAESXMMReg([]byte{0x66, 0x0f, 0x38, 0xdc}, 0, 1) // aesenc
		}
	}
	m.emitAESXMMMem(0xf3, []byte{0x0f, 0x7f}, 0, 2, 0) // movdqu [rdx],xmm0
	m.code = append(m.code, 0xc3)
	return nil
}

func (m *directMachine) emitAESExpandKeyRuntime() error {
	if err := m.bind(m.aesExpandKeyLabel); err != nil {
		return err
	}
	// rdi=32-byte key, rsi=240-byte schedule. AESKEYGENASSIST expands the
	// schedule in pairs of 128-bit round keys.
	m.code = append(m.code, 0x41, 0x54, 0x41, 0x55, 0x49, 0x89, 0xfc, 0x49, 0x89, 0xf5)
	m.emitAESXMMMem(0xf3, []byte{0x0f, 0x6f}, 0, 12, 0)
	m.emitAESXMMMem(0xf3, []byte{0x0f, 0x6f}, 1, 12, 16)
	m.emitAESXMMMem(0xf3, []byte{0x0f, 0x7f}, 0, 13, 0)
	m.emitAESXMMMem(0xf3, []byte{0x0f, 0x7f}, 1, 13, 16)

	shiftXor := func(destination byte) {
		m.emitAESXMMReg([]byte{0x66, 0x0f, 0x6f}, 3, destination) // movdqa xmm3,xmmN
		m.emitAESXMMReg([]byte{0x66, 0x0f, 0x73}, 7, 3)           // patched below: pslldq xmm3,4
		m.code = append(m.code, 4)
		m.emitAESXMMReg([]byte{0x66, 0x0f, 0xef}, destination, 3)
		m.emitAESXMMReg([]byte{0x66, 0x0f, 0x6f}, 3, destination)
		m.emitAESXMMReg([]byte{0x66, 0x0f, 0x73}, 7, 3)
		m.code = append(m.code, 4)
		m.emitAESXMMReg([]byte{0x66, 0x0f, 0xef}, destination, 3)
		m.emitAESXMMReg([]byte{0x66, 0x0f, 0x6f}, 3, destination)
		m.emitAESXMMReg([]byte{0x66, 0x0f, 0x73}, 7, 3)
		m.code = append(m.code, 4)
		m.emitAESXMMReg([]byte{0x66, 0x0f, 0xef}, destination, 3)
	}

	for pair, rcon := range []byte{0x01, 0x02, 0x04, 0x08, 0x10, 0x20, 0x40} {
		m.code = append(m.code, 0x66, 0x0f, 0x3a, 0xdf, 0xd1, rcon) // aeskeygenassist xmm2,xmm1,imm
		m.code = append(m.code, 0x66, 0x0f, 0x70, 0xd2, 0xff)       // pshufd xmm2,xmm2,0xff
		shiftXor(0)
		m.emitAESXMMReg([]byte{0x66, 0x0f, 0xef}, 0, 2)
		m.emitAESXMMMem(0xf3, []byte{0x0f, 0x7f}, 0, 13, int32(32+pair*32))
		if pair == 6 {
			break
		}
		m.code = append(m.code, 0x66, 0x0f, 0x3a, 0xdf, 0xd0, 0x00) // aeskeygenassist xmm2,xmm0,0
		m.code = append(m.code, 0x66, 0x0f, 0x70, 0xd2, 0xaa)       // pshufd xmm2,xmm2,0xaa
		shiftXor(1)
		m.emitAESXMMReg([]byte{0x66, 0x0f, 0xef}, 1, 2)
		m.emitAESXMMMem(0xf3, []byte{0x0f, 0x7f}, 1, 13, int32(48+pair*32))
	}
	m.code = append(m.code, 0x41, 0x5d, 0x41, 0x5c, 0xc3)
	return nil
}

func (m *directMachine) emitAESGFMultiplyRuntime() error {
	if err := m.bind(m.aesGFMultiplyLabel); err != nil {
		return err
	}
	// rdi=x, rsi=y. Multiplication is branchless with respect to x and H.
	outer := m.newLabel()
	m.code = append(m.code,
		0x53, 0x55, 0x56, 0x57, 0x41, 0x54, 0x41, 0x55, 0x41, 0x56, 0x41, 0x57,
		0x48, 0x83, 0xec, 0x20,
		0x49, 0x89, 0xfc, 0x49, 0x89, 0xf5,
		0x4c, 0x8d, 0x74, 0x24, 0x10, // r14=&v
		0x4c, 0x8d, 0x3c, 0x24, // r15=&z
		0x31, 0xc0, 0x4c, 0x89, 0xff, 0xb9, 16, 0, 0, 0, 0xf3, 0xaa,
		0x4c, 0x89, 0xf7, 0x4c, 0x89, 0xee, 0xb9, 16, 0, 0, 0, 0xf3, 0xa4,
		0x31, 0xed,
	)
	if err := m.bind(outer); err != nil {
		return err
	}
	// Select one bit of x and make an all-zero/all-one byte mask.
	m.code = append(m.code,
		0x48, 0x89, 0xe8, 0x48, 0x89, 0xc1, 0x48, 0xc1, 0xe9, 0x03,
		0x41, 0x0f, 0xb6, 0x14, 0x0c, // movzx edx,byte [r12+rcx]
		0x89, 0xe8, 0x83, 0xe0, 0x07, 0xb9, 7, 0, 0, 0, 0x29, 0xc1,
		0xd3, 0xea, 0x83, 0xe2, 0x01, 0xf7, 0xda, 0x41, 0x89, 0xd0, // r8d=mask
	)
	for index := int32(0); index < 16; index++ {
		m.emitAESMovZX8(0, 14, index)
		m.code = append(m.code, 0x44, 0x20, 0xc0) // and al,r8b
		m.emitAESMovZX8(1, 15, index)
		m.code = append(m.code, 0x30, 0xc1) // xor cl,al
		m.emitAESStore8(15, 1, index)
	}
	// Save v[15]&1 as a reduction mask, then shift the 128-bit value right.
	m.emitAESMovZX8(0, 14, 15)
	m.code = append(m.code, 0x83, 0xe0, 1, 0xf7, 0xd8, 0x41, 0x89, 0xc0)
	for index := int32(15); index > 0; index-- {
		m.emitAESMovZX8(0, 14, index)
		m.code = append(m.code, 0xd0, 0xe8) // shr al,1
		m.emitAESMovZX8(1, 14, index-1)
		m.code = append(m.code, 0x80, 0xe1, 1, 0xc0, 0xe1, 7, 0x08, 0xc8) // insert next byte's high bit
		m.emitAESStore8(14, 0, index)
	}
	m.emitAESMovZX8(0, 14, 0)
	m.code = append(m.code, 0xd0, 0xe8, 0x41, 0x81, 0xe0, 0xe1, 0, 0, 0, 0x44, 0x30, 0xc0)
	m.emitAESStore8(14, 0, 0)
	m.code = append(m.code, 0x48, 0xff, 0xc5, 0x48, 0x81, 0xfd, 128, 0, 0, 0)
	if err := m.emitConditionalJump(0x85, outer); err != nil {
		return err
	}
	m.code = append(m.code, 0x4c, 0x89, 0xe7, 0x4c, 0x89, 0xfe, 0xb9, 16, 0, 0, 0, 0xf3, 0xa4)
	m.code = append(m.code, 0x48, 0x83, 0xc4, 0x20, 0x41, 0x5f, 0x41, 0x5e, 0x41, 0x5d, 0x41, 0x5c, 0x5f, 0x5e, 0x5d, 0x5b, 0xc3)
	return nil
}

func (m *directMachine) emitAESGCMCTR(inputOffset, outputOffset, lengthOffset, nonceOffset, counterOffset, streamOffset int32) error {
	outer, inner, innerDone, done := m.newLabel(), m.newLabel(), m.newLabel(), m.newLabel()
	m.emitAESLoadStack64(12, inputOffset)
	m.emitAESLoadStack64(13, outputOffset)
	m.emitAESLoadStack64(5, lengthOffset) // rbp=byte count
	m.emitAESMemReg(0x8d, true, 14, 4, -1, streamOffset)
	m.code = append(m.code, 0x45, 0x31, 0xff) // r15=offset 0
	m.emitAESMemReg(0x8d, true, 7, 4, -1, counterOffset)
	m.emitAESLoadStack64(6, nonceOffset)
	m.code = append(m.code, 0xb9, 12, 0, 0, 0, 0xf3, 0xa4)
	m.code = append(m.code, 0xc7, 0x84, 0x24)
	m.code = appendAESDisp(m.code, counterOffset+12)
	m.code = append(m.code, 0x00, 0x00, 0x00, 0x01)
	if err := m.bind(outer); err != nil {
		return err
	}
	m.code = append(m.code, 0x49, 0x39, 0xef) // cmp r15,rbp
	if err := m.emitConditionalJump(0x83, done); err != nil {
		return err
	}
	// Increment the low 32-bit counter in network byte order.
	m.code = append(m.code, 0x8b, 0x84, 0x24)
	m.code = appendAESDisp(m.code, counterOffset+12)
	m.code = append(m.code, 0x0f, 0xc8, 0x83, 0xc0, 1, 0x0f, 0xc8, 0x89, 0x84, 0x24)
	m.code = appendAESDisp(m.code, counterOffset+12)
	m.code = append(m.code, 0x48, 0x89, 0xe7)
	m.emitAESMemReg(0x8d, true, 6, 4, -1, counterOffset)
	m.emitAESMemReg(0x8d, true, 2, 4, -1, streamOffset)
	if err := m.emitLabelCall(m.aesEncryptBlockLabel); err != nil {
		return err
	}
	m.code = append(m.code, 0x31, 0xdb) // ebx=byte index
	if err := m.bind(inner); err != nil {
		return err
	}
	m.emitAESLEAIndex(0, 15, 3)               // rax=offset+index
	m.code = append(m.code, 0x48, 0x39, 0xe8) // cmp rax,rbp
	if err := m.emitConditionalJump(0x83, innerDone); err != nil {
		return err
	}
	m.emitAESMovZX8Index(2, 12, 0)      // dl=input[offset+index]
	m.emitAESMovZX8Index(1, 14, 3)      // cl=stream[index]
	m.code = append(m.code, 0x30, 0xca) // xor dl,cl
	m.emitAESStore8Index(13, 0, 2)      // output[offset+index]=dl
	m.code = append(m.code, 0xff, 0xc3, 0x83, 0xfb, 16)
	if err := m.emitConditionalJump(0x82, inner); err != nil {
		return err
	}
	if err := m.bind(innerDone); err != nil {
		return err
	}
	m.code = append(m.code, 0x49, 0x83, 0xc7, 16)
	if err := m.emitJump(outer); err != nil {
		return err
	}
	return m.bind(done)
}

func (m *directMachine) emitAESGCMHash(cipherOffset, lengthOffset, hOffset, yOffset int32) error {
	outer, done := m.newLabel(), m.newLabel()
	m.emitAESMovStackImm64(yOffset, 0)
	m.emitAESMovStackImm64(yOffset+8, 0)
	m.emitAESLoadStack64(12, cipherOffset)
	m.emitAESLoadStack64(5, lengthOffset) // rbp=ciphertext byte count
	m.emitAESMemReg(0x8d, true, 14, 4, -1, yOffset)
	m.code = append(m.code, 0x45, 0x31, 0xff) // r15=offset 0
	if err := m.bind(outer); err != nil {
		return err
	}
	m.code = append(m.code, 0x49, 0x39, 0xef)
	if err := m.emitConditionalJump(0x83, done); err != nil {
		return err
	}
	m.code = append(m.code, 0x31, 0xdb) // ebx=byte index
	for index := 0; index < 16; index++ {
		byteDone := m.newLabel()
		m.emitAESLEAIndex(0, 15, 3)
		m.code = append(m.code, 0x48, 0x39, 0xe8)
		if err := m.emitConditionalJump(0x83, byteDone); err != nil {
			return err
		}
		m.emitAESMovZX8Index(2, 12, 0)      // dl=ciphertext[offset+index]
		m.emitAESMovZX8Index(1, 14, 3)      // cl=y[index]
		m.code = append(m.code, 0x30, 0xd1) // xor cl,dl
		m.emitAESStore8Index(14, 3, 1)
		m.code = append(m.code, 0xff, 0xc3)
		if err := m.bind(byteDone); err != nil {
			return err
		}
	}
	m.code = append(m.code, 0x4c, 0x89, 0xf7) // rdi=y
	m.emitAESMemReg(0x8d, true, 6, 4, -1, hOffset)
	if err := m.emitLabelCall(m.aesGFMultiplyLabel); err != nil {
		return err
	}
	m.code = append(m.code, 0x49, 0x83, 0xc7, 16)
	if err := m.emitJump(outer); err != nil {
		return err
	}
	if err := m.bind(done); err != nil {
		return err
	}
	// GHASH's final block contains the ciphertext bit length in its low 64 bits.
	m.emitAESLoadStack64(0, lengthOffset)
	m.code = append(m.code, 0x48, 0xc1, 0xe0, 3, 0x48, 0x0f, 0xc8, 0x49, 0x31, 0x46, 0x08)
	m.code = append(m.code, 0x4c, 0x89, 0xf7)
	m.emitAESMemReg(0x8d, true, 6, 4, -1, hOffset)
	return m.emitLabelCall(m.aesGFMultiplyLabel)
}

func (m *directMachine) emitAESGCMTag(nonceOffset, keyOffset, yOffset, counterOffset, tagOffset int32) error {
	// Rebuild J0 = nonce || 1, encrypt it, then XOR GHASH's accumulator.
	m.emitAESMemReg(0x8d, true, 7, 4, -1, counterOffset)
	m.emitAESLoadStack64(6, nonceOffset)
	m.code = append(m.code, 0xb9, 12, 0, 0, 0, 0xf3, 0xa4)
	m.code = append(m.code, 0xc7, 0x84, 0x24)
	m.code = appendAESDisp(m.code, counterOffset+12)
	m.code = append(m.code, 0x00, 0x00, 0x00, 0x01)
	m.code = append(m.code, 0x48, 0x89, 0xe7)
	m.emitAESMemReg(0x8d, true, 6, 4, -1, counterOffset)
	m.emitAESMemReg(0x8d, true, 2, 4, -1, tagOffset)
	if err := m.emitLabelCall(m.aesEncryptBlockLabel); err != nil {
		return err
	}
	for index := int32(0); index < 16; index++ {
		m.emitAESMovZX8(0, 4, tagOffset+index)
		m.emitAESMovZX8(1, 4, yOffset+index)
		m.code = append(m.code, 0x30, 0xc8)
		m.emitAESStore8(4, 0, tagOffset+index)
	}
	_ = keyOffset // the schedule base is rsp and is passed directly to AES block.
	return nil
}

func (m *directMachine) emitAESGCMAllocate(lengthOffset, objectOffset, dataOffset int32, overflowLabel int) error {
	m.emitAESLoadStack64(0, lengthOffset)
	m.code = append(m.code, 0x48, 0x83, 0xc0, 8)
	if err := m.emitConditionalJump(0x82, overflowLabel); err != nil {
		return err
	}
	if err := m.emitELFHeapAllocCall(); err != nil {
		return err
	}
	m.emitAESStoreStack64(0, objectOffset)
	m.emitAESLoadStack64(1, lengthOffset)
	m.code = append(m.code, 0x48, 0x89, 0x08, 0x48, 0x83, 0xc0, 8)
	m.emitAESStoreStack64(0, dataOffset)
	return nil
}

func (m *directMachine) emitAESGCMCopyTag(outputOffset, lengthOffset, tagOffset int32) error {
	m.emitAESLoadStack64(7, outputOffset)
	m.emitAESLoadStack64(0, lengthOffset)
	m.code = append(m.code, 0x48, 0x01, 0xc7)
	m.emitAESMemReg(0x8d, true, 6, 4, -1, tagOffset)
	m.code = append(m.code, 0xb9, 16, 0, 0, 0, 0xf3, 0xa4)
	return nil
}

func (m *directMachine) emitAESGCMCompareTag(inputOffset, lengthOffset, tagOffset int32, failureLabel int) error {
	m.emitAESLoadStack64(12, inputOffset)
	m.emitAESLoadStack64(5, lengthOffset)
	m.code = append(m.code, 0x49, 0x01, 0xec) // r12 += ciphertext length
	m.emitAESMemReg(0x8d, true, 14, 4, -1, tagOffset)
	m.code = append(m.code, 0x31, 0xc0) // diff accumulator
	for index := int32(0); index < 16; index++ {
		m.emitAESMovZX8(2, 12, index)
		m.emitAESMovZX8(1, 14, index)
		m.code = append(m.code, 0x31, 0xca, 0x09, 0xd0) // diff |= input ^ expected
	}
	m.code = append(m.code, 0x85, 0xc0)
	return m.emitConditionalJump(0x85, failureLabel)
}

func (builder *kirDirectBuilder) emitAESGCM(args []*KIRExpr, decrypt bool) error {
	for _, argument := range args {
		if err := builder.emitExpr(argument); err != nil {
			return err
		}
		builder.machine.code = append(builder.machine.code, 0x50)
	}
	machine := builder.machine
	// Restore the internal helper's key, nonce, data, operation argument order.
	machine.code = append(machine.code, 0x5a, 0x5e, 0x5f, 0xb9, 0, 0, 0, 0)
	if decrypt {
		machine.code[len(machine.code)-4] = 1
	}
	machine.aesGCMUsed, machine.hostRuntimeUsed = true, true
	machine.boxRuntimeUsed, machine.heapAllocUsed = true, true
	return machine.emitLabelCall(machine.aesGCMLabel)
}

func (lowerer *kirPEMachine) emitAESGCM(args []MIRRef, decrypt bool) error {
	machine := lowerer.machine
	for _, argument := range args {
		if err := lowerer.emitExpr(argument); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50)
		machine.windowsStackDepth += 8
	}
	machine.code = append(machine.code, 0x5a, 0x5e, 0x5f, 0xb9, 0, 0, 0, 0)
	if decrypt {
		machine.code[len(machine.code)-4] = 1
	}
	machine.windowsStackDepth -= len(args) * 8
	machine.aesGCMUsed = true
	machine.boxRuntimeUsed, machine.heapAllocUsed = true, true
	return machine.emitLabelCall(machine.aesGCMLabel)
}

func (m *directMachine) emitAESGCMRuntime() error {
	if err := m.bind(m.aesGCMLabel); err != nil {
		return err
	}
	const (
		roundKeys  = 0
		hValue     = 240
		counter    = 256
		stream     = 272
		yValue     = 288
		tag        = 336
		inputLen   = 352
		dataLen    = 360
		outObject  = 368
		inputData  = 376
		nonceData  = 384
		keyData    = 392
		outputData = 400
		cipherData = 408
		outLen     = 424
	)
	noAES, badKey, badNonce, shortCiphertext := m.newLabel(), m.newLabel(), m.newLabel(), m.newLabel()
	tooLarge, lengthReady, encrypt, decryptWork, authFailed := m.newLabel(), m.newLabel(), m.newLabel(), m.newLabel(), m.newLabel()
	readyToBox := m.newLabel()
	successTag, errorTag := uint64(1), uint64(0)
	if m.windowsABI {
		successTag, errorTag = 0, 1
	}
	// Internal helper ABI: rdi=key Bytes, rsi=nonce Bytes, rdx=input Bytes,
	// rcx=1 for decrypt. The fixed 456-byte frame owns the schedule and blocks.
	m.code = append(m.code,
		0x53, 0x55, 0x56, 0x57, 0x41, 0x54, 0x41, 0x55, 0x41, 0x56, 0x41, 0x57,
		0x48, 0x81, 0xec, 0xc8, 0x01, 0x00, 0x00,
		0x49, 0x89, 0xfc, 0x49, 0x89, 0xf5, 0x49, 0x89, 0xd6, 0x49, 0x89, 0xcf,
		0xb8, 1, 0, 0, 0, 0x0f, 0xa2, 0xf7, 0xc1, 0x00, 0x00, 0x00, 0x02,
	)
	if err := m.emitConditionalJump(0x84, noAES); err != nil {
		return err
	}
	m.code = append(m.code, 0x49, 0x8b, 0x04, 0x24, 0x48, 0x83, 0xf8, 32)
	if err := m.emitConditionalJump(0x85, badKey); err != nil {
		return err
	}
	m.code = append(m.code, 0x49, 0x8b, 0x45, 0x00, 0x48, 0x83, 0xf8, 12)
	if err := m.emitConditionalJump(0x85, badNonce); err != nil {
		return err
	}
	m.code = append(m.code, 0x49, 0x8b, 0x06)
	m.emitAESStoreStack64(0, inputLen)
	m.code = append(m.code, 0x4d, 0x85, 0xff)
	if err := m.emitConditionalJump(0x84, encrypt); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x83, 0xf8, 16)
	if err := m.emitConditionalJump(0x82, shortCiphertext); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x83, 0xe8, 16)
	m.emitAESStoreStack64(0, dataLen)
	m.emitAESStoreStack64(0, outLen)
	if err := m.emitJump(lengthReady); err != nil {
		return err
	}
	if err := m.bind(encrypt); err != nil {
		return err
	}
	m.emitAESStoreStack64(0, dataLen)
	m.code = append(m.code, 0x48, 0x83, 0xc0, 16)
	if err := m.emitConditionalJump(0x82, tooLarge); err != nil {
		return err
	}
	m.emitAESStoreStack64(0, outLen)
	if err := m.bind(lengthReady); err != nil {
		return err
	}
	// Record data pointers and expand the key before performing any allocation.
	m.code = append(m.code, 0x49, 0x8d, 0x44, 0x24, 0x08)
	m.emitAESStoreStack64(0, keyData)
	m.code = append(m.code, 0x49, 0x8d, 0x45, 0x08)
	m.emitAESStoreStack64(0, nonceData)
	m.code = append(m.code, 0x49, 0x8d, 0x46, 0x08)
	m.emitAESStoreStack64(0, inputData)
	m.emitAESLoadStack64(7, keyData)
	m.code = append(m.code, 0x48, 0x89, 0xe6)
	if err := m.emitLabelCall(m.aesExpandKeyLabel); err != nil {
		return err
	}
	// H = AES_K(0^128).
	m.emitAESMovStackImm64(tag, 0)
	m.emitAESMovStackImm64(tag+8, 0)
	m.code = append(m.code, 0x48, 0x89, 0xe7)
	m.emitAESMemReg(0x8d, true, 6, 4, -1, tag)
	m.emitAESMemReg(0x8d, true, 2, 4, -1, hValue)
	if err := m.emitLabelCall(m.aesEncryptBlockLabel); err != nil {
		return err
	}

	// Encryption allocates ciphertext first; decryption authenticates first.
	m.code = append(m.code, 0x4d, 0x85, 0xff)
	if err := m.emitConditionalJump(0x85, decryptWork); err != nil {
		return err
	}
	if err := m.emitAESGCMAllocate(outLen, outObject, outputData, tooLarge); err != nil {
		return err
	}
	m.emitAESLoadStack64(0, outputData)
	m.emitAESStoreStack64(0, cipherData)
	if err := m.emitAESGCMCTR(inputData, outputData, dataLen, nonceData, counter, stream); err != nil {
		return err
	}
	if err := m.emitAESGCMHash(cipherData, dataLen, hValue, yValue); err != nil {
		return err
	}
	if err := m.emitAESGCMTag(nonceData, roundKeys, yValue, counter, tag); err != nil {
		return err
	}
	if err := m.emitAESGCMCopyTag(outputData, dataLen, tag); err != nil {
		return err
	}
	m.emitAESLoadStack64(0, outObject)
	if err := m.emitBoxCall(successTag); err != nil {
		return err
	}
	if err := m.emitJump(readyToBox); err != nil {
		return err
	}

	if err := m.bind(decryptWork); err != nil {
		return err
	}
	m.emitAESLoadStack64(0, inputData)
	m.emitAESStoreStack64(0, cipherData)
	if err := m.emitAESGCMHash(cipherData, dataLen, hValue, yValue); err != nil {
		return err
	}
	if err := m.emitAESGCMTag(nonceData, roundKeys, yValue, counter, tag); err != nil {
		return err
	}
	if err := m.emitAESGCMCompareTag(inputData, dataLen, tag, authFailed); err != nil {
		return err
	}
	if err := m.emitAESGCMAllocate(outLen, outObject, outputData, tooLarge); err != nil {
		return err
	}
	if err := m.emitAESGCMCTR(inputData, outputData, dataLen, nonceData, counter, stream); err != nil {
		return err
	}
	m.emitAESLoadStack64(0, outObject)
	if err := m.emitBoxCall(successTag); err != nil {
		return err
	}
	if err := m.emitJump(readyToBox); err != nil {
		return err
	}

	for _, failure := range []struct {
		label   int
		message string
	}{
		{noAES, "AES-GCM requires AES-NI"},
		{badKey, "AES-256-GCM key must be 32 bytes"},
		{badNonce, "AES-GCM nonce must be 12 bytes"},
		{shortCiphertext, "AES-GCM authentication failed"},
		{authFailed, "AES-GCM authentication failed"},
		{tooLarge, "AES-GCM input is too large"},
	} {
		if err := m.bind(failure.label); err != nil {
			return err
		}
		m.emitStringAddress(failure.message)
		if err := m.emitBoxCall(errorTag); err != nil {
			return err
		}
		if err := m.emitJump(readyToBox); err != nil {
			return err
		}
	}
	if err := m.bind(readyToBox); err != nil {
		return err
	}
	m.code = append(m.code,
		0x48, 0x81, 0xc4, 0xc8, 0x01, 0x00, 0x00,
		0x41, 0x5f, 0x41, 0x5e, 0x41, 0x5d, 0x41, 0x5c, 0x5f, 0x5e, 0x5d, 0x5b, 0xc3,
	)
	return nil
}
