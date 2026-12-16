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
		ISO   string `maxminddb:"iso_code"`
		Names struct {
			English string `maxminddb:"en"`
		} `maxminddb:"names"`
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
			region = provinceCode(country, loc.Subdivisions[0].ISO, loc.Subdivisions[0].Names.English)
		}
	}
	var asn uint32
	if g.asn != nil && g.asn.Lookup(ip, &org) == nil {
		asn = org.ASN
	}
	return fmt.Sprintf("%s/%s/%d", country, region, asn)
}

// DB-IP City Lite supplies names instead of subdivision codes. Emit only a known
// ISO 3166-2 suffix, never a free-form place name.
func provinceCode(country, iso, name string) string {
	if iso != "" || country != "CN" {
		return iso
	}
	return map[string]string{
		"Anhui": "AH", "Beijing": "BJ", "Chongqing": "CQ", "Fujian": "FJ", "Gansu": "GS",
		"Guangdong": "GD", "Guangxi": "GX", "Guangxi Zhuang Autonomous Region": "GX", "Guizhou": "GZ",
		"Hainan": "HI", "Hebei": "HE", "Heilongjiang": "HL", "Henan": "HA", "Hubei": "HB", "Hunan": "HN",
		"Inner Mongolia": "NM", "Inner Mongolia Autonomous Region": "NM", "Nei Mongol": "NM",
		"Jiangsu": "JS", "Jiangxi": "JX", "Jilin": "JL", "Liaoning": "LN", "Ningxia": "NX",
		"Ningxia Hui Autonomous Region": "NX", "Qinghai": "QH", "Shaanxi": "SN", "Shandong": "SD",
		"Shanghai": "SH", "Shanxi": "SX", "Sichuan": "SC", "Tianjin": "TJ", "Tibet": "XZ", "Xizang": "XZ",
		"Xinjiang": "XJ", "Xinjiang Uyghur Autonomous Region": "XJ", "Yunnan": "YN", "Zhejiang": "ZJ",
	}[name]
}
