// SPDX-License-Identifier: GPL-3.0-or-later
//
// exp() for the plant. C libraries differ in the last bits of theirs, and so would the plant between
// asil and a browser. This one uses exact operations and fused multiply-adds only, which are the same
// everywhere. It gives the numbers of Go's math.Exp on x86-64, with which the plant was first written.
//
// The method and the constants are Go's (src/math/exp_amd64.s, "Copyright 2010 The Go Authors. All rights
// reserved."), under its licence:
//
//   Redistribution and use in source and binary forms, with or without modification, are permitted
//   provided that the following conditions are met:
//     * Redistributions of source code must retain the above copyright notice, this list of conditions
//       and the following disclaimer.
//     * Redistributions in binary form must reproduce the above copyright notice, this list of
//       conditions and the following disclaimer in the documentation and/or other materials provided
//       with the distribution.
//     * Neither the name of Google LLC nor the names of its contributors may be used to endorse or
//       promote products derived from this software without specific prior written permission.
//   THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS "AS IS" AND ANY EXPRESS OR
//   IMPLIED WARRANTIES, INCLUDING, BUT NOT LIMITED TO, THE IMPLIED WARRANTIES OF MERCHANTABILITY AND
//   FITNESS FOR A PARTICULAR PURPOSE ARE DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT OWNER OR
//   CONTRIBUTORS BE LIABLE FOR ANY DIRECT, INDIRECT, INCIDENTAL, SPECIAL, EXEMPLARY, OR CONSEQUENTIAL
//   DAMAGES (INCLUDING, BUT NOT LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES; LOSS OF USE,
//   DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND ON ANY THEORY OF LIABILITY, WHETHER IN
//   CONTRACT, STRICT LIABILITY, OR TORT (INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF
//   THE USE OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
//
// Go took the method from SLEEF by Naoki Shibata, which is in the public domain.
#pragma once

#include <cmath>

// With these the compiler may fuse or reorder operations as it likes, and the plant's numbers change.
#if defined(__FP_FAST_FMA) || defined(__FAST_MATH__)
#error "the plant must be compiled without fused multiply-add and fast math (-march, -mfma, -ffast-math, perhaps in CGO_CXXFLAGS): its numbers would change"
#endif

namespace plant_model {

inline double exact_exp(double x) {
    if (std::isnan(x)) return x;
    if (x > 7.09782712893384e+02) return HUGE_VAL;
    if (x < -745.2) return 0;
    const double n = std::nearbyint(x * 1.4426950408889634073599246810018920); // 1/ln 2
    x = std::fma(-n, 0.69314718055966295651160180568695068359375, x);          // ln 2, upper half
    x = std::fma(-n, 0.28235290563031577122588448175013436025525412068e-12, x); // and lower half
    x *= 0.0625;
    double y = 2.4801587301587301587e-5; // the Taylor series
    for (double k : {1.9841269841269841270e-4, 1.3888888888888888889e-3, 8.3333333333333333333e-3,
                     4.1666666666666666667e-2, 1.6666666666666666667e-1, 0.5, 1.0})
        y = std::fma(y, x, k);
    x *= y; // exp(x) - 1, then squared four times
    for (int i = 0; i < 3; i++) x *= x + 2;
    y = x + 2;
    return std::ldexp(std::fma(y, x, 1.0), static_cast<int>(n));
}

} // namespace plant_model
