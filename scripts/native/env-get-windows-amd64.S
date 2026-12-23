.intel_syntax noprefix
.text
.global worker
worker:
    push rbx
    mov rbx, rsp
    and rsp, -16
    sub rsp, 128
    mov qword ptr [rsp+72], 0
    mov qword ptr [rsp+80], 0
    mov qword ptr [rsp+88], rdi
    mov qword ptr [rsp+120], 0
    mov rax, [rdi]
    test rax, rax
    jz finish
    mov [rsp+96], rax
    xor ecx, ecx
scan:
    cmp byte ptr [rdi+rcx+8], 0
    je badname
    inc rcx
    cmp rcx, rax
    jb scan
    cmp rax, 131068
    ja finish
    call qword ptr [r12+0]
    mov [rsp+64], rax
    mov rcx, rax
    xor edx, edx
    mov r8, [rsp+96]
    inc r8
    shl r8, 1
    call qword ptr [r12+8]
    test rax, rax
    jz fatal
    mov [rsp+72], rax
    mov ecx, 65001
    xor edx, edx
    mov r8, [rsp+88]
    add r8, 8
    mov r9d, [rsp+96]
    mov [rsp+32], rax
    mov [rsp+40], r9
    call qword ptr [r12+24]
    test eax, eax
    jz badvalue
    mov rdx, [rsp+72]
    mov word ptr [rdx+rax*2], 0
    xor ecx, ecx
    call qword ptr [r12+48]
    mov rcx, [rsp+72]
    xor edx, edx
    xor r8d, r8d
    call qword ptr [r12+40]
    test eax, eax
    jz zeroquery
    mov [rsp+104], rax
    mov rcx, [rsp+64]
    xor edx, edx
    mov r8, rax
    shl r8, 1
    call qword ptr [r12+8]
    test rax, rax
    jz fatal
    mov [rsp+80], rax
    xor ecx, ecx
    call qword ptr [r12+48]
    mov rcx, [rsp+72]
    mov rdx, [rsp+80]
    mov r8d, [rsp+104]
    call qword ptr [r12+40]
    test eax, eax
    jz zeroresult
    cmp eax, [rsp+104]
    jae finish
    mov [rsp+112], rax
    jmp convert
zeroquery:
    call qword ptr [r12+56]
    test eax, eax
    jnz finish
    mov qword ptr [rsp+112], 0
    jmp convert
zeroresult:
    call qword ptr [r12+56]
    test eax, eax
    jnz finish
    mov qword ptr [rsp+112], 0
convert:
    cmp qword ptr [rsp+112], 0
    je empty
    mov ecx, 65001
    xor edx, edx
    mov r8, [rsp+80]
    mov r9d, [rsp+112]
    mov qword ptr [rsp+32], 0
    mov qword ptr [rsp+40], 0
    mov qword ptr [rsp+48], 0
    mov qword ptr [rsp+56], 0
    call qword ptr [r12+32]
    test eax, eax
    jz badvalue
    mov [rsp+96], rax
    jmp allocate
empty:
    mov qword ptr [rsp+96], 0
allocate:
    mov rcx, [rsp+64]
    xor edx, edx
    mov r8, [rsp+96]
    add r8, 8
    call qword ptr [r12+8]
    test rax, rax
    jz fatal
    mov [rsp+120], rax
    mov rdx, [rsp+96]
    mov [rax], rdx
    test rdx, rdx
    jz finish
    mov ecx, 65001
    xor edx, edx
    mov r8, [rsp+80]
    mov r9d, [rsp+112]
    add rax, 8
    mov [rsp+32], rax
    mov rax, [rsp+96]
    mov [rsp+40], rax
    mov qword ptr [rsp+48], 0
    mov qword ptr [rsp+56], 0
    call qword ptr [r12+32]
    test eax, eax
    jnz finish
    mov rcx, [rsp+64]
    xor edx, edx
    mov r8, [rsp+120]
    call qword ptr [r12+16]
badvalue:
    mov qword ptr [rsp+120], -2
    jmp finish
badname:
    mov qword ptr [rsp+120], -1
finish:
    cmp qword ptr [rsp+72], 0
    je done
    mov rcx, [rsp+64]
    xor edx, edx
    mov r8, [rsp+72]
    call qword ptr [r12+16]
    cmp qword ptr [rsp+80], 0
    je done
    mov rcx, [rsp+64]
    xor edx, edx
    mov r8, [rsp+80]
    call qword ptr [r12+16]
done:
    mov rax, [rsp+120]
    mov rsp, rbx
    pop rbx
    ret
fatal:
    mov qword ptr [rsp+120], -3
    jmp finish
