.intel_syntax noprefix
.text
.global worker
# RAX is a finite binary64 input. EDX selects sin, cos or tan (0, 1, 2).
# Reduction and polynomials follow Go math/sin, math/tan and trig_reduce.
worker:
    mov r10d, edx
    mov r11, rax
    shr r11, 63
    btr rax, 63
    movq xmm0, rax
    ucomisd xmm0, [rip+threshold]
    jae large_reduce
    movapd xmm1, xmm0
    mulsd xmm1, [rip+four_over_pi]
    cvttsd2si r8, xmm1
    test r8b, 1
    jz small_even
    inc r8
small_even:
    cvtsi2sd xmm1, r8
    and r8d, 7
    movapd xmm2, xmm1
    mulsd xmm2, [rip+pi4a]
    subsd xmm0, xmm2
    movapd xmm2, xmm1
    mulsd xmm2, [rip+pi4b]
    subsd xmm0, xmm2
    mulsd xmm1, [rip+pi4c]
    subsd xmm0, xmm1
    jmp reduced
large_reduce:
    # Multiply the 53-bit mantissa by the relevant digits of 4/pi.
    mov r9, rax
    mov rcx, rax
    shr rcx, 52
    sub ecx, 1014              # exponent - 1023 - 52 + 61
    mov r8, rcx
    shr r8, 6
    and ecx, 63
    lea rdx, [rip+four_over_pi_digits]
    lea r8, [rdx+r8*8]
    mov rax, [r8]
    mov rdx, [r8+8]
    shld rax, rdx, cl
    movq xmm3, rax             # z0
    mov rax, [r8+8]
    mov rdx, [r8+16]
    shld rax, rdx, cl
    movq xmm4, rax             # z1
    mov rax, [r8+16]
    mov rdx, [r8+24]
    shld rax, rdx, cl          # z2
    movq xmm5, rax
    movq r9, xmm0
    mov rax, 0x000fffffffffffff
    and r9, rax
    bts r9, 52
    movq rax, xmm5
    mul r9
    movq xmm2, rdx             # high half of z2 * mantissa
    movq rax, xmm4
    mul r9
    movq rcx, xmm2
    add rax, rcx
    setc r8b
    movzx r8d, r8b
    movq xmm2, rax             # low product digit
    movq xmm5, rdx             # high half of z1 * mantissa
    movq rax, xmm3
    mul r9
    movq rcx, xmm5
    add rax, rcx
    add rax, r8                # high product digit
    mov r8, rax
    shr r8, 61                 # octant
    movq rdx, xmm2
    shld rax, rdx, 3           # fractional bits
    mov rcx, rdx
    shr rcx, 61
    # The low three bits above come from the high bits of the low digit.
    and rax, -8
    or rax, rcx
    test rax, rax
    jz fraction_zero
    bsr rcx, rax
    xor ecx, 63                # leading zero count
    inc ecx
    cmp ecx, 64
    je fraction_shift_64
    shld rax, rdx, cl
    jmp fraction_shifted
fraction_shift_64:
    mov rax, rdx
    jmp fraction_shifted
fraction_zero:
    xor eax, eax
    mov ecx, 65
fraction_shifted:
    shr rax, 12
    mov edx, 1023
    sub edx, ecx
    shl rdx, 52
    or rax, rdx
    movq xmm0, rax
    test r8b, 1
    jz fraction_even
    inc r8
    and r8d, 7
    subsd xmm0, [rip+one]
fraction_even:
    mulsd xmm0, [rip+pi_over_four]
reduced:
    cmp r10d, 2
    je tangent
    cmp r10d, 1
    jne sine_sign
    xor r11d, r11d             # cosine is even
sine_sign:
    cmp r8d, 3
    jbe quadrant
    sub r8d, 4
    xor r11d, 1
quadrant:
    cmp r10d, 1
    jne select_polynomial
    cmp r8d, 1
    jbe select_polynomial
    xor r11d, 1
select_polynomial:
    movapd xmm1, xmm0
    mulsd xmm1, xmm1           # zz
    test r10d, r10d
    jz select_sine_mode
    cmp r8d, 1
    je sine_polynomial
    cmp r8d, 2
    je sine_polynomial
    jmp cosine_polynomial
select_sine_mode:
    cmp r8d, 1
    je cosine_polynomial
    cmp r8d, 2
    je cosine_polynomial
    jmp sine_polynomial
