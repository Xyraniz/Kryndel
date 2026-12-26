package cruntime

// Environment access remains available to the generated-C compatibility path.
const cRuntimeEnvironment = `/* ---- host builtins: environment ---------------------------------------- */
static KValue k_env_get(KValue name) {
    char *p=(char*)kalloc(name.u.s.len+1); memcpy(p,name.u.s.data,name.u.s.len); p[name.u.s.len]=0;
    const char *v=getenv(p);
    if (!v) return kv_opt(0,kv_nil());
    return kv_opt(1,kv_cstr(v));
}

`
