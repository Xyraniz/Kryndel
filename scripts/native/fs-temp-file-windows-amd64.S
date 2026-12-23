.intel_syntax noprefix
.text
.global worker
# rdi=temporary directory string, rsi=filename prefix, r12=Win64 imports.
# The returned string owns a uniquely created, closed file.
worker:
    push rdi
    push rsi
    push rbx
    mov rbx, rsp
    and rsp, -16
    sub rsp, 176
    mov [rsp+96], rdi
    mov [rsp+104], rsi
    mov qword ptr [rsp+64], 0
    mov qword ptr [rsp+72], 0
    mov qword ptr [rsp+80], 0
    mov qword ptr [rsp+88], -1
    mov qword ptr [rsp+112], 0
    mov qword ptr [rsp+120], 0
    mov qword ptr [rsp+128], -1
    mov rax, [rsi]
    xor ecx, ecx
validate:
    cmp rcx, rax
    jae validated
    mov dl, [rsi+rcx+8]
    test dl, dl
    jz finish
    cmp dl, 47
    je finish
    cmp dl, 92
    je finish
    inc rcx
    jmp validate
validated:
    mov rax, [rdi]
    test rax, rax
    jz failed
    mov [rsp+136], rax
    mov rax, [rsi]
    mov [rsp+144], rax
    call qword ptr [r12+0]
    test rax, rax
    jz fatal
    mov [rsp+64], rax
    mov rcx, rax
    xor edx, edx
    mov r8, [rsp+136]
    add r8, [rsp+144]
    add r8, 42
    call qword ptr [r12+8]
    test rax, rax
    jz fatal
    mov [rsp+72], rax
    mov rdi, rax
    add rdi, 8
    mov rsi, [rsp+96]
    add rsi, 8
    mov rcx, [rsp+136]
    rep movsb
    cmp byte ptr [rdi-1], 92
    je separator
    cmp byte ptr [rdi-1], 47
    je separator
    mov byte ptr [rdi], 92
    inc rdi
separator:
    mov rsi, [rsp+104]
    add rsi, 8
    mov rcx, [rsp+144]
    rep movsb
    mov byte ptr [rdi], 45
    inc rdi
    mov [rsp+152], rdi
    mov rax, rdi
    sub rax, [rsp+72]
    sub rax, 8
    add rax, 32
    mov rdx, [rsp+72]
    mov [rdx], rax
    mov qword ptr [rsp+160], 100
retry:
    xor ecx, ecx
    lea rdx, [rsp+80]
    mov r8d, 16
    mov r9d, 2
    call qword ptr [r12+40]
    test eax, eax
    js failed
    mov rdi, [rsp+152]
    lea rsi, [rsp+80]
    mov ecx, 16
    lea r11, [rip+hexchars]
hexloop:
    movzx eax, byte ptr [rsi]
    mov edx, eax
    shr eax, 4
    and edx, 15
    mov al, [r11+rax]
    mov [rdi], al
    mov al, [r11+rdx]
    mov [rdi+1], al
    add rdi, 2
    inc rsi
    dec ecx
    jnz hexloop
    mov rdi, [rsp+72]
    call path_helper
    cmp rdx, -3
    je fatal
    test rdx, rdx
    jnz failed
    mov [rsp+112], rax
    mov rcx, rax
    mov edx, 0xc0000000
    mov r8d, 3
    xor r9d, r9d
    mov qword ptr [rsp+32], 1
    mov qword ptr [rsp+40], 0x80
    mov qword ptr [rsp+48], 0
    call qword ptr [r12+48]
    cmp rax, -1
    je collision
    mov rcx, rax
    call qword ptr [r12+56]
    test eax, eax
    jz closefailed
    mov qword ptr [rsp+128], 0
    jmp finish
collision:
    call qword ptr [r12+64]
    cmp eax, 80
    je retryfree
    cmp eax, 183
    jne failed
retryfree:
    mov rcx, [rsp+64]
    xor edx, edx
    mov r8, [rsp+112]
    call qword ptr [r12+16]
    mov qword ptr [rsp+112], 0
    dec qword ptr [rsp+160]
    jnz retry
    jmp failed
closefailed:
    mov rcx, [rsp+112]
    call qword ptr [r12+72]
failed:
    mov qword ptr [rsp+128], -2
    jmp finish
fatal:
    mov qword ptr [rsp+128], -3
finish:
    cmp qword ptr [rsp+112], 0
    je freeresult
    mov rcx, [rsp+64]
    xor edx, edx
    mov r8, [rsp+112]
    call qword ptr [r12+16]
freeresult:
    cmp qword ptr [rsp+128], 0
    je done
    cmp qword ptr [rsp+72], 0
    je done
    mov rcx, [rsp+64]
    xor edx, edx
    mov r8, [rsp+72]
    call qword ptr [r12+16]
    mov qword ptr [rsp+72], 0
done:
    mov rax, [rsp+72]
    mov rdx, [rsp+128]
    mov rsp, rbx
    pop rbx
    pop rsi
    pop rdi
    ret
hexchars:
    .ascii "0123456789abcdef"
.include "windows-path-amd64.inc"