sine_polynomial:
    movsd xmm2, [rip+sin0]
    mulsd xmm2, xmm1
    addsd xmm2, [rip+sin1]
    mulsd xmm2, xmm1
    addsd xmm2, [rip+sin2]
    mulsd xmm2, xmm1
    addsd xmm2, [rip+sin3]
    mulsd xmm2, xmm1
    addsd xmm2, [rip+sin4]
    mulsd xmm2, xmm1
    addsd xmm2, [rip+sin5]
    mulsd xmm1, xmm0
    mulsd xmm1, xmm2
    addsd xmm0, xmm1
    jmp apply_sign
cosine_polynomial:
    movsd xmm2, [rip+cos0]
    mulsd xmm2, xmm1
    addsd xmm2, [rip+cos1]
    mulsd xmm2, xmm1
    addsd xmm2, [rip+cos2]
    mulsd xmm2, xmm1
    addsd xmm2, [rip+cos3]
    mulsd xmm2, xmm1
    addsd xmm2, [rip+cos4]
    mulsd xmm2, xmm1
    addsd xmm2, [rip+cos5]
    movapd xmm3, xmm1
    mulsd xmm3, xmm1
    mulsd xmm3, xmm2
    mulsd xmm1, [rip+half]
    movsd xmm0, [rip+one]
    subsd xmm0, xmm1
    addsd xmm0, xmm3
    jmp apply_sign
tangent:
    movapd xmm1, xmm0
    mulsd xmm1, xmm1
    ucomisd xmm1, [rip+tan_small]
    jbe tangent_reciprocal
    movsd xmm2, [rip+tanp0]
    mulsd xmm2, xmm1
    addsd xmm2, [rip+tanp1]
    mulsd xmm2, xmm1
    addsd xmm2, [rip+tanp2]
    movapd xmm3, xmm1
    addsd xmm3, [rip+tanq1]
    mulsd xmm3, xmm1
    addsd xmm3, [rip+tanq2]
    mulsd xmm3, xmm1
    addsd xmm3, [rip+tanq3]
    mulsd xmm3, xmm1
    addsd xmm3, [rip+tanq4]
    mulsd xmm2, xmm1
    divsd xmm2, xmm3
    mulsd xmm2, xmm0
    addsd xmm0, xmm2
tangent_reciprocal:
    test r8b, 2
    jz apply_sign
    movsd xmm1, [rip+negative_one]
    divsd xmm1, xmm0
    movapd xmm0, xmm1
apply_sign:
    movq rax, xmm0
    test r11d, r11d
    jz finished
    btc rax, 63
finished:
    ret
.balign 8
threshold: .double 536870912.0
four_over_pi: .double 1.27323954473516268615
pi4a: .double 7.85398125648498535156e-1
pi4b: .double 3.77489470793079817668e-8
pi4c: .double 2.69515142907905952645e-15
pi_over_four: .double 0.78539816339744830962
one: .double 1.0
negative_one: .double -1.0
half: .double 0.5
sin0: .double 1.58962301576546568060e-10
sin1: .double -2.50507477628578072866e-8
sin2: .double 2.75573136213857245213e-6
sin3: .double -1.98412698295895385996e-4
sin4: .double 8.33333333332211858878e-3
sin5: .double -1.66666666666666307295e-1
cos0: .double -1.13585365213876817300e-11
cos1: .double 2.08757008419747316778e-9
cos2: .double -2.75573141792967388112e-7
cos3: .double 2.48015872888517045348e-5
cos4: .double -1.38888888888730564116e-3
cos5: .double 4.16666666666665929218e-2
tan_small: .double 1e-14
tanp0: .double -1.30936939181383777646e4
tanp1: .double 1.15351664838587416140e6
tanp2: .double -1.79565251976484877988e7
tanq1: .double 1.36812963470692954678e4
tanq2: .double -1.32089234440210967447e6
tanq3: .double 2.50083801823357915839e7
tanq4: .double -5.38695755929454629881e7
four_over_pi_digits:
    .quad 0x0000000000000001, 0x45f306dc9c882a53, 0xf84eafa3ea69bb81
    .quad 0xb6c52b3278872083, 0xfca2c757bd778ac3, 0x6e48dc74849ba5c0
    .quad 0x0c925dd413a32439, 0xfc3bd63962534e7d, 0xd1046bea5d768909
    .quad 0xd338e04d68befc82, 0x7323ac7306a673e9, 0x3908bf177bf25076
    .quad 0x3ff12fffbc0b301f, 0xde5e2316b414da3e, 0xda6cfd9e4f96136e
    .quad 0x9e8c7ecd3cbfd45a, 0xea4f758fd7cbe2f6, 0x7a0e73ef14a525d4
    .quad 0xd7f6bf623f1aba10, 0xac06608df8f6d757
.incbin "NOTICE-float-trig.txt"
