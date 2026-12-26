package cruntime

// Worker threads and task-group runtime support.
const cRuntimeConcurrency = `/* ---- deterministic worker threads and task groups -------------------- */
/* Worker threads are not executed concurrently. A handle records the worker
   function so await() can run it on demand and return its result. */

typedef struct KHandle {
    int kind;              /* 0 = thread, 1 = task group */
    KValue (*fn)(void);    /* worker entry (threads) */
    KValue *args; int nargs;
    int done; KValue result;
    struct KHandle **members; size_t nmembers; int cancelled;
} KHandle;

static KValue kv_thread(KHandle *h) { KValue v; memset(&v,0,sizeof(v)); v.tag=K_THREAD; v.u.hd.h=h; return v; }
static KValue kv_taskgroup(KHandle *h) { KValue v; memset(&v,0,sizeof(v)); v.tag=K_TASKGROUP; v.u.hd.h=h; return v; }

static KHandle *k_handle_new(int kind) {
    KHandle *h=(KHandle*)kalloc(sizeof(KHandle));
    memset(h,0,sizeof(KHandle)); h->kind=kind; h->result=kv_nil();
    return h;
}
static KValue k_task_group(void) { return kv_taskgroup(k_handle_new(1)); }
static KValue k_task_spawn(KValue g, KValue (*fn)(void), KValue *args, int nargs) {
    if (g.tag!=K_TASKGROUP) kfail("invalid task group");
    if (g.u.hd.h->cancelled) kfail("task group is cancelled");
    KHandle *h=k_handle_new(0); h->fn=fn; h->args=args; h->nargs=nargs;
    KHandle *grp=g.u.hd.h;
    KHandle **m=(KHandle**)kalloc(sizeof(KHandle*)*(grp->nmembers+1));
    for (size_t i=0;i<grp->nmembers;i++) m[i]=grp->members[i];
    m[grp->nmembers]=h; grp->members=m; grp->nmembers++;
    return kv_thread(h);
}
static KValue k_task_group_cancel(KValue g) {
    if (g.tag!=K_TASKGROUP) kfail("invalid task group");
    g.u.hd.h->cancelled=1; return kv_nil();
}
static KValue k_task_group_wait(KValue g) {
    if (g.tag!=K_TASKGROUP) kfail("invalid task group");
    KHandle *grp=g.u.hd.h;
    for (size_t i=0;i<grp->nmembers;i++) {
        KHandle *h=grp->members[i];
        if (!h->done) { h->result=h->fn(); h->done=1; }
    }
    if (grp->cancelled) return kv_res(0, kv_cstr("task group cancelled"));
    return kv_res(1, kv_nil());
}
static KValue k_await(KValue t) {
    if (t.tag!=K_THREAD) kfail("invalid thread");
    KHandle *h=t.u.hd.h;
    if (!h->done) { h->result=h->fn(); h->done=1; }
    return h->result;
}
static KValue k_await_timeout(KValue t, KValue msv) {
    if (msv.u.i<0) kfail("timeout duration cannot be negative");
    return k_await(t);
}
static KValue k_thread_spawn(KValue (*fn)(void)) {
    KHandle *h=k_handle_new(0); h->fn=fn; return kv_thread(h);
}

`
