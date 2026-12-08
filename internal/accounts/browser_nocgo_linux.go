//go:build linux && !cgo

package accounts

// The Linux login window is GTK and WebKitGTK, which only rimarcho (RimArcho's Linux window,
// built with cgo for Wails, 17 §1 D7) carries; archo without them says so.
func (s *Session) login(check bool) error {
	return helperFailure("the login window needs rimarcho, RimArcho's Linux window", 0)
}
