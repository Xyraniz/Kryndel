.intel_syntax noprefix
.text
.global worker
# r12=Win64 import table. Parse GetCommandLineW using the Go Windows
# quoting rules. Return a length-prefixed array of immutable strings.
worker:
    push rbx
    mov rbx, rsp
    and rsp, -16
    sub rsp, 160
    mov qword ptr [rsp+80], 0
    call qword ptr [r12+0]
    test rax, rax
    jz failed
    mov [rsp+64], rax
    call qword ptr [r12+24]
    test rax, rax
    jz failed
    mov [rsp+72], rax
    mov r10, rax
    xor ecx, ecx
    xor edx, edx
measure:
    movzx eax, word ptr [r10]
    test eax, eax
    jz measured
    inc rcx
    cmp eax, 32
    je space
    cmp eax, 9
    jne nextchar
space:
    inc rdx
nextchar:
    add r10, 2
    jmp measure
measured:
    mov [rsp+112], rcx
    mov [rsp+120], rdx
    mov rcx, [rsp+64]
    xor edx, edx
    mov r8, [rsp+112]
    inc r8
    shl r8, 1
    call qword ptr [r12+8]
    test rax, rax
    jz failed
    mov [rsp+80], rax
    mov rcx, [rsp+64]
    xor edx, edx
    mov r8, [rsp+120]
    inc r8
    shl r8, 3
    call qword ptr [r12+8]
    test rax, rax
    jz failed
    mov [rsp+88], rax
    mov qword ptr [rax], 0
    mov qword ptr [rsp+96], 0
    mov qword ptr [rsp+104], 1
argument:
    mov r10, [rsp+72]
skip:
    movzx eax, word ptr [r10]
    cmp eax, 32
    je skipone
    cmp eax, 9
    jne start
skipone:
    add r10, 2
    jmp skip
start:
    test eax, eax
    jz complete
    mov r11, [rsp+80]
    xor r8d, r8d
    xor r9d, r9d
parse:
    movzx eax, word ptr [r10]
    test eax, eax
    jz endarg
    cmp eax, 92
    je slash
    cmp eax, 34
    je quote
    test r9d, r9d
    jnz ordinary
    cmp eax, 32
    je endarg
    cmp eax, 9
    je endarg
ordinary:
    test r8, r8
    jz putchar
flush:
    mov word ptr [r11], 92
    add r11, 2
    dec r8
    jnz flush
putchar:
    mov [r11], ax
    add r11, 2
    add r10, 2
    jmp parse
slash:
    inc r8
    add r10, 2
    jmp parse
quote:
    mov rcx, r8
    shr rcx, 1
quote_slashes:
    test rcx, rcx
    jz quote_slashes_done
    mov word ptr [r11], 92
    add r11, 2
    dec rcx
    jmp quote_slashes
quote_slashes_done:
    test r8b, 1
    jnz literalquote
    test r9d, r9d
    jz toggle
    cmp word ptr [r10+2], 34
    jne toggle
    mov word ptr [r11], 34
    add r11, 2
    add r10, 2
toggle:
    xor r9d, 1
    jmp quoteend
literalquote:
    mov word ptr [r11], 34
    add r11, 2
quoteend:
    xor r8d, r8d
    add r10, 2
    jmp parse
endarg:
    test r8, r8
    jz argready
end_slashes:
    mov word ptr [r11], 92
    add r11, 2
    dec r8
    jnz end_slashes
argready:
    mov [rsp+72], r10
    cmp qword ptr [rsp+104], 0
    je encode
    mov qword ptr [rsp+104], 0
    jmp argument
encode:
    sub r11, [rsp+80]
    shr r11, 1
    mov [rsp+112], r11
    test r11, r11
    jz empty
    mov ecx, 65001
    xor edx, edx
    mov r8, [rsp+80]
    mov r9d, r11d
    mov qword ptr [rsp+32], 0
    mov qword ptr [rsp+40], 0
    mov qword ptr [rsp+48], 0
    mov qword ptr [rsp+56], 0
    call qword ptr [r12+32]
    test eax, eax
    jz failed
    mov [rsp+120], rax
    jmp allocstring
empty:
    mov qword ptr [rsp+120], 0
allocstring:
    mov rcx, [rsp+64]
    xor edx, edx
    mov r8, [rsp+120]
    add r8, 8
    call qword ptr [r12+8]
    test rax, rax
    jz failed
    mov [rsp+128], rax
    mov rdx, [rsp+120]
    mov [rax], rdx
    test rdx, rdx
    jz append
    mov ecx, 65001
    xor edx, edx
    mov r8, [rsp+80]
    mov r9d, [rsp+112]
    add rax, 8
    mov [rsp+32], rax
    mov rax, [rsp+120]
    mov [rsp+40], rax
    mov qword ptr [rsp+48], 0
    mov qword ptr [rsp+56], 0
    call qword ptr [r12+32]
    test eax, eax
    jz failed
append:
    mov rax, [rsp+88]
    mov rcx, [rsp+96]
    mov rdx, [rsp+128]
    mov [rax+rcx*8+8], rdx
    inc rcx
    mov [rsp+96], rcx
    mov [rax], rcx
    jmp argument
complete:
    mov rcx, [rsp+64]
    xor edx, edx
    mov r8, [rsp+80]
    call qword ptr [r12+16]
    mov rax, [rsp+88]
    mov rsp, rbx
    pop rbx
    ret
failed:
    xor eax, eax
    mov rsp, rbx
    pop rbx
    ret
