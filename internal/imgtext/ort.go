//go:build windows || (linux && amd64) || (darwin && arm64)

package imgtext

import (
	"errors"
	"fmt"
	"runtime"
	"unsafe"
)

// The few calls of ONNX Runtime's C API that reading a picture needs. The API is one table
// of function pointers whose order never changes (onnxruntime_c_api.h); the numbers are the
// positions in it.
const (
	fnGetErrorMessage       = 2
	fnCreateEnv             = 3
	fnCreateSession         = 7
	fnRun                   = 9
	fnCreateSessionOptions  = 10
	fnDisableMemPattern     = 17
	fnDisableCpuMemArena    = 19
	fnSetIntraOpNumThreads  = 24
	fnSessionGetInputName   = 36
	fnSessionGetOutputName  = 37
	fnCreateTensorWithData  = 49
	fnGetTensorMutableData  = 51
	fnGetDimensionsCount    = 61
	fnGetDimensions         = 62
	fnGetTensorTypeAndShape = 65
	fnCreateCpuMemoryInfo   = 69
	fnGetAllocator          = 78
	fnReleaseEnv            = 92
	fnReleaseStatus         = 93
	fnReleaseMemoryInfo     = 94
	fnReleaseSession        = 95
	fnReleaseValue          = 96
	fnReleaseShape          = 99
	fnReleaseSessionOptions = 100
	apiCount                = 101
	apiVersion              = 23
	typeFloat               = 1
	logError                = 3
	deviceAllocator         = 0
	memTypeDefault          = 0
)

// ort is the loaded runtime with one environment and the options every model shares.
type ort struct {
	fn                      *[apiCount]uintptr
	env, opts, mem, strings uintptr
	models                  []*model
}

type model struct {
	o *ort
	h uintptr

	inN, outN uintptr // C names of its input and output, kept until the process ends
}

// at reads memory the library owns. go vet rejects unsafe.Pointer(p) of a plain number.
func at(p uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&p)) }

func cString(p uintptr) string {
	if p == 0 {
		return ""
	}
	n := 0
	for *(*byte)(unsafe.Add(at(p), n)) != 0 {
		n++
	}
	return string(unsafe.Slice((*byte)(at(p)), n))
}

func openRuntime(path string, threads int) (*ort, error) {
	base, err := loadRuntime(path)
	if err != nil {
		return nil, err
	}
	// OrtApiBase: GetApi(version), GetVersionString()
	api := call(*(*uintptr)(at(call(base))), apiVersion)
	if api == 0 {
		return nil, errors.New("this ONNX Runtime is too old")
	}
	o := &ort{fn: (*[apiCount]uintptr)(at(api))}
	name := append([]byte("archo"), 0)
	err = o.do(fnCreateEnv, logError, uintptr(unsafe.Pointer(&name[0])), uintptr(unsafe.Pointer(&o.env)))
	if err == nil {
		err = o.do(fnCreateSessionOptions, uintptr(unsafe.Pointer(&o.opts)))
	}
	if err == nil {
		err = o.do(fnSetIntraOpNumThreads, o.opts, uintptr(threads))
	}
	// Every picture has another size: kept buffers would only add up.
	if err == nil {
		err = o.do(fnDisableCpuMemArena, o.opts)
	}
	if err == nil {
		err = o.do(fnDisableMemPattern, o.opts)
	}
	if err == nil {
		err = o.do(fnCreateCpuMemoryInfo, deviceAllocator, memTypeDefault, uintptr(unsafe.Pointer(&o.mem)))
	}
	if err == nil {
		err = o.do(fnGetAllocator, uintptr(unsafe.Pointer(&o.strings)))
	}
	if err != nil {
		o.close()
		return nil, err
	}
	return o, nil
}

