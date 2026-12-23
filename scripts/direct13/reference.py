"""Prepare a fresh reference from two public HTTPS resolvers and GitHub Meta. No account."""
import ipaddress
import json
import sys
import urllib.request

SITES = ["github.com", "api.github.com", "raw.githubusercontent.com",
         "www.loverslab.com", "feedback.zixianz.com"]
ORIGINS = ["https://cloudflare-dns.com/dns-query", "https://dns.google/resolve"]


def get(url):
    request = urllib.request.Request(url, headers={
        "Accept": "application/dns-json" if "?" in url else "application/json",
        "User-Agent": "RimArcho-Transport-Research/1"})
    with urllib.request.build_opener(urllib.request.ProxyHandler({})).open(request, timeout=6) as f:
        return json.load(f)


def lookup(name, url):
    ips, records, config = [], [], ""
    for kind in ["A", "65"]:
        data = get(url+"?name="+name+"&type="+kind)
        if data["Status"] != 0:
            raise ValueError("resolver error")
        for answer in data.get("Answer", []):
            if answer["name"].rstrip(".") != name:
                continue
            value = answer["data"]
            if answer["type"] == 1 and ipaddress.ip_address(value).is_global:
                ips.append(value)
            if answer["type"] == 65:
                records.append(value)
                for part in value.split():
                    if part.startswith("ech="):
                        config = part[4:].strip('"')
    return ips, records, config


def reference():
    meta = get("https://api.github.com/meta")
    out = {}
    for name in SITES:
        ips, rr, config = [], [], ""
        for url in ORIGINS:
            try:
                addresses, records, ech = lookup(name, url)
                ips.extend(ip for ip in addresses if ip not in ips)
                rr.extend(records)
                config = ech or config
            except (OSError, ValueError) as exc:
                print(name, url, type(exc).__name__, file=sys.stderr)
        if not ips:
            raise ValueError("no trusted reference: "+name)
        key = {"github.com": "web", "api.github.com": "api"}.get(name)
        out[name] = dict(ips=ips, ech=config, h3=any("h3" in x for x in rr),
                         rr=rr, ranges=meta.get(key, []))
    return out


if __name__ == "__main__":
    print(json.dumps(reference()))
