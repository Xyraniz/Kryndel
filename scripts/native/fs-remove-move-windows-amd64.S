.intel_syntax noprefix
.text
.global worker
# rdi=source, rsi=destination (0 for remove), r12=Win64 import table.
worker:
    push rbx
    mov rbx, rsp
    and rsp, -16
    sub rsp, 112
    mov [rsp+64], rdi
    mov [rsp+72], rsi
    mov qword ptr [rsp+80], 0
    mov qword ptr [rsp+88], 0
    mov qword ptr [rsp+96], -1
    call path_helper
    test rdx, rdx
    jnz pathfailed
    mov [rsp+80], rax
    cmp qword ptr [rsp+72], 0
    je remove
    mov rdi, [rsp+72]
    call path_helper
    test rdx, rdx
    jnz pathfailed
    mov [rsp+88], rax
    mov rcx, [rsp+80]
    mov rdx, rax
    mov r8d, 1
    call qword ptr [r12+56]
    test eax, eax
    jz finish
    jmp success
remove:
    mov rcx, [rsp+80]
    call qword ptr [r12+40]
    test eax, eax
    jnz success
    mov rcx, [rsp+80]
    call qword ptr [r12+48]
    test eax, eax
    jz finish
success:
    mov qword ptr [rsp+96], 0
    jmp finish
pathfailed:
    mov [rsp+96], rdx
finish:
    call qword ptr [r12+0]
    mov [rsp+104], rax
    cmp qword ptr [rsp+88], 0
    je freesource
    mov rcx, rax
    xor edx, edx
    mov r8, [rsp+88]
    call qword ptr [r12+16]
freesource:
    cmp qword ptr [rsp+80], 0
    je done
    mov rcx, [rsp+104]
    xor edx, edx
    mov r8, [rsp+80]
    call qword ptr [r12+16]
done:
    mov rax, [rsp+96]
    mov rsp, rbx
    pop rbx
    ret

.include "windows-path-amd64.inc"
