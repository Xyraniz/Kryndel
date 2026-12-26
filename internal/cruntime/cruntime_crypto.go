package cruntime

// AES-256-GCM implementation retained by the C AOT transition backend.
const cRuntimeCrypto = `
/* ---- AES-256-GCM ------------------------------------------------------- */
static const unsigned char k_aes_sbox[256] = {
0x63,0x7c,0x77,0x7b,0xf2,0x6b,0x6f,0xc5,0x30,0x01,0x67,0x2b,0xfe,0xd7,0xab,0x76,
0xca,0x82,0xc9,0x7d,0xfa,0x59,0x47,0xf0,0xad,0xd4,0xa2,0xaf,0x9c,0xa4,0x72,0xc0,
0xb7,0xfd,0x93,0x26,0x36,0x3f,0xf7,0xcc,0x34,0xa5,0xe5,0xf1,0x71,0xd8,0x31,0x15,
0x04,0xc7,0x23,0xc3,0x18,0x96,0x05,0x9a,0x07,0x12,0x80,0xe2,0xeb,0x27,0xb2,0x75,
0x09,0x83,0x2c,0x1a,0x1b,0x6e,0x5a,0xa0,0x52,0x3b,0xd6,0xb3,0x29,0xe3,0x2f,0x84,
0x53,0xd1,0x00,0xed,0x20,0xfc,0xb1,0x5b,0x6a,0xcb,0xbe,0x39,0x4a,0x4c,0x58,0xcf,
0xd0,0xef,0xaa,0xfb,0x43,0x4d,0x33,0x85,0x45,0xf9,0x02,0x7f,0x50,0x3c,0x9f,0xa8,
0x51,0xa3,0x40,0x8f,0x92,0x9d,0x38,0xf5,0xbc,0xb6,0xda,0x21,0x10,0xff,0xf3,0xd2,
0xcd,0x0c,0x13,0xec,0x5f,0x97,0x44,0x17,0xc4,0xa7,0x7e,0x3d,0x64,0x5d,0x19,0x73,
0x60,0x81,0x4f,0xdc,0x22,0x2a,0x90,0x88,0x46,0xee,0xb8,0x14,0xde,0x5e,0x0b,0xdb,
0xe0,0x32,0x3a,0x0a,0x49,0x06,0x24,0x5c,0xc2,0xd3,0xac,0x62,0x91,0x95,0xe4,0x79,
0xe7,0xc8,0x37,0x6d,0x8d,0xd5,0x4e,0xa9,0x6c,0x56,0xf4,0xea,0x65,0x7a,0xae,0x08,
0xba,0x78,0x25,0x2e,0x1c,0xa6,0xb4,0xc6,0xe8,0xdd,0x74,0x1f,0x4b,0xbd,0x8b,0x8a,
0x70,0x3e,0xb5,0x66,0x48,0x03,0xf6,0x0e,0x61,0x35,0x57,0xb9,0x86,0xc1,0x1d,0x9e,
0xe1,0xf8,0x98,0x11,0x69,0xd9,0x8e,0x94,0x9b,0x1e,0x87,0xe9,0xce,0x55,0x28,0xdf,
0x8c,0xa1,0x89,0x0d,0xbf,0xe6,0x42,0x68,0x41,0x99,0x2d,0x0f,0xb0,0x54,0xbb,0x16};
static const unsigned char k_aes_rcon[11] = {0x00,0x01,0x02,0x04,0x08,0x10,0x20,0x40,0x80,0x1b,0x36};
static unsigned char k_aes_xtime(unsigned char x) { return (unsigned char)((x<<1)^((x&0x80)?0x1b:0)); }
static void k_aes_expand_key(const unsigned char key[32], unsigned char rk[240]) {
    memcpy(rk,key,32);
    int bytes=32, rcon=1;
    unsigned char t[4];
    while (bytes<240) {
        memcpy(t,rk+bytes-4,4);
        if (bytes%32==0) {
            unsigned char tmp=t[0]; t[0]=k_aes_sbox[t[1]]^k_aes_rcon[rcon++]; t[1]=k_aes_sbox[t[2]]; t[2]=k_aes_sbox[t[3]]; t[3]=k_aes_sbox[tmp];
        } else if (bytes%32==16) {
            t[0]=k_aes_sbox[t[0]]; t[1]=k_aes_sbox[t[1]]; t[2]=k_aes_sbox[t[2]]; t[3]=k_aes_sbox[t[3]];
        }
        for (int i=0;i<4;i++) { rk[bytes]=rk[bytes-32]^t[i]; bytes++; }
    }
}
static void k_aes_encrypt_block(const unsigned char rk[240], const unsigned char in[16], unsigned char out[16]) {
    unsigned char s[16]; memcpy(s,in,16);
    for (int i=0;i<16;i++) s[i]^=rk[i];
    for (int round=1;round<=14;round++) {
        for (int i=0;i<16;i++) s[i]=k_aes_sbox[s[i]];
        unsigned char t[16];
        t[0]=s[0]; t[1]=s[5]; t[2]=s[10]; t[3]=s[15];
        t[4]=s[4]; t[5]=s[9]; t[6]=s[14]; t[7]=s[3];
        t[8]=s[8]; t[9]=s[13]; t[10]=s[2]; t[11]=s[7];
        t[12]=s[12]; t[13]=s[1]; t[14]=s[6]; t[15]=s[11];
        if (round!=14) {
            for (int c=0;c<4;c++) {
                unsigned char a0=t[c*4],a1=t[c*4+1],a2=t[c*4+2],a3=t[c*4+3];
                unsigned char x=a0^a1^a2^a3;
                s[c*4]=a0^x^k_aes_xtime(a0^a1);
                s[c*4+1]=a1^x^k_aes_xtime(a1^a2);
                s[c*4+2]=a2^x^k_aes_xtime(a2^a3);
                s[c*4+3]=a3^x^k_aes_xtime(a3^a0);
            }
        } else memcpy(s,t,16);
        for (int i=0;i<16;i++) s[i]^=rk[round*16+i];
    }
    memcpy(out,s,16);
}
static void k_gf_mul(unsigned char *x, const unsigned char *y) {
    unsigned char z[16]; memset(z,0,16);
    unsigned char v[16]; memcpy(v,y,16);
    for (int i=0;i<128;i++) {
        if (x[i>>3]>>(7-(i&7)) & 1) for (int j=0;j<16;j++) z[j]^=v[j];
        int lsb=v[15]&1;
        for (int j=15;j>0;j--) v[j]=(unsigned char)((v[j]>>1)|((v[j-1]&1)<<7));
        v[0]>>=1;
        if (lsb) v[0]^=0xe1;
    }
    memcpy(x,z,16);
}
static void k_ghash(const unsigned char H[16], const unsigned char *a, size_t alen, unsigned char out[16]) {
    unsigned char y[16]; memset(y,0,16);
    for (size_t i=0;i<alen;i+=16) {
        unsigned char blk[16]; memset(blk,0,16);
        size_t take = alen-i; if (take>16) take=16;
        memcpy(blk,a+i,take);
        for (int j=0;j<16;j++) y[j]^=blk[j];
        k_gf_mul(y,H);
    }
    memcpy(out,y,16);
}
static void k_gcm_inc32(unsigned char *c) {
    for (int i=15;i>=12;i--) { if (++c[i]!=0) break; }
}
static void k_gcm_ctr(const unsigned char rk[240], const unsigned char iv[12], const unsigned char *in, size_t len, unsigned char *out) {
    unsigned char ctr[16]; memset(ctr,0,16); memcpy(ctr,iv,12); ctr[15]=2;
    unsigned char ks[16];
    for (size_t i=0;i<len;i+=16) {
        k_aes_encrypt_block(rk,ctr,ks);
        size_t take=len-i; if (take>16) take=16;
        for (size_t j=0;j<take;j++) out[i+j]=in[i+j]^ks[j];
        k_gcm_inc32(ctr);
    }
}
static void k_gcm_tag(const unsigned char rk[240], const unsigned char H[16], const unsigned char iv[12], const unsigned char *ct, size_t ctlen, unsigned char tag[16]) {
    unsigned char j0[16]; memset(j0,0,16); memcpy(j0,iv,12); j0[15]=1;
    unsigned char s[16]; memset(s,0,16);
    unsigned char htmp[16]; k_ghash(H,ct,ctlen,htmp);
    for (int i=0;i<16;i++) s[i]^=htmp[i];
    unsigned char lenblk[16]; memset(lenblk,0,16);
    uint64_t bl = (uint64_t)ctlen*8;
    for (int i=0;i<8;i++) lenblk[8+i]=(unsigned char)(bl>>(56-i*8));
    for (int i=0;i<16;i++) s[i]^=lenblk[i];
    k_gf_mul(s,H);
    unsigned char ek[16]; k_aes_encrypt_block(rk,j0,ek);
    for (int i=0;i<16;i++) tag[i]=s[i]^ek[i];
}
static KValue k_crypto_aes_gcm_encrypt(KValue key, KValue nonce, KValue pt) {
    if (key.u.s.len!=32) return kv_res(0,kv_cstr("AES-256-GCM key must be 32 bytes"));
    if (nonce.u.s.len!=12) return kv_res(0,kv_cstr("AES-GCM nonce must be 12 bytes"));
    unsigned char rk[240]; k_aes_expand_key((const unsigned char*)key.u.s.data,rk);
    unsigned char H[16]; unsigned char zero[16]; memset(zero,0,16); k_aes_encrypt_block(rk,zero,H);
    size_t n=pt.u.s.len;
    unsigned char *ct=(unsigned char*)kalloc(n+16);
    k_gcm_ctr(rk,(const unsigned char*)nonce.u.s.data,(const unsigned char*)pt.u.s.data,n,ct);
    unsigned char tag[16]; k_gcm_tag(rk,H,(const unsigned char*)nonce.u.s.data,ct,n,tag);
    memcpy(ct+n,tag,16);
    return kv_res(1,kv_bytesn((const char*)ct,n+16));
}
static KValue k_crypto_aes_gcm_decrypt(KValue key, KValue nonce, KValue ct) {
    if (key.u.s.len!=32) return kv_res(0,kv_cstr("AES-256-GCM key must be 32 bytes"));
    if (nonce.u.s.len!=12) return kv_res(0,kv_cstr("AES-GCM nonce must be 12 bytes"));
    if (ct.u.s.len<16) return kv_res(0,kv_cstr("AES-GCM authentication failed"));
    unsigned char rk[240]; k_aes_expand_key((const unsigned char*)key.u.s.data,rk);
    unsigned char H[16]; unsigned char zero[16]; memset(zero,0,16); k_aes_encrypt_block(rk,zero,H);
    size_t n=ct.u.s.len-16;
    unsigned char tag[16]; k_gcm_tag(rk,H,(const unsigned char*)nonce.u.s.data,(const unsigned char*)ct.u.s.data,n,tag);
    unsigned char diff=0; for (int i=0;i<16;i++) diff|=(unsigned char)(tag[i]^((const unsigned char*)ct.u.s.data)[n+i]);
    if (diff) return kv_res(0,kv_cstr("AES-GCM authentication failed"));
    unsigned char *pt=(unsigned char*)kalloc(n+1);
    k_gcm_ctr(rk,(const unsigned char*)nonce.u.s.data,(const unsigned char*)ct.u.s.data,n,pt);
    return kv_res(1,kv_bytesn((const char*)pt,n));
}

/* ---- obfuscated string literals ---------------------------------------- */
/* k_obf_str rebuilds a string literal that was XOR-masked at build time. The
   mask is derived from the literal's own length and index, so no key material
   is stored in the binary and the plaintext never appears in the executable. */
static KValue k_obf_str(const unsigned char *enc, size_t n) {
    char *p=(char*)kalloc(n+1);
    for (size_t i=0;i<n;i++) p[i]=(char)(enc[i] ^ (unsigned char)(0x5a + (i*31) + (n*7)));
    p[n]=0;
    return kv_strn(p,n);
}

/* ---- Python-style convenience builtins --------------------------------- */
static long long k_norm_index(long long i, long long len) {
    if (i<0) i+=len;
    if (i<0) return 0;
    if (i>len) return len;
    return i;
}
static KValue k_array_slice_range(KValue a, KValue s, KValue e) {
    if (a.tag!=K_ARRAY) kfail("array_slice_range expects Array[T]");
    long long len=(long long)a.u.a.len;
    long long start=k_norm_index(s.u.i,len);
    long long end=k_norm_index(e.u.i,len);
    if (end<start) end=start;
    long long cnt=end-start;
    KValue *p=(KValue*)kalloc(sizeof(KValue)*(cnt?cnt:1));
    memcpy(p,a.u.a.items+start,sizeof(KValue)*cnt);
    return kv_arr(p,(size_t)cnt);
}
static KValue k_array_indices(KValue a) {
    if (a.tag!=K_ARRAY) kfail("array_indices expects Array[T]");
    size_t n=a.u.a.len;
    KValue *p=(KValue*)kalloc(sizeof(KValue)*(n?n:1));
    for (size_t i=0;i<n;i++) p[i]=kv_int((long long)i);
    return kv_arr(p,n);
}
static KValue k_array_zip(KValue left, KValue right) {
    if (left.tag!=K_ARRAY || right.tag!=K_ARRAY) kfail("array_zip expects Array[T]");
    size_t n=left.u.a.len; if (right.u.a.len<n) n=right.u.a.len;
    KValue *p=(KValue*)kalloc(sizeof(KValue)*(n?n:1));
    for (size_t i=0;i<n;i++) {
        KValue *pair=(KValue*)kalloc(sizeof(KValue)*2);
        pair[0]=left.u.a.items[i]; pair[1]=right.u.a.items[i];
        p[i]=kv_arr(pair,2);
    }
    return kv_arr(p,n);
}
`
