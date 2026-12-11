//go:build windows

package detect

// Just enough COM to call WASAPI and Media Foundation from pure Go (no cgo),
// and to hand them callback objects implemented in Go.

import (
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	ole32                = windows.NewLazySystemDLL("ole32.dll")
	procCoCreateInstance = ole32.NewProc("CoCreateInstance")
	procPropVariantClear = ole32.NewProc("PropVariantClear")

	mfplat          = windows.NewLazySystemDLL("mfplat.dll")
	procMFStartup   = mfplat.NewProc("MFStartup")
	mfsensorgroup   = windows.NewLazySystemDLL("mfsensorgroup.dll")
	procMFCreateSAM = mfsensorgroup.NewProc("MFCreateSensorActivityMonitor")
)

const (
	clsctxAll    = 0x17
	eNoInterface = 0x80004002
	sOK          = 0
)

// call invokes method idx of the COM object obj, returning its HRESULT.
// uintptrescapes moves anything passed as uintptr(unsafe.Pointer(&x)) to the
// heap, so a stack copy can't leave Windows writing to a stale address.
//
//go:uintptrescapes
func call(obj unsafe.Pointer, idx int, args ...uintptr) int32 {
	vtbl := *(*unsafe.Pointer)(obj)
	fn := *(*uintptr)(unsafe.Add(vtbl, idx*int(unsafe.Sizeof(uintptr(0)))))
	r, _, _ := syscall.SyscallN(fn, append([]uintptr{uintptr(obj)}, args...)...)
	return int32(r)
}

func release(obj unsafe.Pointer) {
	if obj != nil {
		call(obj, 2)
	}
}

func queryInterface(obj unsafe.Pointer, iid *windows.GUID) unsafe.Pointer {
	var out unsafe.Pointer
	if call(obj, 0, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&out))) < 0 {
		return nil
	}
	return out
}

func coCreateInstance(clsid, iid *windows.GUID) (unsafe.Pointer, error) {
	var out unsafe.Pointer
	r, _, _ := procCoCreateInstance.Call(uintptr(unsafe.Pointer(clsid)), 0, clsctxAll,
		uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&out)))
	if int32(r) < 0 {
		return nil, windows.Errno(r)
	}
	return out, nil
}

// takeString copies a COM-allocated UTF-16 string and frees it.
func takeString(p *uint16) string {
	if p == nil {
		return ""
	}
	s := windows.UTF16PtrToString(p)
	windows.CoTaskMemFree(unsafe.Pointer(p))
	return s
}

// A Go-implemented COM object: a vtable pointer in memory the garbage
// collector doesn't own, so Windows can keep it as long as it likes. These
// objects live for the life of the process, so reference counts are ignored.
type goObject struct {
	vtbl *uintptr
}

// newObject makes a COM object with the given vtable. The vtable is copied
// into the same LocalAlloc block, right after the object. It must not stay in the Go slice: a pointer held only in memory the
// garbage collector can't see doesn't keep the slice alive, so after the next
// collection Windows would call through freed memory and the process would
// die without a trace.
func newObject(vtbl []uintptr) unsafe.Pointer {
	word := unsafe.Sizeof(uintptr(0))
	mem, err := windows.LocalAlloc(windows.LPTR, uint32(unsafe.Sizeof(goObject{})+uintptr(len(vtbl))*word))
	if err != nil {
		panic(err)
	}
	obj := (*goObject)(unsafe.Pointer(mem))                                                     //nolint:govet // memory from LocalAlloc, not Go
	table := unsafe.Slice((*uintptr)(unsafe.Pointer(mem+unsafe.Sizeof(goObject{}))), len(vtbl)) //nolint:govet // likewise
	copy(table, vtbl)
	obj.vtbl = &table[0]
	return unsafe.Pointer(obj)
}

// vtable builds the IUnknown part of a vtable for an object answering to
// iid, followed by the given methods.
func vtable(iid windows.GUID, methods ...any) []uintptr {
	unknown := windows.GUID{Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	v := []uintptr{
		windows.NewCallback(func(this uintptr, riid *windows.GUID, out *uintptr) uintptr {
			if *riid == iid || *riid == unknown {
				*out = this
				return sOK
			}
			*out = 0
			return eNoInterface
		}),
		windows.NewCallback(func(this uintptr) uintptr { return 1 }), // AddRef
		windows.NewCallback(func(this uintptr) uintptr { return 1 }), // Release
	}
	for _, m := range methods {
		v = append(v, windows.NewCallback(m))
	}
	return v
}

func mustGUID(s string) windows.GUID {
	g, err := windows.GUIDFromString(s)
	if err != nil {
		panic(err)
	}
	return g
}
