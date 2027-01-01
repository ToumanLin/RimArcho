//go:build !windows && !(linux && amd64) && !(darwin && arm64)

package imgtext

import "errors"

type ort struct{}

func openRuntime(string, int) (*ort, error) {
	return nil, errors.New("no ONNX Runtime for this system")
}
func (*ort) model(string) (net, error) { return nil, errors.New("no ONNX Runtime for this system") }
func (*ort) close()                    {}
