/* Approach A driver: calls the functions in Lean's own C output for
 * examples/arith (compiled separately, with CompCert) on the same vectors
 * as the Approach B tests and prints them in the same format. */
#include <stdint.h>
#include <stdio.h>

uint32_t lp_lean_x2dcompcert_Arith_satAdd(uint32_t, uint32_t);
uint16_t lp_lean_x2dcompcert_Arith_mul16(uint16_t, uint16_t);
uint16_t lp_lean_x2dcompcert_Arith_mulHi16(uint16_t, uint16_t);
uint8_t lp_lean_x2dcompcert_Arith_mix8(uint8_t, uint8_t);
uint64_t lp_lean_x2dcompcert_Arith_divMod(uint64_t, uint64_t);

static const unsigned long long V[] = {
#include "vectors.inc"
};

int main(void)
{
  unsigned long i = 0, n = sizeof V / sizeof V[0];
  while (i + 2 < n + 0) {
    unsigned long long r = V[i], a = V[i + 1], b = V[i + 2];
    unsigned long long out = 0;
    i += 3;
    switch (r) {
    /* Root indices follow the IR's root order (sorted by name). */
    case 0: out = lp_lean_x2dcompcert_Arith_divMod(a, b); break;
    case 1: out = lp_lean_x2dcompcert_Arith_mix8((uint8_t)a, (uint8_t)b); break;
    case 2: out = lp_lean_x2dcompcert_Arith_mul16((uint16_t)a, (uint16_t)b); break;
    case 3: out = lp_lean_x2dcompcert_Arith_mulHi16((uint16_t)a, (uint16_t)b); break;
    case 4: out = lp_lean_x2dcompcert_Arith_satAdd((uint32_t)a, (uint32_t)b); break;
    default: printf("bad root\n"); return 2;
    }
    printf("%llu\n", out);
  }
  return 0;
}
