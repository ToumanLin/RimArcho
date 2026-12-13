package view

import "regexp"

// Can it run's card text (needs.go, evidence.go): the sections, the evidence chips, each
// item's bold line and its explanation (16 §2.4, §5).
func init() {
	interfaceFormats = append(interfaceFormats,
		interfaceFormat{"No usable installed copy of missing package %s", regexp.MustCompile(`^no usable installed copy for missing package (.+)$`)},
		interfaceFormat{"The installed copy of %s is no longer available", regexp.MustCompile(`^installed copy for (.+) is no longer available$`)},
	)

}
