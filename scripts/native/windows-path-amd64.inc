# Convert a Kryndel string to a cleaned, heap-owned Win32 path.
# rdi=input, r12=imports (heap, alloc, free, UTF8->UTF16, full path).
# rax=allocation or 0, rdx=status (0, -1 invalid, -3 allocation).
path_helper:
    push rbx
    mov rbx, rsp
    and rsp, -16
    sub rsp, 144
    mov [rsp+104], rdi
    mov qword ptr [rsp+64], 0
    mov qword ptr [rsp+72], 0
    mov qword ptr [rsp+80], 0
    mov qword ptr [rsp+112], -1
    mov rax, [rdi]
    mov [rsp+120], rax
    xor ecx, ecx
path_scan:
    cmp rcx, rax
    jae path_scanned
    cmp byte ptr [rdi+rcx+8], 0
    je path_finish
    inc rcx
    jmp path_scan
path_scanned:
    cmp rax, 131068
    ja path_finish
    call qword ptr [r12+0]
    test rax, rax
    jz path_fatal
    mov [rsp+64], rax
    mov rcx, rax
    xor edx, edx
    mov r8, [rsp+120]
    inc r8
    shl r8, 1
    cmp r8, 4
    jae path_allocate_name
    mov r8d, 4
path_allocate_name:
    call qword ptr [r12+8]
    test rax, rax
    jz path_fatal
    mov [rsp+72], rax
    cmp qword ptr [rsp+120], 0
    jne path_convert
    mov word ptr [rax], 46
    mov word ptr [rax+2], 0
    jmp path_normalize
path_convert:
    mov ecx, 65001
    xor edx, edx
    mov r8, [rsp+104]
    add r8, 8
    mov r9d, [rsp+120]
    mov [rsp+32], rax
    mov [rsp+40], r9
    call qword ptr [r12+24]
    test eax, eax
    jz path_finish
    mov rdx, [rsp+72]
    mov word ptr [rdx+rax*2], 0
path_normalize:
    mov rcx, [rsp+72]
    xor edx, edx
    xor r8d, r8d
    xor r9d, r9d
    call qword ptr [r12+32]
    test eax, eax
    jz path_finish
    mov [rsp+128], rax
    mov rcx, [rsp+64]
    xor edx, edx
    mov r8, rax
    add r8, 8
    shl r8, 1
    call qword ptr [r12+8]
    test rax, rax
    jz path_fatal
    mov [rsp+80], rax
    add rax, 16
    mov [rsp+88], rax
    mov rcx, [rsp+72]
    mov edx, [rsp+128]
    mov r8, rax
    xor r9d, r9d
    call qword ptr [r12+32]
    test eax, eax
    jz path_finish
    cmp eax, [rsp+128]
    jae path_finish
    mov [rsp+128], rax
    mov rdx, [rsp+88]
    cmp eax, 1
    jbe path_prefix
    cmp word ptr [rdx+rax*2-2], 92
    jne path_prefix
    cmp word ptr [rdx+rax*2-4], 58
    je path_prefix
    mov word ptr [rdx+rax*2-2], 0
path_prefix:
    cmp qword ptr [rsp+128], 248
    jb path_copy
    cmp word ptr [rdx], 92
    jne path_drive
    cmp word ptr [rdx+2], 92
    jne path_drive
    cmp word ptr [rdx+4], 63
    je path_copy
    cmp word ptr [rdx+4], 46
    je path_copy
    sub rdx, 12
    mov word ptr [rdx], 92
    mov word ptr [rdx+2], 92
    mov word ptr [rdx+4], 63
    mov word ptr [rdx+6], 92
    mov word ptr [rdx+8], 85
    mov word ptr [rdx+10], 78
    mov word ptr [rdx+12], 67
    mov word ptr [rdx+14], 92
    jmp path_prefixed
path_drive:
    sub rdx, 8
    mov word ptr [rdx], 92
    mov word ptr [rdx+2], 92
    mov word ptr [rdx+4], 63
    mov word ptr [rdx+6], 92
path_prefixed:
    mov [rsp+88], rdx
path_copy:
    mov r8, [rsp+88]
    mov r9, [rsp+80]
path_copy_loop:
    mov ax, [r8]
    mov [r9], ax
    add r8, 2
    add r9, 2
    test ax, ax
    jnz path_copy_loop
    mov qword ptr [rsp+112], 0
    jmp path_finish
path_fatal:
    mov qword ptr [rsp+112], -3
path_finish:
    cmp qword ptr [rsp+72], 0
    je path_release_output
    mov rcx, [rsp+64]
    xor edx, edx
    mov r8, [rsp+72]
    call qword ptr [r12+16]
path_release_output:
    cmp qword ptr [rsp+112], 0
    je path_return
    cmp qword ptr [rsp+80], 0
    je path_return
    mov rcx, [rsp+64]
    xor edx, edx
    mov r8, [rsp+80]
    call qword ptr [r12+16]
    mov qword ptr [rsp+80], 0
path_return:
    mov rax, [rsp+80]
    mov rdx, [rsp+112]
    mov rsp, rbx
    pop rbx
    ret
