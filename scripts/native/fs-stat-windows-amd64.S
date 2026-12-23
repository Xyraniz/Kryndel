.intel_syntax noprefix
.text
.global worker
# rdi=path, rsi=operation, r12=Win64 imports. Return value in rax, status in rdx.
worker:
    push rbx
    mov rbx, rsp
    and rsp, -16
    sub rsp, 176
    mov [rsp+88], rsi
    mov qword ptr [rsp+64], 0
    mov qword ptr [rsp+72], 0
    mov qword ptr [rsp+80], -1
    mov qword ptr [rsp+96], 0
    mov qword ptr [rsp+104], 0
    call path_helper
    test rdx, rdx
    jnz pathfailed
    mov [rsp+72], rax
    call qword ptr [r12+0]
    mov [rsp+64], rax
    cmp qword ptr [rsp+88], 4
    jne openfile
    mov rcx, [rsp+72]
    call qword ptr [r12+40]
    cmp eax, -1
    jne exists
    call qword ptr [r12+72]
    cmp eax, 2
    je finish
    cmp eax, 3
    je finish
    jmp failed
exists:
    mov qword ptr [rsp+96], 1
    jmp finish
openfile:
    mov rcx, [rsp+72]
    xor edx, edx
    mov r8d, 7
    xor r9d, r9d
    mov qword ptr [rsp+32], 3
    mov qword ptr [rsp+40], 0x02000000
    mov qword ptr [rsp+48], 0
    call qword ptr [r12+48]
    cmp rax, -1
    je failed
    mov [rsp+80], rax
    mov rcx, rax
    lea rdx, [rsp+112]
    call qword ptr [r12+56]
    test eax, eax
    jz failed
    mov rax, [rsp+88]
    cmp rax, 2
    je size
    cmp rax, 3
    je modified
    mov eax, [rsp+112]
    test eax, 16
    setnz al
    movzx eax, al
    cmp qword ptr [rsp+88], 0
    jne boolean
    xor eax, 1
boolean:
    mov [rsp+96], rax
    jmp finish
size:
    mov eax, [rsp+144]
    shl rax, 32
    mov edx, [rsp+148]
    or rax, rdx
    mov [rsp+96], rax
    jmp finish
modified:
    mov eax, [rsp+136]
    shl rax, 32
    mov edx, [rsp+132]
    or rax, rdx
    xor edx, edx
    mov ecx, 10000000
    div rcx
    mov rcx, 11644473600
    sub rax, rcx
    mov [rsp+96], rax
    jmp finish
pathfailed:
    cmp rdx, -3
    je fatal
    cmp qword ptr [rsp+88], 2
    jb finish
    mov [rsp+104], rdx
    jmp finish
failed:
    cmp qword ptr [rsp+88], 2
    jb finish
    mov qword ptr [rsp+104], -2
    jmp finish
fatal:
    mov qword ptr [rsp+104], -3
finish:
    cmp qword ptr [rsp+80], -1
    je freepath
    mov rcx, [rsp+80]
    call qword ptr [r12+64]
freepath:
    cmp qword ptr [rsp+72], 0
    je done
    mov rcx, [rsp+64]
    xor edx, edx
    mov r8, [rsp+72]
    call qword ptr [r12+16]
done:
    mov rax, [rsp+96]
    mov rdx, [rsp+104]
    mov rsp, rbx
    pop rbx
    ret
.include "windows-path-amd64.inc"
