.intel_syntax noprefix
.text
.global worker
# Open each child relative to its parent handle without following reparse points.
# rdi=Kryndel path, r12=imports. Return 0, -1 (I/O), -3 (allocation), or -5 (root).
worker:
    push rbx
    push rdi
    push rsi
    push r13
    mov rbx, rsp
    and rsp, -16
    sub rsp, 224
    mov qword ptr [rsp+96], 0
    mov qword ptr [rsp+104], 0
    mov qword ptr [rsp+112], 0
    mov qword ptr [rsp+120], 0
    mov qword ptr [rsp+128], -1
    mov qword ptr [rsp+136], -1
    call qword ptr [r12]
    test rax, rax
    jz fatal
    mov [rsp+96], rax
    call path_helper
    cmp rdx, -3
    je fatal
    test rdx, rdx
    jnz finish
    mov [rsp+104], rax
    # Identify drive and UNC roots. Reject device namespaces.
    mov rsi, rax
    cmp word ptr [rsi], 92
    jne drive
    cmp word ptr [rsi+2], 92
    jne denied
    cmp word ptr [rsi+4], 46
    je denied
    cmp word ptr [rsi+4], 63
    jne unc
    cmp word ptr [rsi+6], 92
    jne denied
    cmp word ptr [rsi+10], 58
    je extended_drive
    cmp word ptr [rsi+8], 85
    jne denied
    cmp word ptr [rsi+10], 78
    jne denied
    cmp word ptr [rsi+12], 67
    jne denied
    cmp word ptr [rsi+14], 92
    jne denied
    add rsi, 16
    jmp unc_scan
extended_drive:
    add rsi, 8
    jmp drive
unc:
    add rsi, 4
unc_scan:
    xor ecx, ecx
unc_loop:
    mov ax, [rsi]
    test ax, ax
    jz unc_end
    cmp ax, 92
    jne unc_next
    inc ecx
unc_next:
    add rsi, 2
    jmp unc_loop
unc_end:
    cmp ecx, 1
    jbe denied
    jmp attributes
drive:
    cmp word ptr [rsi+2], 58
    jne denied
    cmp word ptr [rsi+4], 92
    jne denied
    cmp word ptr [rsi+6], 0
    je denied
attributes:
    mov rcx, [rsp+104]
    call qword ptr [r12+48]
    cmp eax, -1
    jne attr_ok
    call qword ptr [r12+56]
    cmp eax, 2
    je success
    cmp eax, 3
    je success
    jmp finish
attr_ok:
    mov [rsp+144], eax
    # Convert the normalized Win32 path to an NT absolute path.
    mov rsi, [rsp+104]
    xor ecx, ecx
nt_measure:
    cmp word ptr [rsi+rcx*2], 0
    je nt_measured
    inc rcx
    cmp rcx, 32760
    ja finish
    jmp nt_measure
nt_measured:
    mov [rsp+152], rcx
    add rcx, 8
    shl rcx, 1
    mov r8, rcx
    mov rcx, [rsp+96]
    xor edx, edx
    call qword ptr [r12+8]
    test rax, rax
    jz fatal
    mov [rsp+112], rax
    mov rdi, rax
    mov word ptr [rdi], 92
    mov word ptr [rdi+2], 63
    mov word ptr [rdi+4], 63
    mov word ptr [rdi+6], 92
    add rdi, 8
    mov rsi, [rsp+104]
    cmp word ptr [rsi], 92
    jne nt_copy
    cmp word ptr [rsi+4], 63
    je nt_extended
    add rsi, 4
    jmp nt_unc
nt_extended:
    add rsi, 8
    cmp word ptr [rsi], 85
    jne nt_copy
    cmp word ptr [rsi+2], 78
    jne nt_copy
    cmp word ptr [rsi+4], 67
    jne nt_copy
    cmp word ptr [rsi+6], 92
    jne nt_copy
    add rsi, 8
nt_unc:
    mov word ptr [rdi], 85
    mov word ptr [rdi+2], 78
    mov word ptr [rdi+4], 67
    mov word ptr [rdi+6], 92
    add rdi, 8
nt_copy:
    xor ecx, ecx
nt_copy_loop:
    mov ax, [rsi+rcx*2]
    mov [rdi+rcx*2], ax
    inc rcx
    test ax, ax
    jnz nt_copy_loop
    dec rcx
    mov rsi, [rsp+112]
    mov rdx, rdi
    sub rdx, rsi
    lea rdx, [rdx+rcx*2]
    xor edi, edi
    mov r8d, 0x110080
    mov eax, [rsp+144]
    test eax, 16
    jz nt_root_open
    test eax, 0x400
    jnz nt_root_open
    or r8d, 1
nt_root_open:
    call nt_open
    cmp rax, -1
    je finish
    mov [rsp+128], rax
    mov rcx, [rsp+96]
    xor edx, edx
    mov r8d, 8192
    call qword ptr [r12+8]
    test rax, rax
    jz fatal
    mov r13, rax
    mov [rsp+120], rax
    mov rcx, [rsp+128]
    xor edx, edx
    call remove_handle
    test eax, eax
    jnz finish
success:
    mov qword ptr [rsp+136], 0
    jmp finish
denied:
    mov qword ptr [rsp+136], -5
    jmp finish
fatal:
    mov qword ptr [rsp+136], -3
finish:
    cmp qword ptr [rsp+128], -1
    je free_buffer
    mov rcx, [rsp+128]
    call qword ptr [r12+40]
free_buffer:
    mov r8, [rsp+120]
    test r8, r8
    jz free_nt
    mov rcx, [rsp+96]
    xor edx, edx
    call qword ptr [r12+16]
