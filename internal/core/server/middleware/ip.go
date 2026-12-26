package middleware

import (
	"net"
	"strings"

	"github.com/gofiber/fiber/v3"
)

const ipLocalsKey = "client_ip"

// cloudflareRanges holds Cloudflare's published edge IP ranges.
// Source: https://www.cloudflare.com/ips/ — update when Cloudflare publishes changes.
// Only requests whose real socket IP falls in one of these ranges may have
// CF-Connecting-IP trusted; all others get the raw socket address.
var cloudflareRanges []*net.IPNet

func init() {
	cidrs := []string{
		// IPv4
		"173.245.48.0/20",
		"103.21.244.0/22",
		"103.22.200.0/22",
		"103.31.4.0/22",
		"141.101.64.0/18",
		"108.162.192.0/18",
		"190.93.240.0/20",
		"188.114.96.0/20",
		"197.234.240.0/22",
		"198.41.128.0/17",
		"162.158.0.0/15",
		"104.16.0.0/13",
		"104.24.0.0/14",
		"172.64.0.0/13",
		"131.0.72.0/22",
		// IPv6
		"2400:cb00::/32",
		"2606:4700::/32",
		"2803:f800::/32",
		"2405:b500::/32",
		"2405:8100::/32",
		"2a06:98c0::/29",
		"2c0f:f248::/32",
	}
	for _, cidr := range cidrs {
		_, block, err := net.ParseCIDR(cidr)
		if err == nil {
			cloudflareRanges = append(cloudflareRanges, block)
		}
	}
}

// isCloudflareIP reports whether ip is a known Cloudflare edge address.
func isCloudflareIP(ip string) bool {
	parsed := net.ParseIP(ip)
	if parsed == nil {
		return false
	}
	for _, block := range cloudflareRanges {
		if block.Contains(parsed) {
			return true
		}
	}
	return false
}

// ExtractIP reads the real client IP and stores it in Locals.
//
// Source priority:
//  1. CF-Connecting-IP — trusted only when the real socket IP is a known
//     Cloudflare edge address. This closes the attack where someone hits the
//     origin directly and forges CF-Connecting-IP to spoof any IP they like.
//  2. c.IP() — the raw TCP socket address; always used as fallback and as the
//     Cloudflare origin-check source.
//
// X-Forwarded-For is intentionally NOT trusted: it is fully client-controlled
// and would allow bypassing session IP-pinning.
func ExtractIP(c fiber.Ctx) error {
	socketIP := c.IP()

	ip := socketIP
	if cfIP := c.Get("CF-Connecting-IP"); cfIP != "" && isCloudflareIP(socketIP) {
		ip = strings.TrimSpace(strings.Split(cfIP, ",")[0])
	}

	c.Locals(ipLocalsKey, string([]byte(ip)))
	return c.Next()
}

func GetIP(c fiber.Ctx) string {
	ip, _ := c.Locals(ipLocalsKey).(string)
	return ip
}
