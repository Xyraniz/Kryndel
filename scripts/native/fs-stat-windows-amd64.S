.intel_syntax noprefix
.text
.global worker
# rdi=Kryndel path, rsi=operation, r12=Win64 import table.
# Return rax=value or -1 (NUL) or -2 (OS error), -3 (allocation failure).
worker:
    push rbx
    mov rbx, rsp
    and rsp, -16
    sub rsp, 192
    mov [rsp+88], rdi
    mov [rsp+96], rsi
    mov qword ptr [rsp+64], 0
    mov qword ptr [rsp+72], 0
    mov qword ptr [rsp+80], -1
    mov qword ptr [rsp+104], 0
    mov qword ptr [rsp+120], 0
    mov qword ptr [rsp+184], 0
    mov rax, [rdi]
    mov [rsp+112], rax
    xor ecx, ecx
scan:
    cmp rcx, rax
    jae scanned
    cmp byte ptr [rdi+rcx+8], 0
    je invalid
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
    jae allocate
    mov r8d, 4
allocate:
    call qword ptr [r12+8]
    test rax, rax
    jz fatal
    mov [rsp+72], rax
    cmp qword ptr [rsp+112], 0
    jne convert
    mov word ptr [rax], 46
    mov word ptr [rax+2], 0
    jmp lookup
convert:
    mov ecx, 65001
    xor edx, edx
    mov r8, [rsp+88]
    add r8, 8
    mov r9d, [rsp+112]
    mov [rsp+32], rax
    mov [rsp+40], r9
    call qword ptr [r12+24]
    test eax, eax
    jz failed
    mov rdx, [rsp+72]
    mov word ptr [rdx+rax*2], 0
lookup:
    # GetFullPathNameW applies Windows path cleaning before opening the path.
    mov rcx, [rsp+72]
    xor edx, edx
    xor r8d, r8d
    xor r9d, r9d
    call qword ptr [r12+72]
    test eax, eax
    jz failed
    mov [rsp+112], rax
    mov rcx, [rsp+64]
    xor edx, edx
    mov r8, rax
    shl r8, 1
    call qword ptr [r12+8]
    test rax, rax
    jz fatal
    mov [rsp+184], rax
    mov rcx, [rsp+72]
    mov edx, [rsp+112]
    mov r8, rax
    xor r9d, r9d
    call qword ptr [r12+72]
    test eax, eax
    jz failed
    cmp eax, [rsp+112]
    jae failed
    # filepath.Clean removes trailing separators except at a drive root.
    mov rdx, [rsp+184]
    cmp eax, 1
    jbe pathready
    cmp word ptr [rdx+rax*2-2], 92
    jne pathready
    cmp word ptr [rdx+rax*2-4], 58
    je pathready
    mov word ptr [rdx+rax*2-2], 0
pathready:
    cmp qword ptr [rsp+96], 4
    jne openfile
    mov rcx, [rsp+184]
    call qword ptr [r12+32]
    cmp eax, -1
    jne exists
    call qword ptr [r12+64]
    cmp eax, 2
    je missing
    cmp eax, 3
    je missing
    jmp failed
exists:
    mov qword ptr [rsp+104], 1
    jmp finish
openfile:
    mov rcx, [rsp+184]
    xor edx, edx
    mov r8d, 7
    xor r9d, r9d
    mov qword ptr [rsp+32], 3
    mov qword ptr [rsp+40], 0x02000000
    mov qword ptr [rsp+48], 0
    call qword ptr [r12+40]
    cmp rax, -1
    je failed
    mov [rsp+80], rax
    mov rcx, rax
    lea rdx, [rsp+128]
    call qword ptr [r12+48]
    test eax, eax
    jz failed
    mov rax, [rsp+96]
    cmp rax, 2
    je size
    cmp rax, 3
    je modified
    mov eax, [rsp+128]
    test eax, 16
    setnz al
    movzx eax, al
    cmp qword ptr [rsp+96], 0
    jne boolean
    xor eax, 1
boolean:
    mov [rsp+104], rax
    jmp finish
size:
    mov eax, [rsp+160]
    shl rax, 32
    mov edx, [rsp+164]
    or rax, rdx
    mov [rsp+104], rax
    jmp finish
modified:
    mov eax, [rsp+152]
    shl rax, 32
    mov edx, [rsp+148]
    or rax, rdx
    xor edx, edx
    mov ecx, 10000000
    div rcx
    mov rcx, 11644473600
    sub rax, rcx
    mov [rsp+104], rax
    jmp finish
invalid:
    cmp qword ptr [rsp+96], 2
    jb missing
    mov qword ptr [rsp+120], -1
    jmp finish
failed:
    cmp qword ptr [rsp+96], 2
    jae numericfailure
    jmp missing
numericfailure:
    mov qword ptr [rsp+120], -2
    jmp finish
missing:
    mov qword ptr [rsp+104], 0
    jmp finish
fatal:
    mov qword ptr [rsp+120], -3
finish:
    cmp qword ptr [rsp+80], -1
    je nohandle
    mov rcx, [rsp+80]
    call qword ptr [r12+56]
nohandle:
    cmp qword ptr [rsp+184], 0
    je nonormalized
    mov rcx, [rsp+64]
    xor edx, edx
    mov r8, [rsp+184]
    call qword ptr [r12+16]
nonormalized:
    cmp qword ptr [rsp+72], 0
    je done
    mov rcx, [rsp+64]
    xor edx, edx
    mov r8, [rsp+72]
    call qword ptr [r12+16]
done:
    mov rax, [rsp+104]
    mov rdx, [rsp+120]
    mov rsp, rbx
    pop rbx
    ret
