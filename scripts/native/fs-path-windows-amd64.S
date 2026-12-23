.intel_syntax noprefix
.text
.global worker
# rdi=Kryndel path or 0 for the system temporary directory.
# r12=imports (heap, alloc, free, UTF8->wide, fullpath, wide->UTF8,
# GetModuleHandleW, GetProcAddress, GetTempPathW). Return string/status.
worker:
    push rbx
    mov rbx, rsp
    and rsp, -16
    sub rsp, 160
    mov [rsp+136], rdi
    mov qword ptr [rsp+64], 0
    mov qword ptr [rsp+72], 0
    mov qword ptr [rsp+88], 0
    mov qword ptr [rsp+112], -1
    call qword ptr [r12+0]
    test rax, rax
    jz fatal
    mov [rsp+64], rax
    cmp qword ptr [rsp+136], 0
    je temp
    mov rdi, [rsp+136]
    mov qword ptr [rsp+120], 0
    cmp qword ptr [rdi], 4
    jb absolute
    cmp dword ptr [rdi+8], 0x5c3f5c5c
    je explicit
    cmp dword ptr [rdi+8], 0x5c2e5c5c
    jne absolute
explicit:
    mov qword ptr [rsp+120], 1
absolute:
    call path_helper
    test rdx, rdx
    jnz pathfailed
    mov [rsp+72], rax
    mov [rsp+80], rax
    cmp qword ptr [rsp+120], 0
    jne wide_length
    # Inspect UTF-16 code units individually for an added extended prefix.
    cmp word ptr [rax], 92
    jne wide_length
    cmp word ptr [rax+2], 92
    jne wide_length
    cmp word ptr [rax+4], 63
    jne wide_length
    cmp word ptr [rax+6], 92
    jne wide_length
    cmp word ptr [rax+8], 85
    jne stripdrive
    cmp word ptr [rax+10], 78
    jne stripdrive
    cmp word ptr [rax+12], 67
    jne stripdrive
    cmp word ptr [rax+14], 92
    jne stripdrive
    mov word ptr [rax+12], 92
    mov word ptr [rax+14], 92
    add rax, 12
    jmp view
stripdrive:
    add rax, 8
view:
    mov [rsp+80], rax
    jmp wide_length
temp:
    lea rcx, [rip+module_name]
    call qword ptr [r12+48]
    test rax, rax
    jz fallback
    mov rcx, rax
    lea rdx, [rip+temp_name]
    call qword ptr [r12+56]
    test rax, rax
    jnz temp_func
fallback:
    mov rax, [r12+64]
temp_func:
    mov [rsp+128], rax
    mov qword ptr [rsp+96], 260
temp_alloc:
    mov rcx, [rsp+64]
    xor edx, edx
    mov r8, [rsp+96]
    shl r8, 1
    call qword ptr [r12+8]
    test rax, rax
    jz fatal
    mov [rsp+72], rax
    mov [rsp+80], rax
    mov rcx, [rsp+96]
    mov rdx, rax
    call qword ptr [rsp+128]
    cmp eax, [rsp+96]
    jb temp_ready
    inc rax
    cmp rax, 32769
    ja fatal
    mov [rsp+96], rax
    mov rcx, [rsp+64]
    xor edx, edx
    mov r8, [rsp+72]
    call qword ptr [r12+16]
    mov qword ptr [rsp+72], 0
    jmp temp_alloc
temp_ready:
    test eax, eax
    jnz temp_trim_check
    mov rdx, [rsp+80]
    mov word ptr [rdx], 0
    jmp wide_length
temp_trim_check:
    mov rdx, [rsp+80]
    cmp eax, 3
    jne temp_trim
    cmp word ptr [rdx+2], 58
    je wide_length
temp_trim:
    cmp word ptr [rdx+rax*2-2], 92
    jne wide_length
    mov word ptr [rdx+rax*2-2], 0
wide_length:
    mov rdx, [rsp+80]
    xor ecx, ecx
wide_scan:
    cmp word ptr [rdx+rcx*2], 0
    je wide_ready
    inc rcx
    jmp wide_scan
wide_ready:
    mov [rsp+96], rcx
    test rcx, rcx
    jz empty
    mov ecx, 65001
    xor edx, edx
    mov r8, [rsp+80]
    mov r9d, [rsp+96]
    mov qword ptr [rsp+32], 0
    mov qword ptr [rsp+40], 0
    mov qword ptr [rsp+48], 0
    mov qword ptr [rsp+56], 0
    call qword ptr [r12+40]
    test eax, eax
    jz finish
    mov [rsp+104], rax
    jmp allocate
empty:
    mov qword ptr [rsp+104], 0
allocate:
    mov rcx, [rsp+64]
    xor edx, edx
    mov r8, [rsp+104]
    add r8, 8
    call qword ptr [r12+8]
    test rax, rax
    jz fatal
    mov [rsp+88], rax
    mov rdx, [rsp+104]
    mov [rax], rdx
    test rdx, rdx
    jz success
    mov ecx, 65001
    xor edx, edx
    mov r8, [rsp+80]
    mov r9d, [rsp+96]
    add rax, 8
    mov [rsp+32], rax
    mov rax, [rsp+104]
    mov [rsp+40], rax
    mov qword ptr [rsp+48], 0
    mov qword ptr [rsp+56], 0
    call qword ptr [r12+40]
    test eax, eax
    jz conversion_failed
success:
    mov qword ptr [rsp+112], 0
    jmp finish
conversion_failed:
    mov rcx, [rsp+64]
    xor edx, edx
    mov r8, [rsp+88]
    call qword ptr [r12+16]
    mov qword ptr [rsp+88], 0
    jmp finish
pathfailed:
    mov [rsp+112], rdx
    jmp finish
fatal:
    mov qword ptr [rsp+112], -3
finish:
    cmp qword ptr [rsp+72], 0
    je done
    mov rcx, [rsp+64]
    xor edx, edx
    mov r8, [rsp+72]
    call qword ptr [r12+16]
done:
    mov rax, [rsp+88]
    mov rdx, [rsp+112]
    mov rsp, rbx
    pop rbx
    ret
.include "windows-path-amd64.inc"
.balign 2
module_name:
    .short 107,101,114,110,101,108,51,50,46,100,108,108,0
temp_name:
    .asciz "GetTempPath2W"
