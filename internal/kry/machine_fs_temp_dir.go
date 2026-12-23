package kry

// The native process environment is fixed after entry in the direct backend.
// Keep the immutable TMPDIR string in the shared execution context.
const directFSTempDirCacheDisplacement byte = 0x90

// Return os.TempDir's Linux value from the entry environment. An empty or
// missing TMPDIR uses /tmp. The original bytes are retained.
func (m *directMachine) emitFSTempDirRuntime() error {
	if err := m.bind(m.fsTempDirLabel); err != nil {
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
	entry, next, length, ready, fallback, done := m.newLabel(), m.newLabel(), m.newLabel(), m.newLabel(), m.newLabel(), m.newLabel()
	miss := m.newLabel()
	m.code = append(m.code, 0x49, 0x8b, 0x47, directFSTempDirCacheDisplacement, 0x48, 0x85, 0xc0)
	cond(0x84, miss)
	m.code = append(m.code, 0xc3)
	bind(miss)
	m.code = append(m.code, 0x53, 0x41, 0x54, 0x41, 0x55, 0x4d, 0x8b, 0x6f, 0xa8)
	bind(entry)
	m.code = append(m.code, 0x4d, 0x8b, 0x65, 0, 0x4d, 0x85, 0xe4)
	cond(0x84, fallback)
	for offset, ch := range []byte("TMPDIR=") {
		m.code = append(m.code, 0x41, 0x80, 0x7c, 0x24, byte(offset), ch)
		cond(0x85, next)
	}
	m.code = append(m.code, 0x49, 0x83, 0xc4, 7, 0x31, 0xdb)
	bind(length)
	m.code = append(m.code, 0x41, 0x80, 0x3c, 0x1c, 0)
	cond(0x84, ready)
	m.code = append(m.code, 0x48, 0xff, 0xc3)
	jump(length)
	bind(ready)
	m.code = append(m.code, 0x48, 0x85, 0xdb)
	cond(0x84, fallback)
	m.code = append(m.code, 0x4c, 0x89, 0xe7, 0x48, 0x89, 0xde)
	if emitErr == nil {
		emitErr = m.emitLabelCall(m.stringAllocLabel)
	}
	jump(done)
	bind(next)
	m.code = append(m.code, 0x49, 0x83, 0xc5, 8)
	jump(entry)
	bind(fallback)
	m.emitStringAddress("/tmp")
	bind(done)
	m.code = append(m.code, 0x49, 0x89, 0x47, directFSTempDirCacheDisplacement)
	m.code = append(m.code, 0x41, 0x5d, 0x41, 0x5c, 0x5b, 0xc3)
	return emitErr
}
