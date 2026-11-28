package machine

func Read() Memory { return readMemoryAt("/proc") }

// TotalRAM is the computer's physical memory in bytes (0: unknown).
func TotalRAM() int64 { return Read().TotalRAM }
