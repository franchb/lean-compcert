/* Non-atomic stand-in for <stdatomic.h>: valid only single-threaded. */
#ifndef LC_SHIM_STDATOMIC_H
#define LC_SHIM_STDATOMIC_H
#define _Atomic(t) t
typedef enum { memory_order_relaxed, memory_order_consume, memory_order_acquire, memory_order_release, memory_order_acq_rel, memory_order_seq_cst } memory_order;
#define atomic_load_explicit(p, o) (*(p))
#define atomic_store_explicit(p, v, o) ((void)(*(p) = (v)))
#define atomic_fetch_add_explicit(p, v, o) ((*(p) += (v)) - (v))
#define atomic_fetch_sub_explicit(p, v, o) ((*(p) -= (v)) + (v))
#define atomic_exchange_explicit(p, v, o) lc_shim_unsupported_atomic_exchange
#define atomic_compare_exchange_strong_explicit(p, e, v, s, f) lc_shim_unsupported_cas
#endif
