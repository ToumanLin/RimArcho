package main

import (
	"fmt"
	"net"

	"github.com/oschwald/maxminddb-golang"
)

// Only local lookups. Never forward an address, city, coordinates or free-form organisation.
type researchGeo struct{ city, asn *maxminddb.Reader }

func openResearchGeo(city, asn string) (*researchGeo, error) {
	g := &researchGeo{}
	var err error
	if city != "" {
		g.city, err = maxminddb.Open(city)
	}
	if err == nil && asn != "" {
		g.asn, err = maxminddb.Open(asn)
	}
	if err != nil {
		g.close()
		return nil, err
	}
	return g, nil
}
func (g *researchGeo) close() {
	if g.city != nil {
		g.city.Close()
	}
	if g.asn != nil {
		g.asn.Close()
	}
}
func (g *researchGeo) lookup(remote string) string {
	host, _, _ := net.SplitHostPort(remote)
	ip := net.ParseIP(host)
	if g == nil || ip == nil {
		return "//0"
	}
	type code struct {
		ISO string `maxminddb:"iso_code"`
	}
	var loc struct {
		Country      code   `maxminddb:"country"`
		Subdivisions []code `maxminddb:"subdivisions"`
	}
	var org struct {
		ASN uint32 `maxminddb:"autonomous_system_number"`
	}
	var country, region string
	if g.city != nil && g.city.Lookup(ip, &loc) == nil {
		country = loc.Country.ISO
		if len(loc.Subdivisions) > 0 {
			region = loc.Subdivisions[0].ISO
		}
	}
	var asn uint32
	if g.asn != nil && g.asn.Lookup(ip, &org) == nil {
		asn = org.ASN
	}
	return fmt.Sprintf("%s/%s/%d", country, region, asn)
}
