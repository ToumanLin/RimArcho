package view

import "strings"

var selfUpdateErrors = []string{
	"Development builds are not updated. Build or download a release.",
	"RimArcho %s is the newest known version. Check for updates first.",
	"Can't write to the program folder %s. Download the new version from %s.",
	"Download failed. Nothing was changed: %w",
	"The release zip cannot be used. Nothing was changed: %w",
	"Stopped while waiting for the other RimArcho to close. Nothing was changed (the download is kept): %w",
	"Couldn't replace the program files, and some could not be put back. They are in %s; the next start puts them back: %w",
	"Couldn't replace the program files. RimArcho %s is unchanged: %w",
	"The new program did not start (%s), and restoring RimArcho %s failed: %w. The old files are in %s.",
	"The new program did not start, so RimArcho %s was restored: %w",
	"The downloaded RimArcho %s does not match its checksum. Nothing was changed.",
	"The downloaded release archive is %s, but the release says %s",
	"Another RimArcho is already installing the update",
	"Can't check for updates: %w",
	"GitHub release lookup failed (%s)",
}

func init() {

	for _, key := range selfUpdateErrors {
		if strings.Contains(key, "%") {
			interfaceFormats = append(interfaceFormats, interfaceFormatFor(key))
		}
	}
}
