.intel_syntax noprefix
.section .text
# Linux amd64 directory removal. The caller supplies a shared path/error
# buffer. Only directory descriptors are followed, and symlinks are unlinked.
# Arguments: rdi=parent fd, rsi=name, rcx=context, r8=full path length.
# Context: errno, operation, error path length, reserved, path[65536],
# error path[65536]. Return zero on success, one on failure.
worker:
    push rbx
    push rbp
    push r12
    push r13
    push r14
    push r15
    sub rsp, 64
    mov r12, rdi
    mov r13, rsi
    mov r14, rcx
    mov r15, r8
    mov rax, [r14]
    mov [rsp+48], rax           # previous error, if any
    mov rdi, r12
    mov rsi, r13
    xor edx, edx
    mov eax, 263
    syscall
    test rax, rax
    jz success
    cmp rax, -2
    je success
    neg eax
    mov [rsp], rax
    cmp eax, 21
    je open_directory
    cmp eax, 1
    je open_directory
    cmp eax, 13
    je open_directory
    jmp unlink_error
open_directory:
    mov rdi, r12
    mov rsi, r13
    mov edx, 0xb0000              # O_DIRECTORY | O_NOFOLLOW | O_CLOEXEC
    xor r10d, r10d
    mov eax, 257                  # openat
    syscall
    test rax, rax
    jns opened
    cmp rax, -2
    je success
    cmp rax, -20                 # ENOTDIR
    je original_error
    cmp rax, -40                 # ELOOP
    je original_error
    neg eax
    mov edx, 1                   # openfdat
    call record_error
    jmp remove_directory
original_error:
    mov rax, [rsp]
    jmp unlink_error
opened:
    mov rbp, rax
    xor edi, edi
    mov esi, 4096
    mov edx, 3
    mov r10d, 0x22
    mov r8, -1
    xor r9d, r9d
    mov eax, 9                    # mmap one directory buffer
    syscall
    cmp rax, -4095
    jae map_error
    mov rbx, rax
refill:
    mov rdi, rbp
    mov rsi, rbx
    mov edx, 4096
    mov eax, 217                  # getdents64
    syscall
    cmp rax, -4
    je refill
    test rax, rax
    js read_error
    jz buffer_done
    mov [rsp+8], rax
    mov qword ptr [rsp+16], 0
    mov qword ptr [rsp+24], 0
entry:
    mov rax, [rsp+16]
    cmp rax, [rsp+8]
    jae batch_done
    movzx ecx, word ptr [rbx+rax+16]
    cmp ecx, 20
    jb invalid_record
    mov [rsp+32], rcx
    add rcx, rax
    cmp rcx, [rsp+8]
    ja invalid_record
    lea rsi, [rbx+rax+19]
    xor edx, edx
name_scan:
    lea rax, [rdx+19]
    cmp rax, [rsp+32]
    jae invalid_record
    cmp byte ptr [rsi+rdx], 0
    je name_ready
    inc rdx
    jmp name_scan
name_ready:
    test rdx, rdx
    jz next_entry
    cmp rdx, 1
    jne check_dotdot
    cmp byte ptr [rsi], '.'
    je next_entry
check_dotdot:
    cmp rdx, 2
    jne child
    cmp word ptr [rsi], 0x2e2e
    je next_entry
child:
    mov [rsp+40], rdx
    mov rax, r15
    add rax, rdx
    inc rax
    cmp rax, 65535
    ja path_error
    lea rdi, [r14+r15+32]
    cmp byte ptr [rdi-1], '/'
    je no_slash
    mov byte ptr [rdi], '/'
    inc rdi
no_slash:
    mov rcx, rdx
    rep movsb
    mov byte ptr [rdi], 0
    mov r8, rdi
    lea rdi, [r14+32]
    sub r8, rdi
    mov rdi, rbp
    lea rsi, [r14+r15+32]
    cmp byte ptr [rsi], '/'
    jne child_name
    inc rsi
child_name:
    mov rdx, [rsp+40]
    mov rcx, r14
    call worker
    test rax, rax
    jnz child_done
    mov qword ptr [rsp+24], 1
child_done:
    mov byte ptr [r14+r15+32], 0
next_entry:
    mov rax, [rsp+32]
    add [rsp+16], rax
    jmp entry
path_error:
    mov eax, 36                  # ENAMETOOLONG
    xor edx, edx
    call record_error
    jmp next_entry
invalid_record:
    mov eax, 5                   # EIO
    jmp read_error_positive
read_error:
    neg eax
    # invalid_record already has a positive errno
    jmp read_error_positive
read_error_positive:
    mov edx, 2                  # readdirnames
    call record_error
    jmp buffer_done
batch_done:
    cmp qword ptr [rsp+24], 0
    je refill
    mov rdi, rbp
    xor esi, esi
    xor edx, edx
    mov eax, 8                   # lseek to start after deletions
    syscall
    test rax, rax
    jns refill
    neg eax
    mov edx, 2
    call record_error
buffer_done:
    mov rdi, rbx
    mov esi, 4096
    mov eax, 11                  # munmap
    syscall
    mov rdi, rbp
    mov eax, 3
    syscall
    jmp remove_directory
map_error:
    neg eax
    mov edx, 2
    call record_error
    mov rdi, rbp
    mov eax, 3
    syscall
remove_directory:
    mov rdi, r12
    mov rsi, r13
    mov edx, 0x200              # AT_REMOVEDIR
    mov eax, 263
    syscall
    test rax, rax
    jz success
    cmp rax, -2
    je success
    neg eax
unlink_error:
    xor edx, edx
    call record_error
    mov eax, 1
    jmp finish
success:
    cmp qword ptr [rsp+48], 0
    jne keep_error
    mov qword ptr [r14], 0        # removal succeeded despite an earlier error
keep_error:
    xor eax, eax
finish:
    add rsp, 64
    pop r15
    pop r14
    pop r13
    pop r12
    pop rbp
    pop rbx
    ret

# Save the first failure and its full path while continuing with siblings.
# rax=positive errno, edx=operation. Preserve all worker registers.
record_error:
    cmp qword ptr [r14], 0
    jne recorded
    mov [r14], rax
    mov [r14+8], rdx
    mov [r14+16], r15
    lea rsi, [r14+32]
    lea rdi, [r14+0x10020]
    mov rcx, r15
    rep movsb
    mov byte ptr [rdi], 0
recorded:
    ret
