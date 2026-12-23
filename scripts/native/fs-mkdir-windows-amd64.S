.intel_syntax noprefix
.text
.global worker
# rdi=path, rsi=recursive, r12=Win64 import table. Return status in rax.
worker:
    push rbx
    mov rbx, rsp
    and rsp, -16
    sub rsp, 176
    mov [rsp+96], rdi
    mov [rsp+104], rsi
    mov qword ptr [rsp+64], 0
    mov qword ptr [rsp+72], 0
    mov qword ptr [rsp+80], 0
    mov qword ptr [rsp+144], 0
    mov qword ptr [rsp+88], -1
    mov rax, [rdi]
    mov [rsp+112], rax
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
    mov r8, [rsp+112]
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
    cmp qword ptr [rsp+112], 0
    jne convert
    mov word ptr [rax], 46
    mov word ptr [rax+2], 0
    jmp normalize
convert:
    mov ecx, 65001
    xor edx, edx
    mov r8, [rsp+96]
    add r8, 8
    mov r9d, [rsp+112]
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
    call qword ptr [r12+32]
    test eax, eax
    jz failed
    mov [rsp+120], rax
    mov rcx, [rsp+64]
    xor edx, edx
    mov r8, rax
    add r8, 8
    shl r8, 1
    call qword ptr [r12+8]
    test rax, rax
    jz fatal
    mov [rsp+144], rax
    add rax, 16
    mov [rsp+80], rax
    mov rcx, [rsp+72]
    mov edx, [rsp+120]
    mov r8, rax
    xor r9d, r9d
    call qword ptr [r12+32]
    test eax, eax
    jz failed
    cmp eax, [rsp+120]
    jae failed
    mov [rsp+128], rax
    mov rdx, [rsp+80]
    cmp eax, 1
    jbe normalized
    cmp word ptr [rdx+rax*2-2], 92
    jne normalized
    cmp word ptr [rdx+rax*2-4], 58
    je normalized
    mov word ptr [rdx+rax*2-2], 0
normalized:
    # Win32 APIs need an extended absolute path for long paths.
    mov rdx, [rsp+80]
    cmp qword ptr [rsp+128], 248
    jb pathready
    cmp word ptr [rdx], 92
    jne driveprefix
    cmp word ptr [rdx+2], 92
    jne driveprefix
    cmp word ptr [rdx+4], 63
    je pathready
    cmp word ptr [rdx+4], 46
    je pathready
    sub rdx, 12
    mov word ptr [rdx], 92
    mov word ptr [rdx+2], 92
    mov word ptr [rdx+4], 63
    mov word ptr [rdx+6], 92
    mov word ptr [rdx+8], 85
    mov word ptr [rdx+10], 78
    mov word ptr [rdx+12], 67
    mov word ptr [rdx+14], 92
    add qword ptr [rsp+128], 6
    jmp prefixed
driveprefix:
    sub rdx, 8
    mov word ptr [rdx], 92
    mov word ptr [rdx+2], 92
    mov word ptr [rdx+4], 63
    mov word ptr [rdx+6], 92
    add qword ptr [rsp+128], 4
prefixed:
    mov [rsp+80], rdx
pathready:
    cmp qword ptr [rsp+104], 0
    je createone
    # Existing directories, including volume roots, succeed immediately.
    mov rcx, [rsp+80]
    call qword ptr [r12+48]
    cmp eax, -1
    je rootstart
    test eax, 16
    jnz success
    jmp failed
rootstart:
    mov rdx, [rsp+80]
    cmp word ptr [rdx+2], 58
    jne unc
    mov ecx, 3
    jmp walk
unc:
    mov ecx, 2
    cmp word ptr [rdx+4], 63
    jne uncparts
    cmp word ptr [rdx+10], 58
    jne extendedunc
    mov ecx, 7
    jmp walk
extendedunc:
    mov ecx, 8
uncparts:
    mov r8d, 2
uncscan:
    cmp rcx, [rsp+128]
    jae createone
    cmp word ptr [rdx+rcx*2], 92
    jne uncnext
    dec r8d
    jz uncend
uncnext:
    inc rcx
    jmp uncscan
uncend:
    inc rcx
walk:
    mov [rsp+136], rcx
walknext:
    mov rcx, [rsp+136]
    cmp rcx, [rsp+128]
    jae createone
    mov rdx, [rsp+80]
    cmp word ptr [rdx+rcx*2], 0
    je createone
    cmp word ptr [rdx+rcx*2], 92
    jne advance
    mov word ptr [rdx+rcx*2], 0
    mov rcx, rdx
    xor edx, edx
    call qword ptr [r12+40]
    test eax, eax
    jnz restore
    call qword ptr [r12+56]
    cmp eax, 183
    jne failed
    mov rcx, [rsp+80]
    call qword ptr [r12+48]
    cmp eax, -1
    je failed
    test eax, 16
    jz failed
restore:
    mov rdx, [rsp+80]
    mov rcx, [rsp+136]
    mov word ptr [rdx+rcx*2], 92
advance:
    inc qword ptr [rsp+136]
    jmp walknext
createone:
    mov rcx, [rsp+80]
    xor edx, edx
    call qword ptr [r12+40]
    test eax, eax
    jnz success
    cmp qword ptr [rsp+104], 0
    je failed
    call qword ptr [r12+56]
    cmp eax, 183
    jne failed
    mov rcx, [rsp+80]
    call qword ptr [r12+48]
    cmp eax, -1
    je failed
    test eax, 16
    jz failed
success:
    mov qword ptr [rsp+88], 0
    jmp finish
failed:
    mov qword ptr [rsp+88], -1
    jmp finish
fatal:
    mov qword ptr [rsp+88], -3
finish:
    cmp qword ptr [rsp+144], 0
    je freename
    mov rcx, [rsp+64]
    xor edx, edx
    mov r8, [rsp+144]
    call qword ptr [r12+16]
freename:
    cmp qword ptr [rsp+72], 0
    je done
    mov rcx, [rsp+64]
    xor edx, edx
    mov r8, [rsp+72]
    call qword ptr [r12+16]
done:
    mov rax, [rsp+88]
    mov rsp, rbx
    pop rbx
    ret
