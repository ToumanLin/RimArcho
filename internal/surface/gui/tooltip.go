//go:build windows || cgo

package gui

// HideTooltip takes away a native tooltip the page's title attributes left drawn: the page
// calls it when it changes screen. Only the Linux window has one to hide (webkit_linux.go).
func (s *API) HideTooltip() {
	if tooltipHide != nil {
		tooltipHide()
	}
}

// tooltipHide is set once the Linux window is up (hideTooltips).
var tooltipHide func()
