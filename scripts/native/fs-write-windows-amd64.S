.intel_syntax noprefix
.text
.global worker
# rdi=destination, rsi=bytes or source path, rdx=mode (text=0, bytes=1, copy=2).
# Writes through an exclusive same-directory temporary file and an atomic rename.
worker:
    push rdi
    push rsi
    push rbx
    mov rbx, rsp
    and rsp, -16
    sub rsp, 256
    mov [rsp+96], rdi
    mov [rsp+104], rsi
    mov [rsp+112], rdx
    mov qword ptr [rsp+64], 0
    mov qword ptr [rsp+72], 0
    mov qword ptr [rsp+80], 0
    mov qword ptr [rsp+88], 0
    mov qword ptr [rsp+120], -1
    mov qword ptr [rsp+128], -1
    mov qword ptr [rsp+136], 0
    mov qword ptr [rsp+144], -1
    mov qword ptr [rsp+232], 0
    call qword ptr [r12+0]
    test rax, rax
    jz fatal
    mov [rsp+64], rax
    cmp qword ptr [rsp+112], 0
    jne destination
    mov rdx, [rsp+104]
    mov r9, [rdx]
    test r9, r9
    jz destination
    cmp r9, 2147483647
    ja invalidtext
    mov ecx, 65001
    mov edx, 8
    mov r8, [rsp+104]
    add r8, 8
    mov qword ptr [rsp+32], 0
    mov qword ptr [rsp+40], 0
    call qword ptr [r12+24]
    test eax, eax
    jz invalidtext
destination:
    mov rdi, [rsp+96]
    call path_helper
    cmp rdx, -3
    je fatal
    test rdx, rdx
    jnz finish
    mov [rsp+72], rax
    cmp qword ptr [rsp+112], 2
    jne checkdest
    mov rdi, [rsp+104]
    call path_helper
    cmp rdx, -3
    je fatal
    test rdx, rdx
    jnz finish
    mov [rsp+80], rax
    mov rcx, rax
    mov edx, 0x80000000
    mov r8d, 7
    xor r9d, r9d
    mov qword ptr [rsp+32], 3
    mov qword ptr [rsp+40], 0x80
    mov qword ptr [rsp+48], 0
    call qword ptr [r12+64]
    cmp rax, -1
    je finish
    mov [rsp+120], rax
checkdest:
    mov rcx, [rsp+72]
    call qword ptr [r12+48]
    cmp eax, -1
    je parent
    test eax, 0x400
    jnz denied
parent:
    mov rdx, [rsp+72]
    xor ecx, ecx
    xor r8d, r8d
findparent:
    movzx eax, word ptr [rdx+rcx*2]
    test eax, eax
    jz parentfound
    cmp eax, 92
    jne parentnext
    lea r8, [rdx+rcx*2]
parentnext:
    inc rcx
    jmp findparent
parentfound:
    test r8, r8
    jz finish
    cmp word ptr [r8-2], 58
    jne cutparent
    add r8, 2
cutparent:
    mov [rsp+152], r8
    mov ax, [r8]
    mov [rsp+160], ax
    mov word ptr [r8], 0
    mov rdi, [rsp+72]
    call mkdir_all_wide
    mov rdx, rax
    mov r8, [rsp+152]
    mov ax, [rsp+160]
    mov [r8], ax
    test rdx, rdx
    jnz finish
    # Find the parent length again without changing the destination.
    mov rdx, [rsp+72]
    mov rcx, [rsp+152]
    sub rcx, rdx
    shr rcx, 1
    mov [rsp+168], rcx
    mov rcx, [rsp+64]
    xor edx, edx
    mov r8, [rsp+168]
    add r8, 49
    shl r8, 1
    call qword ptr [r12+8]
    test rax, rax
    jz fatal
    mov [rsp+88], rax
    mov rdi, rax
    mov rsi, [rsp+72]
    mov rcx, [rsp+168]
    rep movsw
    cmp word ptr [rdi-2], 92
    je prefix
    mov word ptr [rdi], 92
    add rdi, 2
prefix:
    lea r11, [rip+temp_prefix]
prefixloop:
    movzx eax, byte ptr [r11]
    test eax, eax
    jz hexstart
    mov [rdi], ax
    add rdi, 2
    inc r11
    jmp prefixloop
hexstart:
    mov [rsp+240], rdi
    mov word ptr [rdi+64], 0
    mov qword ptr [rsp+224], 100
retry:
    xor ecx, ecx
    lea rdx, [rsp+208]
    mov r8d, 16
    mov r9d, 2
    call qword ptr [r12+120]
    test eax, eax
    js finish
    mov rdi, [rsp+240]
    lea rsi, [rsp+208]
    lea r11, [rip+hexchars]
    mov ecx, 16
