package kry

// emitProcessRunRuntime emits the Linux x86-64 process_run helper. The helper
// packs the argv table and NUL-terminated argument bytes into one temporary
// mapping, forks, redirects child output to /dev/null, waits for the child,
// and releases the mapping before returning.
func (m *directMachine) emitProcessRunRuntime() error {
	if m.windowsABI {
		return nil
	}
	if err := m.bind(m.processRunLabel); err != nil {
		return err
	}

	forkFailure := m.newLabel()
	child := m.newLabel()
	parent := m.newLabel()
	measureArgs := m.newLabel()
	measureDone := m.newLabel()
	copyArgs := m.newLabel()
	copyDone := m.newLabel()
	openDone := m.newLabel()
	programScan := m.newLabel()
	directExec := m.newLabel()
	findPath := m.newLabel()
	envLoop := m.newLabel()
	envScanEnd := m.newLabel()
	envNext := m.newLabel()
	defaultPath := m.newLabel()
	pathFound := m.newLabel()
	pathScan := m.newLabel()
	emptyPathCandidate := m.newLabel()
	pathAfter := m.newLabel()
	childExit := m.newLabel()
	wait := m.newLabel()
	waitDone := m.newLabel()
	waitError := m.newLabel()
	resultError := m.newLabel()
	resultSuccess := m.newLabel()
	returnDone := m.newLabel()

	// rdi=program String, rsi=Array[String]. Keep the process environment from
	// _start's saved envp while R15 is reused for the temporary mapping.
	m.code = append(m.code,
		0x53, 0x55, 0x41, 0x54, 0x41, 0x55, 0x41, 0x56, 0x41, 0x57,
		0x49, 0x8b, 0x6f, 0xa8, // rbp=[r15-88], envp
		0x49, 0x89, 0xfc, // r12=program String
		0x49, 0x89, 0xf5, // r13=args Array
		0x4d, 0x8b, 0x75, 0x00, // r14=args length
		0x4c, 0x89, 0xf0, // rax=args length
		0x48, 0x83, 0xc0, 0x02, // add rax, 2 argv slots
	)
	m.emitTrapOnOverflow()
	m.code = append(m.code,
		0x48, 0xc1, 0xe0, 0x03, // rax=(argc+2)*8
		0x49, 0x89, 0xc3, // r11=pointer table bytes
		0x49, 0x8b, 0x04, 0x24, // rax=program byte length
		0x49, 0x01, 0xc3, // r11+=program bytes
	)
	m.emitTrapOnOverflow()
	m.code = append(m.code, 0x49, 0xff, 0xc3) // reserve program NUL
	m.code = append(m.code, 0x45, 0x31, 0xc9) // r9=args index=0
	if err := m.bind(measureArgs); err != nil {
		return err
	}
	m.code = append(m.code, 0x4d, 0x39, 0xf1) // cmp r9,r14
	if err := m.emitConditionalJump(0x83, measureDone); err != nil {
		return err
	}
	m.code = append(m.code,
		0x4a, 0x8b, 0x44, 0xcd, 0x08, // rax=args[index]
		0x49, 0x8b, 0x00, // rax=String length
		0x49, 0x01, 0xc3, // r11+=string bytes
	)
	m.emitTrapOnOverflow()
	m.code = append(m.code,
		0x49, 0xff, 0xc3, // reserve this argument's NUL
		0x49, 0xff, 0xc1, // ++index
	)
	if err := m.emitJump(measureArgs); err != nil {
		return err
	}
	if err := m.bind(measureDone); err != nil {
		return err
	}
	// mmap(NULL, total, PROT_READ|PROT_WRITE, MAP_PRIVATE|MAP_ANONYMOUS, -1, 0)
	m.code = append(m.code,
		0x41, 0x53, // keep mapping length across syscall
		0x31, 0xff,
		0x4c, 0x89, 0xde,
		0xba, 0x03, 0x00, 0x00, 0x00,
		0x41, 0xba, 0x22, 0x00, 0x00, 0x00,
		0x49, 0xc7, 0xc0, 0xff, 0xff, 0xff, 0xff,
		0x45, 0x31, 0xc9,
		0xb8, 0x09, 0x00, 0x00, 0x00,
		0x0f, 0x05,
		0x48, 0x85, 0xc0,
	)
	if err := m.emitConditionalJump(0x88, m.trapLabel); err != nil {
		return err
	}
	m.code = append(m.code,
		0x49, 0x89, 0xc7, // r15=mapping base, argv starts here
		0x4c, 0x89, 0xf3, // rbx=argc
		0x48, 0x83, 0xc3, 0x02,
		0x48, 0xc1, 0xe3, 0x03,
		0x4c, 0x01, 0xfb, // rbx=first argument byte after argv table
		0x49, 0x89, 0x1f, // argv[0]=program byte pointer
		0x49, 0x8d, 0x74, 0x24, 0x08, // rsi=program bytes
		0x48, 0x89, 0xdf, // rdi=destination
		0x49, 0x8b, 0x0c, 0x24, // rcx=program byte length
		0xf3, 0xa4, // copy program bytes
		0xc6, 0x03, 0x00,
		0x48, 0xff, 0xc3,
		0x45, 0x31, 0xc9, // r9=args index=0
	)
	if err := m.bind(copyArgs); err != nil {
		return err
	}
	m.code = append(m.code, 0x4d, 0x39, 0xf1)
	if err := m.emitConditionalJump(0x83, copyDone); err != nil {
		return err
	}
	m.code = append(m.code,
		0x4f, 0x8b, 0x54, 0xcd, 0x08, // r10=args[index] String
		0x4b, 0x89, 0x5c, 0xcf, 0x08, // argv[index+1]=destination
		0x4b, 0x8d, 0x72, 0x08, // rsi=String bytes
		0x48, 0x89, 0xdf, // rdi=destination
		0x49, 0x8b, 0x0a, // rcx=String byte length
		0xf3, 0xa4,
		0xc6, 0x03, 0x00,
		0x48, 0xff, 0xc3,
		0x49, 0xff, 0xc1,
	)
	if err := m.emitJump(copyArgs); err != nil {
		return err
	}
	if err := m.bind(copyDone); err != nil {
		return err
	}
	// argv[argc+1]=NULL.
	m.code = append(m.code,
		0x4c, 0x89, 0xf0,
		0x48, 0xff, 0xc0,
		0x48, 0xc1, 0xe0, 0x03,
		0x4c, 0x01, 0xf8,
		0x48, 0xc7, 0x00, 0x00, 0x00, 0x00, 0x00,
		0xb8, 0x39, 0x00, 0x00, 0x00, // fork
		0x0f, 0x05,
		0x48, 0x85, 0xc0,
	)
	if err := m.emitConditionalJump(0x88, forkFailure); err != nil {
		return err
	}
	if err := m.emitConditionalJump(0x84, child); err != nil {
		return err
	}
	if err := m.emitJump(parent); err != nil {
		return err
	}
	if err := m.bind(child); err != nil {
		return err
	}
	// Match the C helper: child stdout and stderr go to /dev/null.
	nullOffset := m.addData("/dev/null\x00")
	start := len(m.code)
	m.code = append(m.code, 0x48, 0x8d, 0x3d, 0, 0, 0, 0)
	m.dataRefs = append(m.dataRefs, machineDataRef{displacement: start + 3, instructionEnd: start + 7, dataOffset: nullOffset})
	m.code = append(m.code,
		0xbe, 0x01, 0x00, 0x00, 0x00,
		0x31, 0xd2,
		0xb8, 0x02, 0x00, 0x00, 0x00, // open
		0x0f, 0x05,
		0x48, 0x85, 0xc0,
	)
	if err := m.emitConditionalJump(0x88, openDone); err != nil {
		return err
	}
	m.code = append(m.code,
		0x48, 0x89, 0xc3, // rbx=devnull fd
		0x48, 0x89, 0xdf,
		0xbe, 0x01, 0x00, 0x00, 0x00,
		0xb8, 0x21, 0x00, 0x00, 0x00, // dup2(fd, stdout)
		0x0f, 0x05,
		0x48, 0x89, 0xdf,
		0xbe, 0x02, 0x00, 0x00, 0x00,
		0xb8, 0x21, 0x00, 0x00, 0x00, // dup2(fd, stderr)
		0x0f, 0x05,
		0x48, 0x89, 0xdf,
		0xb8, 0x03, 0x00, 0x00, 0x00, // close(fd)
		0x0f, 0x05,
	)
	if err := m.bind(openDone); err != nil {
		return err
	}
	m.code = append(m.code,
		0x4d, 0x8b, 0x07, // r8=program C string
		0x4d, 0x89, 0xfd, // r13=argv
		0x45, 0x31, 0xc9, // r9=program byte length
		0x4c, 0x89, 0xc1, // rcx=program scan pointer
	)
	if err := m.bind(programScan); err != nil {
		return err
	}
	m.code = append(m.code,
		0x8a, 0x01, // al=[rcx]
		0x84, 0xc0,
	)
	if err := m.emitConditionalJump(0x84, findPath); err != nil {
		return err
	}
	m.code = append(m.code, 0x3c, 0x2f)
	if err := m.emitConditionalJump(0x84, directExec); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0xff, 0xc1, 0x49, 0xff, 0xc1)
	if err := m.emitJump(programScan); err != nil {
		return err
	}
	if err := m.bind(directExec); err != nil {
		return err
	}
	m.code = append(m.code,
		0x4c, 0x89, 0xc7,
		0x4c, 0x89, 0xee,
		0x48, 0x89, 0xea,
		0xb8, 0x3b, 0x00, 0x00, 0x00,
		0x0f, 0x05,
	)
	if err := m.emitJump(childExit); err != nil {
		return err
	}
	if err := m.bind(findPath); err != nil {
		return err
	}
	m.code = append(m.code, 0x49, 0x89, 0xec) // r12=envp scan pointer
	if err := m.bind(envLoop); err != nil {
		return err
	}
	m.code = append(m.code, 0x49, 0x83, 0x3c, 0x24, 0x00) // end of envp?
	if err := m.emitConditionalJump(0x84, defaultPath); err != nil {
		return err
	}
	m.code = append(m.code,
		0x41, 0x81, 0x3c, 0x24, 0x50, 0x41, 0x54, 0x48, // first four bytes equal "PATH"
	)
	if err := m.emitConditionalJump(0x85, envScanEnd); err != nil {
		return err
	}
	m.code = append(m.code, 0x41, 0x80, 0x7c, 0x24, 0x04, 0x3d)
	if err := m.emitConditionalJump(0x84, pathFound); err != nil {
		return err
	}
	if err := m.bind(envScanEnd); err != nil {
		return err
	}
	m.code = append(m.code, 0x41, 0x80, 0x3c, 0x24, 0x00) // scan to this variable's NUL
	if err := m.emitConditionalJump(0x84, envNext); err != nil {
		return err
	}
	m.code = append(m.code, 0x49, 0xff, 0xc4)
	if err := m.emitJump(envScanEnd); err != nil {
		return err
	}
	if err := m.bind(envNext); err != nil {
		return err
	}
	m.code = append(m.code, 0x49, 0xff, 0xc4)
	if err := m.emitJump(envLoop); err != nil {
		return err
	}
	if err := m.bind(defaultPath); err != nil {
		return err
	}
	defaultPathOffset := m.addData("/bin:/usr/bin\x00")
	start = len(m.code)
	m.code = append(m.code, 0x4c, 0x8d, 0x25, 0, 0, 0, 0) // lea r12,[rip+default PATH]
	m.dataRefs = append(m.dataRefs, machineDataRef{displacement: start + 3, instructionEnd: start + 7, dataOffset: defaultPathOffset})
	if err := m.emitJump(pathScan); err != nil {
		return err
	}
	if err := m.bind(pathFound); err != nil {
		return err
	}
	m.code = append(m.code, 0x49, 0x83, 0xc4, 0x05) // skip "PATH="
	if err := m.bind(pathScan); err != nil {
		return err
	}
	m.code = append(m.code, 0x45, 0x31, 0xf6) // r14=path segment length
	segmentScan := m.newLabel()
	segmentReady := m.newLabel()
	if err := m.bind(segmentScan); err != nil {
		return err
	}
	m.code = append(m.code, 0x43, 0x80, 0x7c, 0x34, 0x00, 0x00) // path[r14]==NUL?
	if err := m.emitConditionalJump(0x84, segmentReady); err != nil {
		return err
	}
	m.code = append(m.code, 0x43, 0x80, 0x7c, 0x34, 0x00, 0x3a) // path[r14]==':'?
	if err := m.emitConditionalJump(0x84, segmentReady); err != nil {
		return err
	}
	m.code = append(m.code, 0x49, 0xff, 0xc6)
	if err := m.emitJump(segmentScan); err != nil {
		return err
	}
	if err := m.bind(segmentReady); err != nil {
		return err
	}
	m.code = append(m.code, 0x4d, 0x85, 0xf6)
	if err := m.emitConditionalJump(0x84, emptyPathCandidate); err != nil {
		return err
	}
	// Construct one candidate as PATH component + '/' + program. Linux rejects
	// paths longer than PATH_MAX; skip oversized entries without growing stack.
	m.code = append(m.code,
		0x4c, 0x89, 0xf0,
		0x4c, 0x01, 0xc8,
		0x48, 0x83, 0xc0, 0x02,
		0x48, 0x3d, 0x00, 0x10, 0x00, 0x00,
	)
	if err := m.emitConditionalJump(0x87, pathAfter); err != nil {
		return err
	}
	m.code = append(m.code,
		0x49, 0x89, 0xc2, // r10=temporary stack allocation length
		0x48, 0x29, 0xc4,
		0x48, 0x89, 0xe3, // rbx=candidate path
		0x4c, 0x89, 0xe7, // rdi=PATH component
		0x48, 0x89, 0xde, // rsi=candidate
		0x4c, 0x89, 0xf1, // rcx=component length
		0xf3, 0xa4,
		0x4a, 0x8d, 0x04, 0x33,
		0xc6, 0x00, 0x2f,
		0x4a, 0x8d, 0x7c, 0x33, 0x01,
		0x4c, 0x89, 0xc6, // rsi=program
		0x4c, 0x89, 0xc9, // rcx=program length
		0xf3, 0xa4,
		0xc6, 0x07, 0x00,
		0x48, 0x89, 0xdf,
		0x4c, 0x89, 0xee,
		0x48, 0x89, 0xea,
		0xb8, 0x3b, 0x00, 0x00, 0x00,
		0x0f, 0x05,
		0x4c, 0x01, 0xd4, // restore child stack after failed execve
	)
	if err := m.emitJump(pathAfter); err != nil {
		return err
	}
	if err := m.bind(emptyPathCandidate); err != nil {
		return err
	}
	m.code = append(m.code,
		0x4c, 0x89, 0xc7,
		0x4c, 0x89, 0xee,
		0x48, 0x89, 0xea,
		0xb8, 0x3b, 0x00, 0x00, 0x00,
		0x0f, 0x05,
	)
	if err := m.bind(pathAfter); err != nil {
		return err
	}
	m.code = append(m.code, 0x43, 0x80, 0x7c, 0x34, 0x00, 0x00)
	if err := m.emitConditionalJump(0x84, childExit); err != nil {
		return err
	}
	m.code = append(m.code,
		0x4f, 0x8d, 0x64, 0x34, 0x01, // r12 += segment length + separator
		0x45, 0x31, 0xf6,
	)
	if err := m.emitJump(segmentScan); err != nil {
		return err
	}
	if err := m.bind(childExit); err != nil {
		return err
	}
	m.code = append(m.code,
		0xbf, 0x7f, 0x00, 0x00, 0x00,
		0xb8, 0x3c, 0x00, 0x00, 0x00, // _exit(127) after execve fails
		0x0f, 0x05,
	)
	if err := m.bind(parent); err != nil {
		return err
	}
	m.code = append(m.code,
		0x49, 0x89, 0xc4, // r12=pid
		0x6a, 0x00, // status slot
	)
	if err := m.bind(wait); err != nil {
		return err
	}
	m.code = append(m.code,
		0x4c, 0x89, 0xe7, // rdi=pid
		0x48, 0x8d, 0x34, 0x24, // rsi=&status
		0x31, 0xd2,
		0x45, 0x31, 0xd2,
		0xb8, 0x3d, 0x00, 0x00, 0x00, // wait4
		0x0f, 0x05,
		0x48, 0x83, 0xf8, 0xfc, // -EINTR
	)
	if err := m.emitConditionalJump(0x84, wait); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x85, 0xc0)
	if err := m.emitConditionalJump(0x88, waitError); err != nil {
		return err
	}
	m.code = append(m.code, 0x8b, 0x1c, 0x24, 0xf7, 0xc3, 0x7f, 0x00, 0x00, 0x00)
	if err := m.emitConditionalJump(0x85, waitError); err != nil {
		return err
	}
	m.code = append(m.code, 0xc1, 0xeb, 0x08, 0x41, 0x89, 0xdc) // r12d=status>>8 (exit code)
	if err := m.emitJump(waitDone); err != nil {
		return err
	}
	if err := m.bind(waitError); err != nil {
		return err
	}
	m.code = append(m.code, 0x49, 0xc7, 0xc4, 0xff, 0xff, 0xff, 0xff) // -1 for signal/wait failure
	if err := m.bind(waitDone); err != nil {
		return err
	}
	m.code = append(m.code,
		0x48, 0x83, 0xc4, 0x08, // drop status slot
		0x4c, 0x89, 0xff, // rdi=mapping
		0x48, 0x8b, 0x34, 0x24, // rsi=mapping length
		0xb8, 0x0b, 0x00, 0x00, 0x00, // munmap
		0x0f, 0x05,
		0x48, 0x83, 0xc4, 0x08, // drop mapping length
		0x4d, 0x85, 0xe4,
	)
	if err := m.emitConditionalJump(0x84, resultSuccess); err != nil {
		return err
	}
	if err := m.emitJump(resultError); err != nil {
		return err
	}
	if err := m.bind(resultSuccess); err != nil {
		return err
	}
	m.code = append(m.code, 0x31, 0xc0) // ok(0)
	if err := m.emitBoxCall(1); err != nil {
		return err
	}
	if err := m.emitJump(returnDone); err != nil {
		return err
	}
	if err := m.bind(resultError); err != nil {
		return err
	}
	// Exit status zero was handled above. A failure status of -1 or a
	// nonzero child exit code becomes "process exited with code N".
	m.code = append(m.code, 0x4c, 0x89, 0xe7, 0x31, 0xf6)
	m.intToStringUsed = true
	if err := m.emitLabelCall(m.intToStringLabel); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x89, 0xc3)
	m.emitStringAddress("process exited with code ")
	m.code = append(m.code, 0x48, 0x89, 0xd9)
	if err := m.emitStringConcatCall(); err != nil {
		return err
	}
	if err := m.emitBoxCall(0); err != nil {
		return err
	}
	if err := m.emitJump(returnDone); err != nil {
		return err
	}

	if err := m.bind(forkFailure); err != nil {
		return err
	}
	// Drop the mapping length and unmap the argv storage before formatting the
	// error result.
	m.code = append(m.code,
		0x4c, 0x89, 0xff,
		0x48, 0x8b, 0x34, 0x24,
		0xb8, 0x0b, 0x00, 0x00, 0x00,
		0x0f, 0x05,
		0x48, 0x83, 0xc4, 0x08,
	)
	m.emitStringAddress("cannot fork")
	if err := m.emitBoxCall(0); err != nil {
		return err
	}
	if err := m.emitJump(returnDone); err != nil {
		return err
	}
	if err := m.bind(returnDone); err != nil {
		return err
	}
	m.code = append(m.code, 0x41, 0x5f, 0x41, 0x5e, 0x41, 0x5d, 0x41, 0x5c, 0x5d, 0x5b, 0xc3)
	return nil
}

