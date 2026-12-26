package geoip

import (
	"errors"
	"net"

	"github.com/oschwald/geoip2-golang"
)

var ErrUnknownCountry = errors.New("geoip: could not resolve country for IP")

// Resolver resolves an IP address to its ISO 3166-1 alpha-2 country code.
type Resolver struct {
	db *geoip2.Reader
}

// NewResolver opens the GeoLite2-Country .mmdb database at dbPath.
// The caller is responsible for closing the resolver when done.
func NewResolver(dbPath string) (*Resolver, error) {
	db, err := geoip2.Open(dbPath)
	if err != nil {
		return nil, err
	}
	return &Resolver{db: db}, nil
}

// CountryCode returns the ISO 3166-1 alpha-2 country code for the given IP string.
// Returns ErrUnknownCountry if the IP is private, unroutable, or not in the database.
func (r *Resolver) CountryCode(ipStr string) (string, error) {
	ip := net.ParseIP(ipStr)
	if ip == nil {
		return "", ErrUnknownCountry
	}

	record, err := r.db.Country(ip)
	if err != nil {
		return "", ErrUnknownCountry
	}

	code := record.Country.IsoCode // isocode is the ISO 3166-1 alpha-2 country code e.g. "US", "DE", "FR"
	if code == "" {
		return "", ErrUnknownCountry
	}

	return code, nil
}

func (r *Resolver) Close() error {
	return r.db.Close()
}
