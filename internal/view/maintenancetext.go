package view

func init() {

	for _, key := range []string{
		"database compacted: freed %s (now %s)",
		"database maintenance: would remove %d old file records and compact the database",
		"Can't compact the database: game %s is running (pid %d). Close the game first.",
		"Can't compact the database: it needs %s of free disk space",
	} {
		interfaceFormats = append(interfaceFormats, interfaceFormatFor(key))
	}
}
