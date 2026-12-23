// Emit filepath.Join for the Linux target. Each input component is scanned
// once and the output is normalized in its final allocation.
package kry

import "encoding/binary"

func (m *directMachine) emitFSJoinPathRuntime() error {
	if err := m.bind(m.fsJoinPathLabel); err != nil {
		return err
	}
	var emitErr error
	bind := func(label int) {
		if emitErr == nil {
			emitErr = m.bind(label)
		}
	}
	jump := func(label int) {
		if emitErr == nil {
			emitErr = m.emitJump(label)
		}
	}
	cond := func(op byte, label int) {
		if emitErr == nil {
			emitErr = m.emitConditionalJump(op, label)
		}
	}
	u32 := func(v uint32) {
		var b [4]byte
		binary.LittleEndian.PutUint32(b[:], v)
		m.code = append(m.code, b[:]...)
	}
	rex := func(reg, index, base byte) {
		m.code = append(m.code, 0x48|((reg>>3)&1)<<2|((index>>3)&1)<<1|((base>>3)&1))
	}
	mov := func(dst, src byte) { rex(src, 0, dst); m.code = append(m.code, 0x89, 0xc0|(src&7)<<3|(dst&7)) }
	alu := func(op, dst, src byte) { rex(src, 0, dst); m.code = append(m.code, op, 0xc0|(src&7)<<3|(dst&7)) }
	cmp := func(a, b byte) { alu(0x39, a, b) }
	add := func(a, b byte) { alu(0x01, a, b) }
	sub := func(a, b byte) { alu(0x29, a, b) }
	imm := func(op, reg byte, v int32) {
		rex(0, 0, reg)
		m.code = append(m.code, 0x81, 0xc0|op<<3|(reg&7))
		u32(uint32(v))
	}
	lea := func(dst, base byte, off int32) {
		rex(dst, 0, base)
		m.code = append(m.code, 0x8d, 0x80|(dst&7)<<3|(base&7))
		if base&7 == 4 {
			m.code = append(m.code, 0x24)
		}
		u32(uint32(off))
	}
	load := func(dst, base byte, off int32) {
		rex(dst, 0, base)
		m.code = append(m.code, 0x8b, 0x80|(dst&7)<<3|(base&7))
		if base&7 == 4 {
			m.code = append(m.code, 0x24)
		}
		u32(uint32(off))
	}
	store := func(base byte, off int32, src byte) {
		rex(src, 0, base)
		m.code = append(m.code, 0x89, 0x80|(src&7)<<3|(base&7))
		if base&7 == 4 {
			m.code = append(m.code, 0x24)
		}
		u32(uint32(off))
	}
	indexed := func(dst, base, index, scale byte, off int32) {
		rex(dst, index, base)
		m.code = append(m.code, 0x8b, 0x84|(dst&7)<<3, (scale<<6)|((index&7)<<3)|(base&7))
		u32(uint32(off))
	}
	byteMem := func(op, base byte, off int32, v byte) {
		if base >= 8 {
			m.code = append(m.code, 0x41)
		}
		m.code = append(m.code, op)
		if op == 0x80 {
			m.code = append(m.code, 0xb8|(base&7))
		} else {
			m.code = append(m.code, 0x80|(base&7))
		}
		if base&7 == 4 {
			m.code = append(m.code, 0x24)
		}
		u32(uint32(off))
		m.code = append(m.code, v)
	}
	cmpByte := func(base byte, off int32, v byte) { byteMem(0x80, base, off, v) }
	putByte := func(base byte, off int32, v byte) { byteMem(0xc6, base, off, v) }
	push := func(r byte) {
		if r >= 8 {
			m.code = append(m.code, 0x41)
		}
		m.code = append(m.code, 0x50|(r&7))
	}
	pop := func(r byte) {
		if r >= 8 {
			m.code = append(m.code, 0x41)
		}
		m.code = append(m.code, 0x58|(r&7))
	}
	// Register numbers follow the x86 encoding. R12=base, R13=parts,
	// R14=output start, R15=output cursor, RBX=part index.
	const rax, rcx, rdx, rbx, rsp, rbp, rsi, rdi, r8, r9, r10, r11, r12, r13, r14, r15 = 0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15
	sumLoop, sumDone := m.newLabel(), m.newLabel()
	part, base, selected, finishPart, done := m.newLabel(), m.newLabel(), m.newLabel(), m.newLabel(), m.newLabel()
	firstDone, relative, skip, segment, scan, scanned := m.newLabel(), m.newLabel(), m.newLabel(), m.newLabel(), m.newLabel(), m.newLabel()
	dotdot, back, found, noSep, remove, appendPart, copyPart, final := m.newLabel(), m.newLabel(), m.newLabel(), m.newLabel(), m.newLabel(), m.newLabel(), m.newLabel(), m.newLabel()
	for _, r := range []byte{rbx, rbp, r12, r13, r14, r15} {
		push(r)
	}
	mov(r12, rdi)
	mov(r13, rsi)
	load(rbx, r12, 0)
	imm(5, rbp, 0) // sub rbp,0 (initialized below)
	alu(0x31, rbp, rbp)
	bind(sumLoop)
	load(rax, r13, 0)
	cmp(rbp, rax)
	cond(0x83, sumDone)
	indexed(rax, r13, rbp, 3, 8)
	load(rax, rax, 0)
	add(rbx, rax)
	cond(0x82, m.trapLabel)
	imm(0, rbx, 1)
	cond(0x82, m.trapLabel)
	imm(0, rbp, 1)
	jump(sumLoop)
	bind(sumDone)
	mov(rax, rbx)
	imm(0, rax, 9)
	cond(0x82, m.trapLabel)
	if err := m.emitELFHeapAllocCall(); err != nil {
		return err
	}
	lea(r14, rax, 8)
	mov(r15, r14)
	imm(5, rsp, 16)
	putByte(rsp, 0, 1)
	putByte(rsp, 8, 0)
	m.code = append(m.code, 0x48, 0xc7, 0xc3, 0xff, 0xff, 0xff, 0xff)
	bind(part)
	imm(7, rbx, -1)
	cond(0x84, base)
	load(rax, r13, 0)
	cmp(rbx, rax)
	cond(0x83, done)
	indexed(rbp, r13, rbx, 3, 8)
	jump(selected)
	bind(base)
	mov(rbp, r12)
	bind(selected)
	load(r9, rbp, 0)
	imm(7, r9, 0)
	cond(0x84, finishPart)
	lea(r8, rbp, 8)
	add(r9, r8) // input end pointer
	cmpByte(rsp, 0, 0)
	cond(0x84, firstDone)
	putByte(rsp, 0, 0)
	cmpByte(r8, 0, '/')
	cond(0x85, relative)
	putByte(rsp, 8, 1)
	putByte(r15, 0, '/')
	imm(0, r15, 1)
	bind(relative)
	bind(firstDone)
	bind(skip)
	cmp(r8, r9)
	cond(0x83, finishPart)
	cmpByte(r8, 0, '/')
	cond(0x85, segment)
	imm(0, r8, 1)
	jump(skip)
	bind(segment)
	mov(r10, r8)
	bind(scan)
	cmp(r8, r9)
	cond(0x83, scanned)
	cmpByte(r8, 0, '/')
	cond(0x84, scanned)
	imm(0, r8, 1)
	jump(scan)
	bind(scanned)
	mov(r11, r8)
	sub(r11, r10)
	imm(7, r11, 1)
	cond(0x85, dotdot)
	cmpByte(r10, 0, '.')
	cond(0x84, skip)
	jump(appendPart)
	// A two-byte ".." component removes the preceding ordinary component.
	bind(dotdot)
	imm(7, r11, 2)
	cond(0x85, appendPart)
	cmpByte(r10, 0, '.')
	cond(0x85, appendPart)
	cmpByte(r10, 1, '.')
	cond(0x85, appendPart)
	cmp(r15, r14)
	cond(0x84, appendPart)
	cmpByte(rsp, 8, 0)
	cond(0x84, back)
	mov(rax, r15)
	sub(rax, r14)
	imm(7, rax, 1)
	cond(0x84, skip)
	bind(back)
	mov(rax, r15)
	mov(rcx, r14)
	mov(rdx, r14)
	loopBack := m.newLabel()
	bind(loopBack)
	cmp(rax, r14)
	cond(0x84, noSep)
	imm(5, rax, 1)
	cmpByte(rax, 0, '/')
	cond(0x84, found)
	jump(loopBack)
	bind(found)
	mov(rcx, rax)
	lea(rdx, rax, 1)
	bind(noSep)
	mov(rax, r15)
	sub(rax, rdx)
	imm(7, rax, 2)
	cond(0x85, remove)
	cmpByte(rdx, 0, '.')
	cond(0x85, remove)
	cmpByte(rdx, 1, '.')
	cond(0x84, appendPart)
	bind(remove)
	mov(r15, rcx)
	cmpByte(rsp, 8, 0)
	cond(0x84, skip)
	cmp(r15, r14)
	cond(0x85, skip)
	imm(0, r15, 1)
	jump(skip)
	bind(appendPart)
	cmp(r15, r14)
	cond(0x84, copyPart)
	cmpByte(r15, -1, '/')
	cond(0x84, copyPart)
	putByte(r15, 0, '/')
	imm(0, r15, 1)
	bind(copyPart)
	mov(rdi, r15)
	mov(rsi, r10)
	mov(rcx, r11)
	m.code = append(m.code, 0xf3, 0xa4)
	mov(r15, rdi)
	jump(skip)
	bind(finishPart)
	imm(0, rbx, 1)
	jump(part)
	bind(done)
	cmp(r15, r14)
	cond(0x85, final)
	cmpByte(rsp, 0, 0)
	cond(0x85, final)
	putByte(r15, 0, '.')
	imm(0, r15, 1)
	bind(final)
	mov(rax, r15)
	sub(rax, r14)
	store(r14, -8, rax)
	lea(rax, r14, -8)
	imm(0, rsp, 16)
	for _, r := range []byte{r15, r14, r13, r12, rbp, rbx} {
		pop(r)
	}
	m.code = append(m.code, 0xc3)
	_ = selected // labels are named for the generated control flow
	return emitErr
}
