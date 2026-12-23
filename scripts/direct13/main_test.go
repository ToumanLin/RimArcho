//go:build direct13

package main

import "testing"

func TestOrigins(t *testing.T) {
	h := hints{IPs: []string{"104.26.0.96", "127.0.0.1"}, Ranges: []string{"20.247.166.64/28"}}
	if !allowed(lab, "104.26.0.96", h) || allowed(lab, "127.0.0.1", h) || allowed(lab, "199.59.149.205", h) || !allowed("github.com", "20.247.166.64", h) || allowed(rawHost, "20.247.166.64", h) {
		t.Fatal("peer policy")
	}
}
func TestContent(t *testing.T) {
	for _, c := range []struct {
		site       string
		code       int
		body, want string
	}{
		{lab, 200, "<html>LoversLab", "prefix-ok"},
		{lab, 200, "<html><title>Just a moment... LoversLab", "challenge"},
		{lab, 403, "<html>LoversLab", "status"},
		{"github.com", 200, "<html>sign in", "invalid"},
		{rawHost, 206, "no", "invalid"},
		{"api.github.com", 200, `{"full_name":"ToumanLin/RimArcho"}`, "ok"},
		{control, 200, `{"ok":false}`, "invalid"},
	} {
		if r := verdict(c.site, c.code, []byte(c.body), false); r != c.want {
			t.Error(c, r)
		}
	}
	if verdict(lab, 200, []byte("<html>LoversLab"), true) != "challenge" {
		t.Fatal("challenge")
	}
}
