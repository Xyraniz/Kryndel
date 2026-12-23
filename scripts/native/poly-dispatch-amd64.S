.intel_syntax noprefix
.text
.global worker
.extern heap_alloc
.extern resolve_handler
# RDI=slot, RSI=handler/input, RDX=priority/before, RCX=operation.
# The entry frame's shared R15 points at the output counter.
worker:
    push r12
    push r13
    push r14
    push rbx
    push rbp
    sub rsp, 32
    mov r12, rdi
    mov r13, rsi
    mov r14, rdx
    cmp ecx, 2
    je lookup
    cmp ecx, 1
    je reorder
    mov rdi, r13
    call resolve_handler
    test rax, rax
    jz invalid_handler
    mov [rsp+16], rax           # code address
    mov qword ptr [rsp], 0      # first matching slot link
    mov qword ptr [rsp+8], 0    # link after last equal/higher priority
    lea rbx, [r15-120]
register_scan:
    mov rbp, [rbx]
    test rbp, rbp
    jz register_insert
    mov rdi, r12
    mov rsi, [rbp+8]
    call equal
    test eax, eax
    jz register_next
    cmp qword ptr [rsp], 0
    jne first_recorded
    mov [rsp], rbx
first_recorded:
    mov rdi, r13
    mov rsi, [rbp+16]
    call equal
    test eax, eax
    jnz duplicate
    cmp [rbp+32], r14
    jl register_next
    mov [rsp+8], rbp
register_next:
    mov rbx, rbp               # next is the first field
    jmp register_scan
register_insert:
    mov rax, [rsp+8]
    test rax, rax
    jnz use_link
    mov rax, [rsp]
    test rax, rax
    jnz use_link
    mov rax, rbx
use_link:
    mov rbx, rax
    mov eax, 40
    call heap_alloc
    mov rcx, [rbx]
    mov [rax], rcx
    mov [rax+8], r12
    mov [rax+16], r13
    mov rcx, [rsp+16]
    mov [rax+24], rcx
    mov [rax+32], r14
    mov [rbx], rax
    xor eax, eax
    jmp done
invalid_handler:
    mov eax, 1
    jmp done
duplicate:
    mov eax, 2
    jmp done
reorder:
    mov qword ptr [rsp], 0      # link to moved node
    mov qword ptr [rsp+8], 0    # target node
    lea rbx, [r15-120]
reorder_scan:
    mov rbp, [rbx]
    test rbp, rbp
    jz reorder_found
    mov rdi, r12
    mov rsi, [rbp+8]
    call equal
    test eax, eax
    jz reorder_next
    mov rdi, r13
    mov rsi, [rbp+16]
    call equal
    test eax, eax
    jz check_before
    mov [rsp], rbx
check_before:
    mov rdi, r14
    mov rsi, [rbp+16]
    call equal
    test eax, eax
    jz reorder_next
    mov [rsp+8], rbp
reorder_next:
    mov rbx, rbp
    jmp reorder_scan
reorder_found:
    mov rbx, [rsp]
    mov r14, [rsp+8]
    test rbx, rbx
    jz reorder_failed
    test r14, r14
    jz reorder_failed
    mov rbp, [rbx]
    cmp rbp, r14
    je reorder_failed
    mov rax, [rbp]
    mov [rbx], rax             # unlink moved node
    lea rbx, [r15-120]
find_target:
    mov rax, [rbx]
    cmp rax, r14
    je insert_before
    mov rbx, rax
    jmp find_target
insert_before:
    mov [rbp], r14
    mov [rbx], rbp
    xor eax, eax
    jmp done
reorder_failed:
    mov eax, 1
    jmp done
lookup:
    mov rbx, [r15-120]
lookup_scan:
    test rbx, rbx
    jz missing
    mov rdi, r12
    mov rsi, [rbx+8]
    call equal
    test eax, eax
    jnz found
    mov rbx, [rbx]
    jmp lookup_scan
found:
    mov rax, [rbx+24]
    jmp done
missing:
    xor eax, eax
done:
    add rsp, 32
    pop rbp
    pop rbx
    pop r14
    pop r13
    pop r12
    ret
equal:
    mov rcx, [rdi]
    cmp rcx, [rsi]
    jne unequal
    test rcx, rcx
    jz equal_empty
    add rdi, 8
    add rsi, 8
    repe cmpsb
    sete al
    movzx eax, al
    ret
equal_empty:
    mov eax, 1
    ret
unequal:
    xor eax, eax
    ret
