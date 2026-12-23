.intel_syntax noprefix
.text
.global worker
.extern sha_into
.extern heap_alloc
# Inputs are password and salt objects in RDI/RSI, iterations in RDX,
# and output length in RCX. Return an object pointer, 0 for iterations,
# or 1 for length. SHA writes into caller-provided 40-byte objects.
worker:
    push r12
    push r13
    push r14
    push r15
    push rbx
    push rbp
    sub rsp, 256
    mov r12, rdi
    mov r13, rsi
    mov r14, rdx
    mov r15, rcx
    cmp r14, 1
    jl invalid_iterations
    cmp r15, 1
    jl invalid_length
    cmp r15, 1048576
    jg invalid_length
    # Hash long passwords once, then build the two HMAC pads.
    cmp qword ptr [r12], 64
    jbe key_ready
    mov rdi, r12
    xor esi, esi
    lea rdx, [rsp+128]
    call sha_into
    mov r12, rax
key_ready:
    xor ecx, ecx
pad_loop:
    xor eax, eax
    cmp rcx, [r12]
    jae pad_byte
    mov al, [r12+rcx+8]
pad_byte:
    mov edx, eax
    xor al, 0x36
    xor dl, 0x5c
    mov [rsp+rcx], al
    mov [rsp+rcx+64], dl
    inc ecx
    cmp ecx, 64
    jne pad_loop
    # Allocate the reusable salt || block-index object.
    mov rax, [r13]
    add rax, 12
    jc allocation_failure
    call heap_alloc
    mov [rsp+208], rax
    mov rcx, [r13]
    lea rdx, [rcx+4]
    mov [rax], rdx
    lea rdi, [rax+8]
    lea rsi, [r13+8]
    rep movsb
    # Allocate the output object once.
    lea rax, [r15+8]
    call heap_alloc
    mov rbx, rax
    mov [rbx], r15
    xor ebp, ebp                # output offset
    mov r13d, 1                 # block index
block_loop:
    mov rax, [rsp+208]
    mov rcx, [rax]
    mov edx, r13d
    bswap edx
    mov [rax+rcx+4], edx
    mov rdi, rax
    call hmac
    # Copy U1 into the output, truncating the final block.
    mov rcx, r15
    sub rcx, rbp
    cmp rcx, 32
    jbe count_ready
    mov ecx, 32
count_ready:
    mov [rsp+224], rcx
    lea rdi, [rbx+rbp+8]
    lea rsi, [rsp+176]
    rep movsb
    mov qword ptr [rsp+216], 1
round_loop:
    mov rax, [rsp+216]
    cmp rax, r14
    jae block_done
    lea rdi, [rsp+168]
    call hmac
    xor ecx, ecx
    mov rdx, [rsp+224]
xor_loop:
    xor al, al                  # RAX is no longer needed
    mov al, [rsp+rcx+176]
    xor [rbx+rbp+8], al         # indexed output address advanced below
    inc rbp
    inc rcx
    cmp rcx, rdx
    jne xor_loop
    sub rbp, rdx
    inc qword ptr [rsp+216]
    jmp round_loop
block_done:
    add rbp, [rsp+224]
    cmp rbp, r15
    jae success
    inc r13d
    jmp block_loop
success:
    mov rax, rbx
    jmp cleanup
invalid_iterations:
    xor eax, eax
    jmp cleanup
invalid_length:
    mov eax, 1
    jmp cleanup
allocation_failure:
    mov eax, 1
cleanup:
    add rsp, 256
    pop rbp
    pop rbx
    pop r15
    pop r14
    pop r13
    pop r12
    ret
# RDI is the message. The call's return address shifts stack offsets by 8.
hmac:
    lea rsi, [rsp+8]
    lea rdx, [rsp+136]
    call sha_into
    mov rdi, rax
    lea rsi, [rsp+72]
    lea rdx, [rsp+176]
    call sha_into
    ret