// emitWindowsProcessRunRuntime emits the Windows equivalent. It builds one
// temporary C argv vector, then delegates process search and waiting to the
// UCRT _spawnvp API used by the previous C backend.
func (m *directMachine) emitWindowsProcessRunRuntime() error {
	if err := m.bind(m.processRunLabel); err != nil {
		return err
	}
	measureArgs := m.newLabel()
	measureDone := m.newLabel()
	copyArgs := m.newLabel()
	copyDone := m.newLabel()
	launchError := m.newLabel()
	success := m.newLabel()
	returnDone := m.newLabel()

	// Keep Windows nonvolatile registers, and reserve aligned shadow space plus
	// small locals for the heap, allocation size, and _spawnvp return code.
	m.code = append(m.code,
		0x53, 0x55, 0x56, 0x57, 0x41, 0x54, 0x41, 0x55, 0x41, 0x56, 0x41, 0x57,
		0x49, 0x89, 0xfc, // r12=program String
		0x49, 0x89, 0xf5, // r13=args Array
		0x49, 0x8b, 0x6d, 0x00, // rbp=args length
		0x4c, 0x89, 0xe8,
		0x48, 0x83, 0xc0, 0x02,
	)
	m.emitTrapOnOverflow()
	m.code = append(m.code,
		0x48, 0xc1, 0xe0, 0x03,
		0x49, 0x89, 0xc3, // r11=argv table size
		0x49, 0x8b, 0x04, 0x24,
		0x49, 0x01, 0xc3,
	)
	m.emitTrapOnOverflow()
	m.code = append(m.code, 0x49, 0xff, 0xc3)
	m.code = append(m.code, 0x45, 0x31, 0xc9)
	if err := m.bind(measureArgs); err != nil {
		return err
	}
	m.code = append(m.code, 0x49, 0x39, 0xe9) // cmp r9,rbp
	if err := m.emitConditionalJump(0x83, measureDone); err != nil {
		return err
	}
	m.code = append(m.code,
		0x4a, 0x8b, 0x44, 0xcd, 0x08,
		0x49, 0x8b, 0x00,
		0x49, 0x01, 0xc3,
	)
	m.emitTrapOnOverflow()
	m.code = append(m.code, 0x49, 0xff, 0xc3, 0x49, 0xff, 0xc1)
	if err := m.emitJump(measureArgs); err != nil {
		return err
	}
	if err := m.bind(measureDone); err != nil {
		return err
	}
	m.code = append(m.code,
		0x48, 0x81, 0xec, 0xa8, 0x00, 0x00, 0x00, // aligned frame and shadow space
		0x4c, 0x89, 0x5c, 0x24, 0x50, // save allocation size
	)
	m.emitPEImportedCall(peImportGetProcessHeap)
	m.code = append(m.code, 0x49, 0x89, 0xc6) // r14=heap handle
	m.code = append(m.code,
		0x4c, 0x89, 0xf1,
		0x31, 0xd2,
		0x4c, 0x8b, 0x44, 0x24, 0x50,
	)
	m.emitPEImportedCall(peImportHeapAlloc)
	m.code = append(m.code, 0x48, 0x85, 0xc0)
	if err := m.emitConditionalJump(0x84, m.trapLabel); err != nil {
		return err
	}
	m.code = append(m.code,
		0x49, 0x89, 0xc7, // r15=argv table
		0x48, 0x89, 0xe8,
		0x48, 0x83, 0xc0, 0x02,
		0x48, 0xc1, 0xe0, 0x03,
		0x4c, 0x01, 0xf8,
		0x48, 0x89, 0xc3, // rbx=first string byte
		0x49, 0x89, 0x1f, // argv[0]=program byte pointer
		0x49, 0x8d, 0x74, 0x24, 0x08,
		0x48, 0x89, 0xdf,
		0x49, 0x8b, 0x0c, 0x24,
		0xf3, 0xa4,
		0xc6, 0x03, 0x00,
		0x48, 0xff, 0xc3,
		0x45, 0x31, 0xc9,
	)
	if err := m.bind(copyArgs); err != nil {
		return err
	}
	m.code = append(m.code, 0x49, 0x39, 0xe9)
	if err := m.emitConditionalJump(0x83, copyDone); err != nil {
		return err
	}
	m.code = append(m.code,
		0x4f, 0x8b, 0x54, 0xcd, 0x08,
		0x4b, 0x89, 0x5c, 0xcf, 0x08,
		0x4b, 0x8d, 0x72, 0x08,
		0x48, 0x89, 0xdf,
		0x49, 0x8b, 0x0a,
		0xf3, 0xa4,
		0xc6, 0x03, 0x00,
		0x48, 0xff, 0xc3,
		0x49, 0xff, 0xc1,
	)
	if err := m.emitJump(copyArgs); err != nil {
		return err
	}
	if err := m.bind(copyDone); err != nil {
		return err
	}
	m.code = append(m.code,
		0x48, 0x89, 0xe8,
		0x48, 0xff, 0xc0,
		0x48, 0xc1, 0xe0, 0x03,
		0x4c, 0x01, 0xf8,
		0x48, 0xc7, 0x00, 0x00, 0x00, 0x00, 0x00,
		0x31, 0xc9, // mode=0 (_P_WAIT)
		0x49, 0x8b, 0x17, // program=argv[0]
		0x4d, 0x89, 0xf8, // argv in r8
	)
	m.emitPEImportedCall(peImportSpawnVP)
	m.code = append(m.code,
		0x48, 0x89, 0x44, 0x24, 0x58, // save return code
		0x4c, 0x89, 0xf1,
		0x31, 0xd2,
		0x4d, 0x89, 0xf8,
	)
	m.emitPEImportedCall(peImportHeapFree)
	m.code = append(m.code,
		0x48, 0x8b, 0x44, 0x24, 0x58,
		0x48, 0x83, 0xf8, 0xff,
	)
	if err := m.emitConditionalJump(0x84, launchError); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x85, 0xc0)
	if err := m.emitConditionalJump(0x84, success); err != nil {
		return err
	}
	// _spawnvp returns an intptr_t, while the previous C helper formats it as
	// an int. Sign-extend the low 32 bits for matching text.
	m.code = append(m.code, 0x48, 0x63, 0xc0)
	if err := m.emitPEStringFromInteger(false); err != nil {
		return err
	}
	m.code = append(m.code, 0x48, 0x89, 0xc3)
	m.emitStringAddress("process exited with code ")
	m.code = append(m.code, 0x48, 0x89, 0xd9)
	if err := m.emitPEStringConcat(); err != nil {
		return err
	}
	if err := m.emitBoxCall(0); err != nil {
		return err
	}
	if err := m.emitJump(returnDone); err != nil {
		return err
	}
	if err := m.bind(success); err != nil {
		return err
	}
	m.code = append(m.code, 0x31, 0xc0)
	if err := m.emitBoxCall(1); err != nil {
		return err
	}
	if err := m.emitJump(returnDone); err != nil {
		return err
	}
	if err := m.bind(launchError); err != nil {
		return err
	}
	m.emitStringAddress("cannot run process")
	if err := m.emitBoxCall(0); err != nil {
		return err
	}
	if err := m.bind(returnDone); err != nil {
		return err
	}
	m.code = append(m.code,
		0x48, 0x81, 0xc4, 0xa8, 0x00, 0x00, 0x00,
		0x41, 0x5f, 0x41, 0x5e, 0x41, 0x5d, 0x41, 0x5c,
		0x5f, 0x5e, 0x5d, 0x5b, 0xc3,
	)
	return nil
}