// do calls an API function that answers with a status: 0, or an error to read and free.
//
//go:uintptrescapes
func (o *ort) do(fn int, args ...uintptr) error {
	st := call(o.fn[fn], args...)
	if st == 0 {
		return nil
	}
	msg := cString(call(o.fn[fnGetErrorMessage], st))
	call(o.fn[fnReleaseStatus], st)
	return errors.New("ONNX Runtime: " + msg)
}

func (o *ort) free(fn int, h uintptr) {
	if h != 0 {
		call(o.fn[fn], h)
	}
}

func (o *ort) close() {
	for _, m := range o.models {
		o.free(fnReleaseSession, m.h)
	}
	o.free(fnReleaseMemoryInfo, o.mem)
	o.free(fnReleaseSessionOptions, o.opts)
	o.free(fnReleaseEnv, o.env)
	o.models, o.mem, o.opts, o.env = nil, 0, 0, 0
}

func (o *ort) model(path string) (net, error) {
	m := &model{o: o}
	p, err := modelPath(path)
	if err != nil {
		return nil, err
	}
	if err := o.do(fnCreateSession, o.env, uintptr(p), o.opts, uintptr(unsafe.Pointer(&m.h))); err != nil {
		return nil, err
	}
	o.models = append(o.models, m)
	if err := o.do(fnSessionGetInputName, m.h, 0, o.strings, uintptr(unsafe.Pointer(&m.inN))); err != nil {
		return nil, err
	}
	if err := o.do(fnSessionGetOutputName, m.h, 0, o.strings, uintptr(unsafe.Pointer(&m.outN))); err != nil {
		return nil, err
	}
	return m, nil
}

func (m *model) run(data []float32, h, w int) ([]float32, []int64, error) {
	o := m.o
	if len(data) != 3*h*w {
		return nil, nil, fmt.Errorf("picture of %d values for 3×%d×%d", len(data), h, w)
	}
	// The input value points at data until it is released.
	var pin runtime.Pinner
	defer pin.Unpin()
	pin.Pin(&data[0])
	shape := []int64{1, 3, int64(h), int64(w)}
	var in, out, info, count, p uintptr
	if err := o.do(fnCreateTensorWithData, o.mem, uintptr(unsafe.Pointer(&data[0])), uintptr(4*len(data)),
		uintptr(unsafe.Pointer(&shape[0])), uintptr(len(shape)), typeFloat, uintptr(unsafe.Pointer(&in))); err != nil {
		return nil, nil, err
	}
	defer func() { o.free(fnReleaseValue, in) }()
	if err := o.do(fnRun, m.h, 0, uintptr(unsafe.Pointer(&m.inN)), uintptr(unsafe.Pointer(&in)), 1,
		uintptr(unsafe.Pointer(&m.outN)), 1, uintptr(unsafe.Pointer(&out))); err != nil {
		return nil, nil, err
	}
	defer func() { o.free(fnReleaseValue, out) }()
	if err := o.do(fnGetTensorTypeAndShape, out, uintptr(unsafe.Pointer(&info))); err != nil {
		return nil, nil, err
	}
	defer func() { o.free(fnReleaseShape, info) }()
	if err := o.do(fnGetDimensionsCount, info, uintptr(unsafe.Pointer(&count))); err != nil {
		return nil, nil, err
	}
	if count == 0 || count > 8 {
		return nil, nil, fmt.Errorf("output with %d dimensions", count)
	}
	dims := make([]int64, count)
	if err := o.do(fnGetDimensions, info, uintptr(unsafe.Pointer(&dims[0])), count); err != nil {
		return nil, nil, err
	}
	n := 1
	for _, d := range dims {
		if d < 1 || d > 1<<28 || n > 1<<28/int(d) {
			return nil, nil, fmt.Errorf("output of shape %v", dims)
		}
		n *= int(d)
	}
	if err := o.do(fnGetTensorMutableData, out, uintptr(unsafe.Pointer(&p))); err != nil {
		return nil, nil, err
	}
	return append([]float32(nil), unsafe.Slice((*float32)(at(p)), n)...), dims, nil
}
