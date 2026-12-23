.intel_syntax noprefix
.text
.global worker
# Positive, finite binary64 in rax. edx selects log, log10, or log2.
# The polynomial and constants follow Go's math/log implementation.
# Copyright 2009 The Go Authors. All rights reserved.
# Portions derived from the following code.
# Copyright (C) 1993 by Sun Microsystems, Inc. All rights reserved.
# Developed at SunPro, a Sun Microsystems, Inc. business.
# Permission to use, copy, modify, and distribute this software is
# freely granted, provided that this notice is preserved.
worker:
    mov rcx, rax
    shr rcx, 52
    and ecx, 0x7ff
    test ecx, ecx
    jnz normalized
    movq xmm2, rax
    mulsd xmm2, [rip+two52]
    movq rax, xmm2
    mov rcx, rax
    shr rcx, 52
    and ecx, 0x7ff
    sub ecx, 52
normalized:
    sub ecx, 1022
    mov r8d, ecx
    mov r9, 0x000fffffffffffff
    and rax, r9
    mov r9, 0x3fe0000000000000
    or rax, r9
    movq xmm2, rax
    cmp edx, 2
    jne reduce
    cmp rax, r9
    jne log2_fraction
    lea ecx, [r8-1]
    cvtsi2sd xmm0, ecx
    movq rax, xmm0
    ret
log2_fraction:
    xor ecx, ecx
reduce:
    ucomisd xmm2, [rip+sqrt_half]
    jae reduced
    addsd xmm2, xmm2
    dec ecx
reduced:
    cvtsi2sd xmm1, ecx
    subsd xmm2, [rip+one]       # f
    movapd xmm3, xmm2
    movapd xmm0, xmm2
    addsd xmm0, [rip+two]
    divsd xmm3, xmm0           # s
    movapd xmm4, xmm3
    mulsd xmm4, xmm4           # s2
    movapd xmm5, xmm4
    mulsd xmm5, xmm5           # s4
    movsd xmm0, [rip+l7]
    mulsd xmm0, xmm5
    addsd xmm0, [rip+l5]
    mulsd xmm0, xmm5
    addsd xmm0, [rip+l3]
    mulsd xmm0, xmm5
    addsd xmm0, [rip+l1]
    mulsd xmm4, xmm0           # t1
    movsd xmm0, [rip+l6]
    mulsd xmm0, xmm5
    addsd xmm0, [rip+l4]
    mulsd xmm0, xmm5
    addsd xmm0, [rip+l2]
    mulsd xmm5, xmm0           # t2
    addsd xmm4, xmm5           # R
    movsd xmm0, [rip+half]
    mulsd xmm0, xmm2
    mulsd xmm0, xmm2           # hfsq
    addsd xmm4, xmm0
    mulsd xmm3, xmm4
    movapd xmm4, xmm1
    mulsd xmm4, [rip+ln2lo]
    addsd xmm3, xmm4
    subsd xmm0, xmm3
    subsd xmm0, xmm2
    mulsd xmm1, [rip+ln2hi]
    subsd xmm1, xmm0
    cmp edx, 1
    jne check_log2
    mulsd xmm1, [rip+log10e]
    jmp result
check_log2:
    cmp edx, 2
    jne result
    mulsd xmm1, [rip+log2e]
    cvtsi2sd xmm0, r8d
    addsd xmm1, xmm0
result:
    movq rax, xmm1
    ret
.balign 8
two52:     .quad 0x4330000000000000
sqrt_half: .quad 0x3fe6a09e667f3bcd
one:       .quad 0x3ff0000000000000
two:       .quad 0x4000000000000000
half:      .quad 0x3fe0000000000000
ln2hi:     .quad 0x3fe62e42fee00000
ln2lo:     .quad 0x3dea39ef35793c76
l1:        .quad 0x3fe5555555555593
l2:        .quad 0x3fd999999997fa04
l3:        .quad 0x3fd2492494229359
l4:        .quad 0x3fcc71c51d8e78af
l5:        .quad 0x3fc7466496cb03de
l6:        .quad 0x3fc39a09d078c69f
l7:        .quad 0x3fc2f112df3e5244
log10e:    .quad 0x3fdbcb7b1526e50e
log2e:     .quad 0x3ff71547652b82fe
# Keep the attribution with binaries that include this worker.
.incbin "NOTICE-float-log.txt"
