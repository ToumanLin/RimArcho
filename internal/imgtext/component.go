package imgtext

import (
	"os"
	"path/filepath"
)

// File is one file of the component, pinned by size and SHA-256, and where it comes from.
// Every source of a file serves the same bytes.
type File struct {
	Name   string // in the component's folder
	URLs   []string
	Size   int64 // of the finished file
	SHA256 string
	// Off and Packed name a deflated member inside a larger archive (a Python wheel): only
	// these bytes are downloaded. Packed 0: the address is the file itself.
	Off, Packed int64
}

// Download is how many bytes getting the file takes.
func (f File) Download() int64 {
	if f.Packed > 0 {
		return f.Packed
	}
	return f.Size
}

// Official sources. The models are PaddlePaddle's own repositories on Hugging Face and on
// ModelScope (Hugging Face is unreachable from mainland China). The runtime is Microsoft's
// onnxruntime 1.32.0 on PyPI, and two public copies of PyPI in mainland China; its GitHub
// archive for Windows is 97 MB for the same library.
const (
	hf = "https://huggingface.co/PaddlePaddle/"
	ms = "https://www.modelscope.cn/models/PaddlePaddle/"
)

var pypi = []string{"https://files.pythonhosted.org/packages/", "https://mirrors.aliyun.com/pypi/packages/", "https://pypi.tuna.tsinghua.edu.cn/packages/"}

var models = []File{
	{Name: DetFile, Size: 9880512, SHA256: "d73e0058b7a8086bbd57f3d10b8bcd4ff95363f67e06e2762b5e814fe9c9410e", URLs: []string{
		hf + "PP-OCRv6_small_det_onnx/resolve/28fe5895c24fd108c19eb3e8479f4ab385fbfc62/inference.onnx",
		ms + "PP-OCRv6_small_det_onnx/resolve/37b02eded8dbca659f8ee5d51f822ea1ebd9bcba/inference.onnx"}},
	{Name: RecFile, Size: 21159378, SHA256: "5435fd747c9e0efe15a96d0b378d5bd157e9492ed8fd80edf08f30d02fa24634", URLs: []string{
		hf + "PP-OCRv6_small_rec_onnx/resolve/b8f84f0b80c529de40b4fbb3544b84fa7233a513/inference.onnx",
		ms + "PP-OCRv6_small_rec_onnx/resolve/ba215b1cc49d9ed4459d161b96778e8643fe0c1f/inference.onnx"}},
}

// wheel is a runtime library inside a wheel of onnxruntime 1.32.0.
func wheel(path string, off, packed, size int64, sum string) File {
	f := File{Name: RuntimeFile, Off: off, Packed: packed, Size: size, SHA256: sum}
	for _, p := range pypi {
		f.URLs = append(f.URLs, p+path)
	}
	return f
}

var runtimes = map[string]File{
	"windows/amd64": wheel("6f/ee/a776ccc71ba54de3739c20c7c815d9695c55db1d08e2b3c621452676c23f/onnxruntime-1.32.0-cp313-cp313-win_amd64.whl",
		48468, 7665416, 22668600, "bf0927ca8efb68ad67f6cad3851641dc78e21a687a3fd959ae262d3252e9fa0a"),
	"linux/amd64": wheel("92/74/1f7c51522822e93aa91f633ebcd75688e2deebeca5901b2e6da8a8c5ad7c/onnxruntime-1.32.0-cp313-cp313-manylinux_2_28_x86_64.whl",
		47903, 13162360, 34824680, "6c1585d1bbf45b0712ea4a21b705c5fcb4ba04ff2e30f1fbf81a49faf658638f"),
	"darwin/arm64": wheel("f1/0c/97eb4ac42266545d7630e8231f8cc969f5c3f144d2ee6cb568ef45f81360/onnxruntime-1.32.0-cp313-cp313-macosx_14_0_arm64.whl",
		193829, 9802383, 35272344, "fa585fabbea65b823b9a8f7e27d46aee3989d1be7e36b528203d3a1fd613aae7"),
}

// Files is the component for a system ("windows/amd64"), or nil where there is none.
func Files(system string) []File {
	rt, ok := runtimes[system]
	if !ok {
		return nil
	}
	return append([]File{rt}, models...)
}

// Present reports whether dir holds every file at its pinned size. The bytes were checked
// when they were downloaded.
func Present(dir string, files []File) bool {
	for _, f := range files {
		if fi, err := os.Stat(filepath.Join(dir, f.Name)); err != nil || !fi.Mode().IsRegular() || fi.Size() != f.Size {
			return false
		}
	}
	return len(files) > 0
}
