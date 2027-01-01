package app_test

import (
	"fmt"

	"golang.org/x/sys/windows"
)

const loweredPriority = "below normal"

// normalPriority is what a check is raised to, whatever it was started with.
const normalPriority = "normal"

// processPriority names this process's priority class.
func processPriority() string {
	c, err := windows.GetPriorityClass(windows.CurrentProcess())
	switch {
	case err != nil:
		return err.Error()
	case c == windows.BELOW_NORMAL_PRIORITY_CLASS:
		return "below normal"
	case c == windows.NORMAL_PRIORITY_CLASS:
		return "normal"
	}
	return fmt.Sprintf("class %#x", c)
}