free_nt:
    mov r8, [rsp+112]
    test r8, r8
    jz free_path
    mov rcx, [rsp+96]
    xor edx, edx
    call qword ptr [r12+16]
free_path:
    mov r8, [rsp+104]
    test r8, r8
    jz done
    mov rcx, [rsp+96]
    xor edx, edx
    call qword ptr [r12+16]
done:
    mov rax, [rsp+136]
    mov rsp, rbx
    pop r13
    pop rsi
    pop rdi
    pop rbx
    ret

# rdi=parent handle (0 for absolute), rsi=UTF-16 name, rdx=byte length,
# r8=access. Return a handle or -1, with NTSTATUS in rdx on failure.
nt_open:
    push rbx
    mov rbx, rsp
    and rsp, -16
    sub rsp, 192
    mov [rsp+176], r8
    mov [rsp+96], dx
    mov [rsp+98], dx
    mov qword ptr [rsp+104], rsi
    mov qword ptr [rsp+112], 48
    mov [rsp+120], rdi
    lea rax, [rsp+96]
    mov [rsp+128], rax
    mov qword ptr [rsp+136], 0x40
    mov qword ptr [rsp+144], 0
    mov qword ptr [rsp+152], 0
    lea rcx, [rsp+160]
    mov edx, [rsp+176]
    lea r8, [rsp+112]
    lea r9, [rsp+168]
    mov qword ptr [rsp+32], 0
    mov qword ptr [rsp+40], 0
    mov qword ptr [rsp+48], 7
    mov qword ptr [rsp+56], 1
    mov qword ptr [rsp+64], 0x200020
    mov qword ptr [rsp+72], 0
    mov qword ptr [rsp+80], 0
    call qword ptr [r12+80]
    test eax, eax
    js nt_failed
    mov rax, [rsp+160]
    xor edx, edx
    jmp nt_return
nt_failed:
    movsxd rdx, eax
    mov rax, -1
nt_return:
    mov rsp, rbx
    pop rbx
    ret

# rcx=opened object, edx=depth. The caller owns the handle.
remove_handle:
    push rbx
    push rdi
    push rsi
    push r14
    push r15
    mov rbx, rsp
    and rsp, -16
    sub rsp, 160
    mov r14, rcx
    mov r15d, edx
    cmp r15d, 512
    jae remove_failed
    mov rcx, r14
    mov edx, 9
    lea r8, [rsp+96]
    mov r9d, 8
    call qword ptr [r12+64]
    test eax, eax
    jz remove_failed
    mov eax, [rsp+96]
    test eax, 0x400
    jnz delete_object
    test eax, 16
    jz delete_object
restart:
    mov dword ptr [rsp+116], 11
enumerate:
    mov rcx, r14
    mov edx, [rsp+116]
    mov r8, r13
    mov r9d, 8192
    call qword ptr [r12+64]
    test eax, eax
    jnz scan
    call qword ptr [r12+56]
    cmp eax, 18
    je delete_object
    jmp remove_failed
scan:
    mov dword ptr [rsp+116], 10
    mov rsi, r13
scan_entry:
    mov eax, [rsi+60]   # FileNameLength
    test eax, eax
    jz remove_failed
    cmp eax, 8088
    ja remove_failed
    test eax, 1
    jnz remove_failed
    lea rdi, [rsi+104]  # FileName
    lea rdx, [rdi+rax]
    lea rcx, [r13+8192]
    cmp rdx, rcx
    ja remove_failed
    cmp eax, 2
    jne check_dotdot
    cmp word ptr [rdi], 46
    je next_entry
check_dotdot:
    cmp eax, 4
    jne validate_name
    cmp dword ptr [rdi], 0x002e002e
    je next_entry
validate_name:
    mov ecx, eax
    shr ecx, 1
    xor edx, edx
name_loop:
    mov ax, [rdi+rdx*2]
    test ax, ax
    jz remove_failed
    cmp ax, 92
    je remove_failed
    cmp ax, 47
    je remove_failed
    inc rdx
    cmp rdx, rcx
    jb name_loop
    mov eax, [rsi+56]  # FileAttributes, used only to request list access.
    mov r8d, 0x110080
    test eax, 16
    jz child_open
    test eax, 0x400
    jnz child_open
    or r8d, 1
child_open:
    mov edx, [rsi+60]
    mov rsi, rdi
    mov rdi, r14
    call nt_open
    cmp rax, -1
    jne child_ready
    cmp edx, 0xc0000034
    je restart
    cmp edx, 0xc000003a
    je restart
    jmp remove_failed
child_ready:
    mov [rsp+104], rax
    mov rcx, rax
    lea edx, [r15+1]
    call remove_handle
    mov [rsp+112], eax
    mov rcx, [rsp+104]
    call qword ptr [r12+40]
    cmp dword ptr [rsp+112], 0
    jne remove_failed
    jmp restart
next_entry:
    mov eax, [rsi]
    test eax, eax
    jz enumerate
    cmp eax, 104
    jb remove_failed
    add rsi, rax
    lea rax, [r13+8088]
    cmp rsi, rax
    ja remove_failed
    jmp scan_entry
delete_object:
    mov byte ptr [rsp+120], 1
    mov rcx, r14
    mov edx, 4
    lea r8, [rsp+120]
    mov r9d, 1
    call qword ptr [r12+72]
    test eax, eax
    jz remove_failed
    xor eax, eax
    jmp remove_return
remove_failed:
    mov eax, -1
remove_return:
    mov rsp, rbx
    pop r15
    pop r14
    pop rsi
    pop rdi
    pop rbx
    ret
.include "windows-path-amd64.inc"
