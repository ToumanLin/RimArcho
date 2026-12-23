//go:build direct13

package feedback

import (
	"net/http"

	"github.com/ToumanLin/RimArcho/internal/netcfg"
)

// Direct13Transport is available only to the standalone lab build.
func Direct13Transport(host, peer, leg string, ech []byte) (http.RoundTripper, func()) {
	if leg == "quic" || leg == "quic-ech" || leg == "quic-noise" {
		t := h3Direct(host, peer, ech)
		if leg == "quic-noise" {
			t.Dial = h3Noise(peer)
		}
		return t, func() { t.Close() }
	}
	c := tlsFor(host, ech)
	if leg == "nosni" {
		c = (githubTarget{host: host}).noSNI(peer)
		c.MinVersion = tlsFor(host, nil).MinVersion
	}
	cut := map[string]netcfg.HelloCut{"split": netcfg.CutRecordsWrites, "record1": netcfg.CutRecords, "seg": netcfg.CutWrites}[leg]
	t := netcfg.StudyTCP(c, peer, "", host, cut)
	return t, t.CloseIdleConnections
}
func Direct13Raw() (string, string) { return githubFile.path, githubFile.sum }
