.intel_syntax noprefix
.text
.global worker
# rdi=path, rdx=read limit, r12=Win64 import table.
# Return rax=packed bytes, rdx=0 or -1 (I/O), -2 (limit), -3 (allocation), -4 (invalid UTF-8).
worker:
    push rbx
    mov rbx, rsp
    and rsp, -16
    sub rsp, 176
    mov [rsp+96], rdi
    mov [rsp+104], rdx
    mov qword ptr [rsp+64], 0
    mov qword ptr [rsp+72], 0
    mov qword ptr [rsp+80], 0
    mov qword ptr [rsp+88], -1
    mov qword ptr [rsp+112], 0
    mov qword ptr [rsp+120], 0
    mov qword ptr [rsp+128], -1
    mov rax, [rdi]
    mov [rsp+136], rax
    xor ecx, ecx
scan:
    cmp rcx, rax
    jae scanned
    cmp byte ptr [rdi+rcx+8], 0
    je failed
    inc rcx
    jmp scan
scanned:
    cmp rax, 131068
    ja failed
    call qword ptr [r12+0]
    mov [rsp+64], rax
    mov rcx, rax
    xor edx, edx
    mov r8, [rsp+136]
    inc r8
    shl r8, 1
    cmp r8, 4
    jae namealloc
    mov r8d, 4
namealloc:
    call qword ptr [r12+8]
    test rax, rax
    jz fatal
    mov [rsp+72], rax
    cmp qword ptr [rsp+136], 0
    jne convert
    mov word ptr [rax], 46
    mov word ptr [rax+2], 0
    jmp normalize
convert:
    mov ecx, 65001
    xor edx, edx
    mov r8, [rsp+96]
    add r8, 8
    mov r9d, [rsp+136]
    mov [rsp+32], rax
    mov [rsp+40], r9
    call qword ptr [r12+24]
    test eax, eax
    jz failed
    mov rdx, [rsp+72]
    mov word ptr [rdx+rax*2], 0
normalize:
    mov rcx, [rsp+72]
    xor edx, edx
    xor r8d, r8d
    xor r9d, r9d
    call qword ptr [r12+40]
    test eax, eax
    jz failed
    mov [rsp+144], rax
    mov rcx, [rsp+64]
    xor edx, edx
    mov r8, rax
    shl r8, 1
    call qword ptr [r12+8]
    test rax, rax
    jz fatal
    mov [rsp+80], rax
    mov rcx, [rsp+72]
    mov edx, [rsp+144]
    mov r8, rax
    xor r9d, r9d
    call qword ptr [r12+40]
    test eax, eax
    jz failed
    cmp eax, [rsp+144]
    jae failed
    mov rdx, [rsp+80]
    cmp eax, 1
    jbe openfile
    cmp word ptr [rdx+rax*2-2], 92
    jne openfile
    cmp word ptr [rdx+rax*2-4], 58
    je openfile
    mov word ptr [rdx+rax*2-2], 0
openfile:
    mov rcx, [rsp+80]
    mov edx, 0x80000000
    mov r8d, 7
    xor r9d, r9d
    mov qword ptr [rsp+32], 3
    mov qword ptr [rsp+40], 0x80
    mov qword ptr [rsp+48], 0
    call qword ptr [r12+32]
    cmp rax, -1
    je failed
    mov [rsp+88], rax
    mov rax, [rsp+104]
    cmp rax, 4096
    jbe initial
    mov eax, 4096
initial:
    mov [rsp+152], rax
    mov rcx, [rsp+64]
    xor edx, edx
    mov r8, rax
    add r8, 8
    call qword ptr [r12+8]
    test rax, rax
    jz fatal
    mov [rsp+112], rax
readloop:
    mov rax, [rsp+120]
    cmp rax, [rsp+152]
    jb readchunk
    cmp rax, [rsp+104]
    jae probe
    mov rdx, rax
    shl rdx, 1
    cmp rdx, [rsp+104]
    jbe grow
    mov rdx, [rsp+104]
grow:
    mov [rsp+152], rdx
    mov rcx, [rsp+64]
    xor edx, edx
    mov r8, [rsp+112]
    mov r9, [rsp+152]
    add r9, 8
    call qword ptr [r12+56]
    test rax, rax
    jz fatal
    mov [rsp+112], rax
readchunk:
    mov r8, [rsp+152]
    sub r8, [rsp+120]
    cmp r8, 0x100000
    jbe chunkready
    mov r8d, 0x100000
chunkready:
    mov rdx, [rsp+112]
    add rdx, 8
    add rdx, [rsp+120]
    jmp readcall
probe:
    lea rdx, [rsp+160]
    mov r8d, 1
readcall:
    mov rcx, [rsp+88]
    lea r9, [rsp+168]
    mov qword ptr [rsp+32], 0
    call qword ptr [r12+48]
    test eax, eax
    jz failed
    mov eax, [rsp+168]
    test eax, eax
    jz readcomplete
    mov rcx, [rsp+120]
    cmp rcx, [rsp+152]
    jae limit
    add rcx, rax
    mov [rsp+120], rcx
    jmp readloop
readcomplete:
    # Validate text before publishing it, so a failed conversion frees the buffer.
    test rsi, rsi
    jnz shrink
    cmp qword ptr [rsp+120], 0
    je shrink
    cmp qword ptr [rsp+120], 2147483647
    ja limit
    mov ecx, 65001
    mov edx, 8
    mov r8, [rsp+112]
    add r8, 8
    mov r9d, [rsp+120]
    mov qword ptr [rsp+32], 0
    mov qword ptr [rsp+40], 0
    call qword ptr [r12+24]
    test eax, eax
    jz invalidtext
shrink:
    mov rax, [rsp+112]
    mov rdx, [rsp+120]
    mov [rax], rdx
    # Shrink the packed object when possible.
    mov rcx, [rsp+64]
    xor edx, edx
    mov r8, rax
    mov r9, [rsp+120]
    add r9, 8
    call qword ptr [r12+56]
    test rax, rax
    jz success
    mov [rsp+112], rax
success:
    mov qword ptr [rsp+128], 0
    jmp finish
invalidtext:
    mov qword ptr [rsp+128], -4
    jmp finish
limit:
    mov qword ptr [rsp+128], -2
    jmp finish
failed:
    mov qword ptr [rsp+128], -1
    jmp finish
fatal:
    mov qword ptr [rsp+128], -3
finish:
    cmp qword ptr [rsp+88], -1
    je closepath
    mov rcx, [rsp+88]
    call qword ptr [r12+64]
closepath:
    cmp qword ptr [rsp+80], 0
    je freename
    mov rcx, [rsp+64]
    xor edx, edx
    mov r8, [rsp+80]
    call qword ptr [r12+16]
freename:
    cmp qword ptr [rsp+72], 0
    je freeoutput
    mov rcx, [rsp+64]
    xor edx, edx
    mov r8, [rsp+72]
    call qword ptr [r12+16]
freeoutput:
    cmp qword ptr [rsp+128], 0
    je result
    cmp qword ptr [rsp+112], 0
    je result
    mov rcx, [rsp+64]
    xor edx, edx
    mov r8, [rsp+112]
    call qword ptr [r12+16]
result:
    mov rax, [rsp+112]
    mov rdx, [rsp+128]
    mov rsp, rbx
    pop rbx
    ret
