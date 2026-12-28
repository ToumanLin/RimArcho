// Only Worker edge metadata, never forwarded headers or client-supplied fields.
export function edgeNetwork(cf) {
  const country = /^[A-Z]{2}$/.test(cf?.country ?? "") ? cf.country : "XX";
  const region = country === "CN" && /^[A-Z0-9]{1,3}$/.test(cf.regionCode ?? "") ? cf.regionCode : "-";
  const asn = Number.isInteger(cf?.asn) && cf.asn > 0 && cf.asn <= 4294967295 ? cf.asn : 0;
  return [country, region, asn];
}
