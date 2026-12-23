# Create a normalized Windows directory tree. rdi=wide path, r12=imports
# (heap, alloc, free, UTF8->wide, fullpath, CreateDirectoryW, attrs, lastError).
# Returns 0 on success or -1 on failure.
mkdir_all_wide:
    push rbx
    mov rbx, rsp
    and rsp, -16
    sub rsp, 112
    mov [rsp+64], rdi
    xor ecx, ecx
mkdir_length:
    cmp word ptr [rdi+rcx*2], 0
    je mkdir_measured
    inc rcx
    jmp mkdir_length
mkdir_measured:
    mov [rsp+72], rcx
    mov rcx, rdi
    call qword ptr [r12+48]
    cmp eax, -1
    je mkdir_root
    test eax, 16
    jnz mkdir_ok
    jmp mkdir_error
mkdir_root:
    mov rdx, [rsp+64]
    cmp word ptr [rdx+2], 58
    jne mkdir_unc
    mov ecx, 3
    jmp mkdir_walk
mkdir_unc:
    mov ecx, 2
    cmp word ptr [rdx+4], 63
    jne mkdir_uncparts
    cmp word ptr [rdx+10], 58
    jne mkdir_extendedunc
    mov ecx, 7
    jmp mkdir_walk
mkdir_extendedunc:
    mov ecx, 8
mkdir_uncparts:
    mov r8d, 2
mkdir_uncscan:
    cmp rcx, [rsp+72]
    jae mkdir_final
    cmp word ptr [rdx+rcx*2], 92
    jne mkdir_uncnext
    dec r8d
    jz mkdir_uncend
mkdir_uncnext:
    inc rcx
    jmp mkdir_uncscan
mkdir_uncend:
    inc rcx
mkdir_walk:
    mov [rsp+80], rcx
mkdir_next:
    mov rcx, [rsp+80]
    cmp rcx, [rsp+72]
    jae mkdir_final
    mov rdx, [rsp+64]
    cmp word ptr [rdx+rcx*2], 92
    jne mkdir_advance
    mov word ptr [rdx+rcx*2], 0
    mov rcx, rdx
    xor edx, edx
    call qword ptr [r12+40]
    test eax, eax
    jnz mkdir_restore
    call qword ptr [r12+56]
    cmp eax, 183
    jne mkdir_error
    mov rcx, [rsp+64]
    call qword ptr [r12+48]
    cmp eax, -1
    je mkdir_error
    test eax, 16
    jz mkdir_error
mkdir_restore:
    mov rdx, [rsp+64]
    mov rcx, [rsp+80]
    mov word ptr [rdx+rcx*2], 92
mkdir_advance:
    inc qword ptr [rsp+80]
    jmp mkdir_next
mkdir_final:
    mov rcx, [rsp+64]
    xor edx, edx
    call qword ptr [r12+40]
    test eax, eax
    jnz mkdir_ok
    call qword ptr [r12+56]
    cmp eax, 183
    jne mkdir_error
    mov rcx, [rsp+64]
    call qword ptr [r12+48]
    cmp eax, -1
    je mkdir_error
    test eax, 16
    jz mkdir_error
mkdir_ok:
    xor eax, eax
    jmp mkdir_return
mkdir_error:
    mov rax, -1
mkdir_return:
    mov rsp, rbx
    pop rbx
    ret
