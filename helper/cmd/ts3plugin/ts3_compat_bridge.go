package main

/*
#cgo CFLAGS: -I${SRCDIR}
#include <stdlib.h>
#include "ts3_compat.h"
*/
import "C"

import "unsafe"

func ts3CompatSupportsVersion(version string) bool {
	cs := C.CString(version)
	defer C.free(unsafe.Pointer(cs))
	return C.ts3_compat_supports(cs) != 0
}

func ts3CompatRequiredLabel() string {
	return C.GoString(C.ts3_compat_required_label())
}

func ts3CompatRequiredVersion() string {
	return C.GoString(C.ts3_compat_required_version())
}

func ts3CompatProfileCount() int {
	return int(C.ts3_compat_count())
}
