.intel_syntax noprefix
.text
.global worker
# RAX is the base and RCX is the exponent, both finite binary64.
# Integer powers use successive squaring with a separate binary exponent.
worker:
    movq xmm0, rax
    movq xmm1, rcx
    pxor xmm2, xmm2
    ucomisd xmm1, xmm2
    je one
    mov rdx, 0x3ff0000000000000
    cmp rcx, rdx
    je done
    mov r8, rax
    btr r8, 63                  # absolute base bits
    mov r9, rcx
    btr r9, 63                  # absolute exponent bits
    xor r11d, r11d              # result sign
    mov rdx, 0x43e0000000000000 # 2^63
    cmp r9, rdx
    jae huge_exponent
    movq xmm5, r9
    cvttsd2si r9, xmm5         # integer part of abs(exponent)
    cvtsi2sd xmm2, r9
    subsd xmm5, xmm2           # fractional part
    pxor xmm2, xmm2
    ucomisd xmm5, xmm2
    jne fractional
    test r9b, 1
    jz base_check
    bt rax, 63
    setc r11b
    jmp base_check
fractional:
    bt rax, 63
    jnc base_check
    test r8, r8
    jnz invalid
base_check:
    test r8, r8
    jz zero_base
    mov rdx, 0x3ff0000000000000
    cmp r8, rdx
    je signed_one
    mov rdx, 0x4000000000000000 # 2
    cmp rcx, rdx
    je square
    mov rdx, 0xbff0000000000000 # -1
    cmp rcx, rdx
    je reciprocal
    mov rdx, 0x3fe0000000000000 # 0.5
    cmp rcx, rdx
    je square_root
    mov rdx, 0xbfe0000000000000 # -0.5
    cmp rcx, rdx
    je inverse_square_root
    # Calculate the fractional power first. Keep the remaining integer
    # multiplication in binary64, as in the interpreter.
    pxor xmm2, xmm2
    ucomisd xmm5, xmm2
    je integer_start
    ucomisd xmm5, [rip+half]
    jbe fraction_start
    subsd xmm5, [rip+one_value]
    inc r9
fraction_start:
    sub rsp, 16
    mov [rsp], r8
    movsd [rsp+8], xmm5
    fld qword ptr [rsp+8]
    fld qword ptr [rsp]
    fyl2x
    fld st(0)
    frndint
    fxch st(1)
    fsub st(0), st(1)
    f2xm1
    fld1
    faddp st(1), st(0)
    fscale
    fstp st(1)
    fstp qword ptr [rsp]
    movsd xmm3, [rsp]
    add rsp, 16
    jmp normalize
integer_start:
    movsd xmm3, [rip+one_value] # accumulated mantissa
normalize:
    movq xmm4, r8
    mov rax, r8
    shr rax, 52
    test eax, eax
    jnz normal_exponent
    mulsd xmm4, [rip+two52]
    movq r8, xmm4
    mov rax, r8
    shr rax, 52
    sub eax, 52
normal_exponent:
    sub eax, 1022
    mov r10d, eax             # exponent of base mantissa
    mov rax, 0x000fffffffffffff
    and r8, rax
    mov rax, 0x3fe0000000000000
    or r8, rax
    movq xmm4, r8             # base mantissa in [0.5, 1)
    xor edx, edx               # accumulated exponent
power_loop:
    test r9, r9
    jz scale_result
    cmp r10d, -4096
    jl limit_exponent
    cmp r10d, 4096
    jg limit_exponent
    test r9b, 1
    jz square_base
    mulsd xmm3, xmm4
    add edx, r10d
square_base:
    mulsd xmm4, xmm4
    add r10d, r10d
    ucomisd xmm4, [rip+half]
    jae next_bit
    addsd xmm4, xmm4
    dec r10d
next_bit:
    shr r9, 1
    jmp power_loop
limit_exponent:
    add edx, r10d
scale_result:
    bt rcx, 63
    jnc scale_positive
    movsd xmm0, [rip+one_value]
    divsd xmm0, xmm3
    movapd xmm3, xmm0
    neg edx
scale_positive:
    movsxd rdx, edx
    sub rsp, 16
    mov [rsp], rdx
    movsd [rsp+8], xmm3
    fild qword ptr [rsp]
    fld qword ptr [rsp+8]
    fscale
    fstp st(1)
    fstp qword ptr [rsp]
    mov rax, [rsp]
    add rsp, 16
    test r11d, r11d
    jz done
    btc rax, 63
done:
    ret
square:
    mulsd xmm0, xmm0
    movq rax, xmm0
    ret
reciprocal:
    movsd xmm2, [rip+one_value]
    divsd xmm2, xmm0
    movq rax, xmm2
    ret
square_root:
    sqrtsd xmm0, xmm0
    movq rax, xmm0
    ret
inverse_square_root:
    sqrtsd xmm0, xmm0
    movsd xmm2, [rip+one_value]
    divsd xmm2, xmm0
    movq rax, xmm2
    ret
zero_base:
    bt rcx, 63
    jc invalid
    xor eax, eax
    test r11d, r11d
    jz done
    bts rax, 63
    ret
signed_one:
    mov rax, rdx
    test r11d, r11d
    jz done
    bts rax, 63
    ret
huge_exponent:
    test r8, r8
    jz zero_base
    mov rdx, 0x3ff0000000000000
    cmp r8, rdx
    je one
    setb r10b                  # abs(base) < 1
    bt rcx, 63
    setnc r11b                 # exponent > 0
    cmp r10b, r11b
    je positive_zero
    mov rax, 0x7ff0000000000000
    ret
positive_zero:
    xor eax, eax
    ret
one:
    mov rax, 0x3ff0000000000000
    ret
invalid:
    mov rax, 0x7ff8000000000000
    ret
.balign 8
half: .double 0.5
one_value: .double 1.0
two52: .double 4503599627370496.0
.incbin "NOTICE-float-pow.txt"
