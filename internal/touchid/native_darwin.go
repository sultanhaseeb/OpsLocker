//go:build darwin && cgo && touchid

package touchid

// scripts/package-mac.sh compiles touchid.swift and gives it to the linker.

/*
#include <stdlib.h>
#include <string.h>

char *opslocker_touch(const char *command, const char *input, void *window);
*/
import "C"

import "unsafe"

func init() { native = callSwift }

func callSwift(command string, input []byte, window unsafe.Pointer) []byte {
	c, in := C.CString(command), C.CString(string(input))
	defer C.free(unsafe.Pointer(c))
	defer C.free(unsafe.Pointer(in))
	out := C.opslocker_touch(c, in, window)
	if out == nil {
		return nil
	}
	n := C.strlen(out)
	defer C.free(unsafe.Pointer(out))
	defer clear(unsafe.Slice((*byte)(unsafe.Pointer(out)), int(n))) // it can hold a secret
	return C.GoBytes(unsafe.Pointer(out), C.int(n))
}
