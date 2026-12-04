package analytics

// Client classes stored in analytics_events.client_class.
const (
	ClientClassBrowser    = "browser"
	ClientClassDataCenter = "data_center"
)

// dataCenterASNs lists autonomous system numbers (ASNs) operated by
// cloud-hosting providers. An event whose Worker-reported ASN is listed here is
// stored with client_class = data_center. Each entry cites the PeeringDB
// network record read on 2026-10-24, unless the entry states another read date.
//
// Deliberately not listed: Cloudflare (13335), Akamai CDN (20940, 16625) and
// Fastly (54113), because iCloud Private Relay egress uses them; and Google
// (15169), which carries ordinary Google user traffic.
var dataCenterASNs = map[uint32]string{
	// Amazon AWS. https://www.peeringdb.com/api/net?asn=16509 (PeeringDB network 1418, "Amazon.com").
	16509: "Amazon AWS",
	// Amazon AWS. https://www.peeringdb.com/api/net?asn=14618 (PeeringDB network 28723, "Amazon AES").
	14618: "Amazon AWS",
	// Google Cloud. https://www.peeringdb.com/api/net?asn=396982 (PeeringDB network 30878, "Google Cloud").
	396982: "Google Cloud",
	// Microsoft (including Azure). https://www.peeringdb.com/api/net?asn=8075 (PeeringDB network 694, "Microsoft").
	8075: "Microsoft",
	// DigitalOcean. https://www.peeringdb.com/api/net?asn=14061 (PeeringDB network 6494, "DigitalOcean").
	14061: "DigitalOcean",
	// OVHcloud. https://www.peeringdb.com/api/net?asn=16276 (PeeringDB network 1264, "OVHcloud").
	16276: "OVHcloud",
	// Hetzner. https://www.peeringdb.com/api/net?asn=24940 (PeeringDB network 1766, "Hetzner Online").
	24940: "Hetzner",
	// Linode (Akamai Connected Cloud). https://www.peeringdb.com/api/net?asn=63949 (PeeringDB network 8182, "Linode AS63949").
	63949: "Linode",
	// Vultr. https://www.peeringdb.com/api/net?asn=20473 (PeeringDB network 813, "The Constant Company", website vultr.com).
	20473: "Vultr",
	// Oracle Cloud. https://www.peeringdb.com/api/net?asn=31898 (PeeringDB network 1905, "Oracle Cloud Infrastructure").
	31898: "Oracle Cloud",
	// Alibaba Cloud. https://www.peeringdb.com/api/net?asn=45102 (PeeringDB network 6824, "Alibaba").
	45102: "Alibaba",
	// Contabo. https://www.peeringdb.com/api/net?asn=51167 (PeeringDB network 9171, "Contabo").
	51167: "Contabo",
	// Tencent Cloud. https://www.peeringdb.com/api/net?asn=132203 (PeeringDB network 5005, "Tencent Global", read 2026-11-02).
	132203: "Tencent Cloud",
}

// ClientClassForASN returns client_class for an optional ASN hint. A nil ASN
// (absent or malformed hint) is classified as browser.
func ClientClassForASN(asn *uint32) string {
	if asn != nil {
		if _, ok := dataCenterASNs[*asn]; ok {
			return ClientClassDataCenter
		}
	}
	return ClientClassBrowser
}
