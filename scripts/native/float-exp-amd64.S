.intel_syntax noprefix
.text
.global worker
# RAX contains a finite binary64 input. Return exp(input) in RAX.
# The reduction and polynomial follow Go's math/exp (Sun fdlibm).
worker:
    movq xmm0, rax
    ucomisd xmm0, [rip+overflow_limit]
    ja overflow
    ucomisd xmm0, [rip+underflow_limit]
    jb underflow
    movapd xmm1, xmm0
    mulsd xmm1, [rip+log2e]
    bt rax, 63
    jc negative
    addsd xmm1, [rip+half]
    jmp integer
negative:
    subsd xmm1, [rip+half]
integer:
    cvttsd2si ecx, xmm1
    cvtsi2sd xmm1, ecx
    movapd xmm2, xmm1
    mulsd xmm2, [rip+ln2hi]
    subsd xmm0, xmm2            # hi
    mulsd xmm1, [rip+ln2lo]     # lo
    movapd xmm2, xmm0
    subsd xmm2, xmm1            # r = hi - lo
    movapd xmm3, xmm2
    mulsd xmm3, xmm3            # t
    movsd xmm4, [rip+p5]
    mulsd xmm4, xmm3
    addsd xmm4, [rip+p4]
    mulsd xmm4, xmm3
    addsd xmm4, [rip+p3]
    mulsd xmm4, xmm3
    addsd xmm4, [rip+p2]
    mulsd xmm4, xmm3
    addsd xmm4, [rip+p1]
    mulsd xmm4, xmm3
    movapd xmm5, xmm2
    subsd xmm5, xmm4            # c = r - t*P(t)
    mulsd xmm2, xmm5
    movsd xmm3, [rip+two]
    subsd xmm3, xmm5
    divsd xmm2, xmm3            # r*c / (2-c)
    subsd xmm1, xmm2
    subsd xmm1, xmm0
    movsd xmm0, [rip+one]
    subsd xmm0, xmm1            # y
    cmp ecx, -1022
    jl scale_small
    cmp ecx, 1023
    jg scale_large
    lea edx, [rcx+1023]
    shl rdx, 52
    movq xmm1, rdx
    mulsd xmm0, xmm1
    jmp result
scale_small:
    lea edx, [rcx+2045]         # 2^(k+1022), then 2^-1022
    shl rdx, 52
    movq xmm1, rdx
    mulsd xmm0, xmm1
    mulsd xmm0, [rip+min_normal]
    jmp result
scale_large:
    mulsd xmm0, [rip+two]
    mov rdx, 0x7fe0000000000000
    movq xmm1, rdx
    mulsd xmm0, xmm1
result:
    movq rax, xmm0
    ret
overflow:
    mov rax, 0x7ff0000000000000
    ret
underflow:
    xor eax, eax
    ret
.balign 8
overflow_limit:  .double 7.09782712893383973096e+02
underflow_limit: .double -7.45133219101941108420e+02
log2e: .double 1.44269504088896338700e+00
ln2hi: .double 6.93147180369123816490e-01
ln2lo: .double 1.90821492927058770002e-10
half: .double 0.5
one: .double 1.0
two: .double 2.0
min_normal: .quad 0x0010000000000000
p1: .double 1.66666666666666657415e-01
p2: .double -2.77777777770155933842e-03
p3: .double 6.61375632143793436117e-05
p4: .double -1.65339022054652515390e-06
p5: .double 4.13813679705723846039e-08
.incbin "NOTICE-float-exp.txt"
