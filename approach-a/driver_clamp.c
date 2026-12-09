/* Approach A driver for examples/clamp; see driver_arith.c. */
#include <stdint.h>
#include <stdio.h>

uint64_t lp_lean_x2dcompcert_Clamp_clamp(uint64_t, uint64_t);

static const unsigned long long V[] = {
#include "vectors.inc"
};

int main(void)
{
  unsigned long i = 0, n = sizeof V / sizeof V[0];
  while (i + 2 < n + 0) {
    unsigned long long a = V[i + 1], b = V[i + 2];
    i += 3;
    printf("%llu\n", (unsigned long long)lp_lean_x2dcompcert_Clamp_clamp(a, b));
  }
  return 0;
}
