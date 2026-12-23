.intel_syntax noprefix
.text
.global worker
.extern string_alloc
# RDI is Unix seconds and RSI is a nonnegative nanosecond fraction.
# Convert days to a proleptic Gregorian date using civil_from_days.
worker:
    push r12
    push r13
    push r14
    push r15
    push rbx
    push rbp
    sub rsp, 96
    mov r13, rsi                 # nanoseconds
    mov rax, rdi
    cqo
    mov ecx, 86400
    idiv rcx
    test rdx, rdx
    jns day_ready
    dec rax
    add rdx, 86400
day_ready:
    mov r15, rax                 # days since epoch
    mov rax, rdx
    xor edx, edx
    mov ecx, 3600
    div rcx
    mov [rsp+48], rax            # hour
    mov rax, rdx
    xor edx, edx
    mov ecx, 60
    div rcx
    mov [rsp+56], rax            # minute
    mov [rsp+64], rdx            # second
    lea r12, [r15+719468]        # days since March 0000
    mov rax, r12
    test rax, rax
    jns era_ready
    sub rax, 146096
era_ready:
    cqo
    mov ecx, 146097
    idiv rcx
    mov r14, rax                 # 400-year era
    imul rax, 146097
    sub r12, rax                 # day of era
    mov rax, r12
    xor edx, edx
    mov ecx, 1460
    div rcx
    mov rbx, r12
    sub rbx, rax
    mov rax, r12
    xor edx, edx
    mov ecx, 36524
    div rcx
    add rbx, rax
    mov rax, r12
    xor edx, edx
    mov ecx, 146096
    div rcx
    sub rbx, rax
    mov rax, rbx
    xor edx, edx
    mov ecx, 365
    div rcx
    mov rbx, rax                 # year of era
    imul rax, 365
    mov rbp, rax
    mov rax, rbx
    shr rax, 2
    add rbp, rax
    mov rax, rbx
    xor edx, edx
    mov ecx, 100
    div rcx
    sub rbp, rax
    neg rbp
    add rbp, r12                 # day of year, starting in March
    imul rax, rbp, 5
    add rax, 2
    xor edx, edx
    mov ecx, 153
    div rcx
    mov r12, rax                 # month of year, starting in March
    imul rax, 153
    add rax, 2
    xor edx, edx
    mov ecx, 5
    div rcx
    sub rbp, rax
    inc rbp
    mov [rsp+40], rbp            # day
    imul r14, 400
    add rbx, r14                 # year
    lea rax, [r12+3]
    cmp r12, 10
    jb month_ready
    sub rax, 12
    inc rbx
month_ready:
    mov [rsp+32], rax            # month
    mov [rsp+24], rbx             # year
    mov rdi, rsp                 # output buffer (at most 30 bytes)
    mov rax, rbx
    mov ecx, 4
    call digits
    mov byte ptr [rdi], '-'
    inc rdi
    mov rax, [rsp+32]
    mov ecx, 2
    call digits
    mov byte ptr [rdi], '-'
    inc rdi
    mov rax, [rsp+40]
    mov ecx, 2
    call digits
    mov byte ptr [rdi], 'T'
    inc rdi
    mov rax, [rsp+48]
    mov ecx, 2
    call digits
    mov byte ptr [rdi], ':'
    inc rdi
    mov rax, [rsp+56]
    mov ecx, 2
    call digits
    mov byte ptr [rdi], ':'
    inc rdi
    mov rax, [rsp+64]
    mov ecx, 2
    call digits
    test r13, r13
    jz suffix
    mov byte ptr [rdi], '.'
    inc rdi
    mov rax, r13
    mov ecx, 9
    call digits
trim_fraction:
    cmp byte ptr [rdi-1], '0'
    jne suffix
    dec rdi
    jmp trim_fraction
suffix:
    mov byte ptr [rdi], 'Z'
    inc rdi
    mov rsi, rdi
    sub rsi, rsp
    mov rdi, rsp
    call string_alloc
    add rsp, 96
    pop rbp
    pop rbx
    pop r15
    pop r14
    pop r13
    pop r12
    ret
# Write ECX decimal digits of RAX at RDI, advancing RDI.
digits:
    mov r8, rdi
    add rdi, rcx
    mov r9, rdi
    mov r10d, 10
digit_loop:
    xor edx, edx
    div r10
    add dl, '0'
    dec r9
    mov [r9], dl
    cmp r9, r8
    jne digit_loop
    ret
