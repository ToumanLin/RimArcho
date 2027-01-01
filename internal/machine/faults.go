package machine

// Faults are a process's page faults so far: memory it touched that was not in its working
// set.
type Faults struct {
	All  int64
	Hard int64 // of All, those read from the disk: paged out memory, or a mapped file's
}

// PageFaults are this process's; ok is false when the system does not say.
func PageFaults() (f Faults, ok bool) { return pageFaults() }
