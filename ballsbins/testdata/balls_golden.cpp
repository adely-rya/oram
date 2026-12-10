// Runs balls_and_bins from analysis.hpp of the public SONIC implementation
// to produce balls_golden.txt, which the Go implementation is checked against.
//
// From the ObliviousMigration directory:
//
//   SRC=sonic-usenix26-artifacts-20260612-014841/sonic/src
//   clang++ -std=c++20 -O1 -I $SRC/sonic_util/src -I $SRC/sonic_oram/src \
//     -I $SRC/sonic_obliv/src -I $SRC/sonic_crypto/src \
//     oram-generic-core/ballsbins/testdata/balls_golden.cpp -o /tmp/balls
//   /tmp/balls > oram-generic-core/ballsbins/testdata/balls_golden.txt
//
// Each line: "B balls bins lambda real-value value-rounded-up-to-integer"
#include <cstdio>
#include "sonic/oram/zingoram/analysis.hpp"
using namespace sn::oram::zingoram::analysis;
int main() {
  unsigned long long balls[] = {1, 2, 3, 5, 8, 10, 16, 24, 32, 40, 64, 100, 128, 160, 256, 320, 500, 512,
                                640, 1000, 1024, 1280, 2048, 4096, 10000, 65536, 1ULL << 20};
  unsigned long long bins[] = {1, 2, 3, 4, 8, 16, 32, 64, 128, 256};
  unsigned lambdas[] = {40, 80, 128};
  for (auto r : balls)
    for (auto s : bins)
      for (auto l : lambdas)
        printf("B %llu %llu %u %.17g %llu\n", r, s, l, balls_and_bins(r, s, (double)l),
               (unsigned long long)balls_and_bins_integer(r, s, (double)l));
}
