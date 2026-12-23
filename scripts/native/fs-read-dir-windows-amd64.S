.intel_syntax noprefix
.text
.global worker
# rdi=Kryndel path, r12=Win32 imports. Returns array in rax and status in rdx.
worker:
    push rbx
    push rdi
    push rsi
    mov rbx, rsp
    and rsp, -16
    sub rsp, 800
    mov qword ptr [rsp+64], 0
    mov qword ptr [rsp+72], 0
    mov qword ptr [rsp+80], 0
    mov qword ptr [rsp+88], -1
    mov qword ptr [rsp+96], 0
    mov qword ptr [rsp+104], 0
    mov qword ptr [rsp+112], 16
    mov qword ptr [rsp+120], -1
    mov qword ptr [rsp+728], 0
    call qword ptr [r12]
    test rax, rax
    jz fatal
    mov [rsp+64], rax
    call path_helper
    cmp rdx, -3
    je fatal
    test rdx, rdx
    jnz finish
    mov [rsp+72], rax
    mov rsi, rax
    xor ecx, ecx
measure:
    cmp word ptr [rsi+rcx*2], 0
    je measured
    inc rcx
    jmp measure
measured:
    mov [rsp+720], rcx
    mov r8, rcx
    add r8, 3
    shl r8, 1
    mov rcx, [rsp+64]
    xor edx, edx
    call qword ptr [r12+8]
    test rax, rax
    jz fatal
    mov [rsp+80], rax
    mov rdi, rax
    mov rsi, [rsp+72]
    mov rcx, [rsp+720]
    rep movsw
    cmp word ptr [rdi-2], 92
    je wildcard
    mov word ptr [rdi], 92
    add rdi, 2
wildcard:
    mov word ptr [rdi], 42
    mov word ptr [rdi+2], 0
    mov rcx, [rsp+80]
    lea rdx, [rsp+128]
    call qword ptr [r12+40]
    cmp rax, -1
    jne opened
    call qword ptr [r12+64]
    cmp eax, 2
    jne finish
    # Some filesystems report no matching entries for an empty directory.
    mov rcx, [rsp+72]
    call qword ptr [r12+88]
    cmp eax, -1
    je finish
    test eax, 16
    jz finish
    jmp allocate_array
opened:
    mov [rsp+88], rax
allocate_array:
    mov rcx, [rsp+64]
    xor edx, edx
    mov r8d, 136
    call qword ptr [r12+8]
    test rax, rax
    jz fatal
    mov [rsp+96], rax
    cmp qword ptr [rsp+88], -1
    je success
entry:
    lea rsi, [rsp+172]
    cmp word ptr [rsi], 46
    jne include
    cmp word ptr [rsi+2], 0
    je next
    cmp word ptr [rsi+2], 46
    jne include
    cmp word ptr [rsi+4], 0
    je next
include:
    mov ecx, 65001
    xor edx, edx
    mov r8, rsi
    mov r9d, -1
    mov qword ptr [rsp+32], 0
    mov qword ptr [rsp+40], 0
    mov qword ptr [rsp+48], 0
    mov qword ptr [rsp+56], 0
    call qword ptr [r12+72]
    test eax, eax
    jz finish
    mov [rsp+720], rax
    mov rcx, [rsp+104]
    cmp rcx, [rsp+112]
    jb room
    cmp rcx, 16777216
    jae fatal
    shl rcx, 1
    mov [rsp+112], rcx
    lea r9, [rcx*8+8]
    mov rcx, [rsp+64]
    xor edx, edx
    mov r8, [rsp+96]
    call qword ptr [r12+80]
    test rax, rax
    jz fatal
    mov [rsp+96], rax
room:
    mov rcx, [rsp+64]
    xor edx, edx
    mov r8, [rsp+720]
    add r8, 8
    call qword ptr [r12+8]
    test rax, rax
    jz fatal
    mov [rsp+728], rax
    mov rcx, 65001
    xor edx, edx
    lea r8, [rsp+172]
    mov r9d, -1
    add rax, 8
    mov [rsp+32], rax
    mov rax, [rsp+720]
    mov [rsp+40], rax
    mov qword ptr [rsp+48], 0
    mov qword ptr [rsp+56], 0
    call qword ptr [r12+72]
    test eax, eax
    jz finish
    mov rax, [rsp+720]
    dec rax
    mov rdx, [rsp+728]
    mov [rdx], rax
    mov rax, [rsp+96]
    mov rcx, [rsp+104]
    mov [rax+rcx*8+8], rdx
    inc qword ptr [rsp+104]
    mov qword ptr [rsp+728], 0
next:
    mov rcx, [rsp+88]
    lea rdx, [rsp+128]
    call qword ptr [r12+48]
    test eax, eax
    jnz entry
    call qword ptr [r12+64]
    cmp eax, 18
    jne finish
success:
    mov rax, [rsp+96]
    mov rdx, [rsp+104]
    mov [rax], rdx
    mov qword ptr [rsp+120], 0
    jmp finish
fatal:
    mov qword ptr [rsp+120], -3
finish:
    cmp qword ptr [rsp+88], -1
    je freepattern
    mov rcx, [rsp+88]
    call qword ptr [r12+56]
freepattern:
    cmp qword ptr [rsp+80], 0
    je freepath
    mov rcx, [rsp+64]
    xor edx, edx
    mov r8, [rsp+80]
    call qword ptr [r12+16]
freepath:
    cmp qword ptr [rsp+72], 0
    je freescratch
    mov rcx, [rsp+64]
    xor edx, edx
    mov r8, [rsp+72]
    call qword ptr [r12+16]
freescratch:
    cmp qword ptr [rsp+728], 0
    je result
    mov rcx, [rsp+64]
    xor edx, edx
    mov r8, [rsp+728]
    call qword ptr [r12+16]
result:
    cmp qword ptr [rsp+120], 0
    jne failed
    mov rax, [rsp+96]
    xor edx, edx
    jmp return
failed:
    cmp qword ptr [rsp+96], 0
    je failure_status
    mov qword ptr [rsp+736], 0
release_names:
    mov rax, [rsp+736]
    cmp rax, [rsp+104]
    jae release_array
    mov r8, [rsp+96]
    mov r8, [r8+rax*8+8]
    mov rcx, [rsp+64]
    xor edx, edx
    call qword ptr [r12+16]
    inc qword ptr [rsp+736]
    jmp release_names
release_array:
    mov rcx, [rsp+64]
    xor edx, edx
    mov r8, [rsp+96]
    call qword ptr [r12+16]
failure_status:
    xor eax, eax
    mov rdx, [rsp+120]
return:
    mov rsp, rbx
    pop rsi
    pop rdi
    pop rbx
    ret
.include "windows-path-amd64.inc"
