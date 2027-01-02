package upgradewin

import "golang.org/x/sys/windows"

// ShowInfo shows a message box and returns when the player closes it.
func ShowInfo(title, text string) {
	t, err := windows.UTF16PtrFromString(text)
	if err != nil {
		return
	}
	c, err := windows.UTF16PtrFromString(title)
	if err != nil {
		return
	}
	windows.MessageBox(0, t, c, windows.MB_OK|windows.MB_ICONINFORMATION|windows.MB_SETFOREGROUND)
}

// Ask shows an error box with Yes and No; yes: the player chose Yes.
func Ask(title, text string) (yes bool) {
	t, err := windows.UTF16PtrFromString(text)
	if err != nil {
		return false
	}
	c, err := windows.UTF16PtrFromString(title)
	if err != nil {
		return false
	}
	const idYes = 6
	r, _ := windows.MessageBox(0, t, c, windows.MB_YESNO|windows.MB_ICONERROR|windows.MB_SETFOREGROUND)
	return r == idYes
}
