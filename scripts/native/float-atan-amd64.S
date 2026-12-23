.intel_syntax noprefix
.text
.global worker
# RAX is the argument for atan, or y for atan2. RCX is x for atan2.
# EDX selects atan (0) or atan2 (1). Inputs are finite binary64.
# The rational approximation follows Go's math/atan (Cephes).
worker:
    test edx, edx
    jz atan_entry
    mov r9, rax                 # preserve y for signed zero
    mov r10, rcx                # preserve x for the quadrant
    mov r8, rax
    shl r8, 1
    jz y_zero
    mov r8, rcx
    shl r8, 1
    jz x_zero
    movq xmm0, rax
    movq xmm1, rcx
    divsd xmm0, xmm1
    movq rax, xmm0
    call atan_entry
    bt r10, 63
    jnc done
    movq xmm0, rax
    pxor xmm1, xmm1
    ucomisd xmm0, xmm1
    ja subtract_pi
    addsd xmm0, [rip+pi]
    jmp return_xmm
subtract_pi:
    subsd xmm0, [rip+pi]
return_xmm:
    movq rax, xmm0
done:
    ret
y_zero:
    bt r10, 63
    jnc done
    mov rax, [rip+pi_bits]
    bt r9, 63
    jnc done
    btc rax, 63
    ret
x_zero:
    mov rax, [rip+half_pi_bits]
    bt r9, 63
    jnc done
    btc rax, 63
    ret
atan_entry:
    mov r11, rax
    btr rax, 63
    test rax, rax
    jz restore_sign
    movq xmm0, rax
    ucomisd xmm0, [rip+tan_limit]
    ja large
    ucomisd xmm0, [rip+small_limit]
    jbe approximate
    subsd xmm0, [rip+one]
    movq xmm1, rax
    addsd xmm1, [rip+one]
    divsd xmm0, xmm1
    mov r8d, 1
    jmp polynomial
large:
    movsd xmm1, [rip+one]
    divsd xmm1, xmm0
    movapd xmm0, xmm1
    mov r8d, 2
    jmp polynomial
approximate:
    xor r8d, r8d
polynomial:
    movapd xmm4, xmm0          # reduced x
    movapd xmm1, xmm0
    mulsd xmm1, xmm1            # z = x*x
    movsd xmm2, [rip+p0]
    mulsd xmm2, xmm1
    addsd xmm2, [rip+p1]
    mulsd xmm2, xmm1
    addsd xmm2, [rip+p2]
    mulsd xmm2, xmm1
    addsd xmm2, [rip+p3]
    mulsd xmm2, xmm1
    addsd xmm2, [rip+p4]
    mulsd xmm2, xmm1
    movapd xmm3, xmm1
    addsd xmm3, [rip+q0]
    mulsd xmm3, xmm1
    addsd xmm3, [rip+q1]
    mulsd xmm3, xmm1
    addsd xmm3, [rip+q2]
    mulsd xmm3, xmm1
    addsd xmm3, [rip+q3]
    mulsd xmm3, xmm1
    addsd xmm3, [rip+q4]
    divsd xmm2, xmm3
    mulsd xmm2, xmm4
    addsd xmm2, xmm4
    movapd xmm0, xmm2
    cmp r8d, 1
    je middle_result
    cmp r8d, 2
    je large_result
    jmp signed_result
middle_result:
    addsd xmm0, [rip+quarter_pi]
    addsd xmm0, [rip+half_more]
    jmp signed_result
large_result:
    movsd xmm1, [rip+half_pi]
    subsd xmm1, xmm0
    addsd xmm1, [rip+more]
    movapd xmm0, xmm1
signed_result:
    movq rax, xmm0
restore_sign:
    bt r11, 63
    jnc atan_done
    btc rax, 63
atan_done:
    ret
.balign 8
pi_bits:     .quad 0x400921fb54442d18
half_pi_bits: .quad 0x3ff921fb54442d18
pi:          .quad 0x400921fb54442d18
half_pi:     .quad 0x3ff921fb54442d18
quarter_pi:  .quad 0x3fe921fb54442d18
one:         .double 1.0
small_limit: .double 0.66
tan_limit:   .double 2.41421356237309504880
more:        .double 6.123233995736765886130e-17
half_more:   .double 3.061616997868382943065e-17
p0: .double -8.750608600031904122785e-01
p1: .double -1.615753718733365076637e+01
p2: .double -7.500855792314704667340e+01
p3: .double -1.228866684490136173410e+02
p4: .double -6.485021904942025371773e+01
q0: .double 2.485846490142306297962e+01
q1: .double 1.650270098316988542046e+02
q2: .double 4.328810604912902668951e+02
q3: .double 4.853903996359136964868e+02
q4: .double 1.945506571482613964425e+02
.incbin "NOTICE-float-atan.txt"
