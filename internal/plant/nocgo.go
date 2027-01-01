// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !cgo

package plant

// The plant is C++ code (physics.hpp). There is no second one in Go to fall back to, so without a C++
// compiler (README, "Prerequisites") the build stops here, at a name that says why. The other files of
// the package are left out then, so that this is the only error.
var _ = asil_needs_a_C_plus_plus_compiler__install_gxx_and_build_with_CGO_ENABLED_1
