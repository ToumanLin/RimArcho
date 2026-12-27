package view

import (
	"errors"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/netcfg"
)

// RSCError is an RSC failure in the player's language. A download that did not finish says
// how much is kept, or, when nothing came, what may help.
func RSCError(err error) string {
	var d *app.ConnectorDownloadError
	switch {
	case !errors.As(err, &d):
		return T(err.Error())
	case errors.Is(err, app.ErrConnectorIntegrity), d.Refused != "":
		return T("RSC did not match this version of RimArcho. The file was rejected.")
	case d.Done > 0 && d.Total > 0:
		return Tf("RSC is not downloaded yet: %s of %s arrived. The next try goes on from there.", SizeText(d.Done), SizeText(d.Total))
	case netcfg.GitHubFallbackOff(d.Err):
		return T("RSC could not be downloaded from GitHub. Turn on Fallback network in Settings, then try again.")
	}
	if d.ManualURL != "" {
		return T("RSC download failed. Place RimArcho.Workshop-win-x64.exe beside RimArcho.exe and try again. See Details for the download link.")
	}
	return T("RSC could not be downloaded. Check the network, then try again.")
}
