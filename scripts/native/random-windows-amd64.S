.intel_syntax noprefix
.text
.global worker
# rdi=requested length, r12=Win64 import table.
# Return packed bytes in rax, status in rdx (-1 length, -2 RNG, -3 allocation).
worker:
    push rbx
    mov rbx, rsp
    and rsp, -16
    sub rsp, 128
    mov [rsp+64], rdi
    mov qword ptr [rsp+72], 0
    mov qword ptr [rsp+80], 0
    mov qword ptr [rsp+88], 0
    mov qword ptr [rsp+96], -1
    cmp rdi, 1
    jl finish
    cmp rdi, 1024
    jg finish
    mov qword ptr [rsp+96], -2
    call qword ptr [r12+0]
    mov [rsp+112], rax
    mov rcx, rax
    xor edx, edx
    mov r8, [rsp+64]
    add r8, 8
    call qword ptr [r12+8]
    test rax, rax
    jz fatal
    mov [rsp+80], rax
    mov rdx, [rsp+64]
    mov [rax], rdx
    xor ecx, ecx
    lea rdx, [rax+8]
    mov r8d, [rsp+64]
    mov r9d, 2
    call qword ptr [r12+24]
    test eax, eax
    js finish
    mov qword ptr [rsp+96], 0
    jmp finish
fatal:
    mov qword ptr [rsp+96], -3
finish:
    cmp qword ptr [rsp+80], 0
    je done
    cmp qword ptr [rsp+96], 0
    je done
    mov rcx, [rsp+112]
    xor edx, edx
    mov r8, [rsp+80]
    call qword ptr [r12+16]
    mov qword ptr [rsp+80], 0
done:
    mov rax, [rsp+80]
    mov rdx, [rsp+96]
    mov rsp, rbx
    pop rbx
    ret