hexloop:
    movzx eax, byte ptr [rsi]
    mov edx, eax
    shr eax, 4
    and edx, 15
    movzx eax, byte ptr [r11+rax]
    mov [rdi], ax
    movzx eax, byte ptr [r11+rdx]
    mov [rdi+2], ax
    add rdi, 4
    inc rsi
    dec ecx
    jnz hexloop
    mov rcx, [rsp+88]
    mov edx, 0x40000000
    xor r8d, r8d
    xor r9d, r9d
    mov qword ptr [rsp+32], 1
    mov qword ptr [rsp+40], 0x80
    mov qword ptr [rsp+48], 0
    call qword ptr [r12+64]
    cmp rax, -1
    jne created
    call qword ptr [r12+56]
    cmp eax, 80
    je collision
    cmp eax, 183
    jne finish
collision:
    dec qword ptr [rsp+224]
    jnz retry
    jmp finish
created:
    mov [rsp+128], rax
    mov qword ptr [rsp+232], 1
    cmp qword ptr [rsp+112], 2
    je copysetup
    mov rax, [rsp+104]
    mov rcx, [rax]
    add rax, 8
    mov [rsp+176], rax
    mov [rsp+184], rcx
    jmp writechunk
copysetup:
    mov rcx, [rsp+64]
    xor edx, edx
    mov r8d, 65536
    call qword ptr [r12+8]
    test rax, rax
    jz fatal
    mov [rsp+136], rax
readchunk:
    mov rcx, [rsp+120]
    mov rdx, [rsp+136]
    mov r8d, 65536
    lea r9, [rsp+248]
    mov qword ptr [rsp+32], 0
    call qword ptr [r12+72]
    test eax, eax
    jz finish
    mov eax, [rsp+248]
    test eax, eax
    jz flush
    mov [rsp+184], rax
    mov rax, [rsp+136]
    mov [rsp+176], rax
writechunk:
    cmp qword ptr [rsp+184], 0
    je written
    mov rcx, [rsp+128]
    mov rdx, [rsp+176]
    mov r8, [rsp+184]
    cmp r8, 0x100000
    jbe writecall
    mov r8d, 0x100000
writecall:
    lea r9, [rsp+248]
    mov qword ptr [rsp+32], 0
    call qword ptr [r12+80]
    test eax, eax
    jz finish
    mov eax, [rsp+248]
    test eax, eax
    jz finish
    add [rsp+176], rax
    sub [rsp+184], rax
    jmp writechunk
written:
    cmp qword ptr [rsp+112], 2
    je readchunk
flush:
    mov rcx, [rsp+128]
    call qword ptr [r12+88]
    test eax, eax
    jz finish
    mov rcx, [rsp+128]
    call qword ptr [r12+96]
    mov qword ptr [rsp+128], -1
    test eax, eax
    jz finish
    cmp qword ptr [rsp+120], -1
    je recheck
    mov rcx, [rsp+120]
    call qword ptr [r12+96]
    mov qword ptr [rsp+120], -1
recheck:
    mov rcx, [rsp+72]
    call qword ptr [r12+48]
    cmp eax, -1
    je publish
    test eax, 0x400
    jnz denied
publish:
    mov rcx, [rsp+88]
    mov rdx, [rsp+72]
    mov r8d, 1
    call qword ptr [r12+104]
    test eax, eax
    jz finish
    mov qword ptr [rsp+232], 0
    mov qword ptr [rsp+144], 0
    jmp finish
invalidtext:
    mov qword ptr [rsp+144], -4
    jmp finish
denied:
    mov qword ptr [rsp+144], -5
    jmp finish
fatal:
    mov qword ptr [rsp+144], -3
finish:
    cmp qword ptr [rsp+128], -1
    je closesource
    mov rcx, [rsp+128]
    call qword ptr [r12+96]
closesource:
    cmp qword ptr [rsp+120], -1
    je cleantemp
    mov rcx, [rsp+120]
    call qword ptr [r12+96]
cleantemp:
    cmp qword ptr [rsp+232], 0
    je freebuffer
    mov rcx, [rsp+88]
    call qword ptr [r12+112]
freebuffer:
    cmp qword ptr [rsp+136], 0
    je freetemp
    mov rcx, [rsp+64]
    xor edx, edx
    mov r8, [rsp+136]
    call qword ptr [r12+16]
freetemp:
    cmp qword ptr [rsp+88], 0
    je freesource
    mov rcx, [rsp+64]
    xor edx, edx
    mov r8, [rsp+88]
    call qword ptr [r12+16]
freesource:
    cmp qword ptr [rsp+80], 0
    je freedest
    mov rcx, [rsp+64]
    xor edx, edx
    mov r8, [rsp+80]
    call qword ptr [r12+16]
freedest:
    cmp qword ptr [rsp+72], 0
    je result
    mov rcx, [rsp+64]
    xor edx, edx
    mov r8, [rsp+72]
    call qword ptr [r12+16]
result:
    mov rax, [rsp+144]
    mov rsp, rbx
    pop rbx
    pop rsi
    pop rdi
    ret
temp_prefix:
    .asciz ".kryndel-write-"
hexchars:
    .ascii "0123456789abcdef"
.include "windows-path-amd64.inc"
.include "windows-mkdir-all-amd64.inc"
