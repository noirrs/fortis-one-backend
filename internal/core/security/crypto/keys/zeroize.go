package keys

import (
	"runtime"
	"unsafe"
)

func SecureZero(b []byte) {
	if len(b) == 0 {
		return
	}

	runtime_memclrNoHeapPointers(
		unsafe.Pointer(&b[0]),
		uintptr(len(b)),
	)

	runtime.KeepAlive(b)
}

//go:linkname runtime_memclrNoHeapPointers runtime.memclrNoHeapPointers
func runtime_memclrNoHeapPointers(ptr unsafe.Pointer, n uintptr)
