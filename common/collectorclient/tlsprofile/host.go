// SPDX-License-Identifier: Apache-2.0

//go:build go1.27

package tlsprofile

import (
	"net/url"
	"strings"
)

// UserNamed reports whether base, a URL a user or operator set, names a host
// other than the hosts of own, the provider's own URLs. It is false for a base
// with no host, an empty one among them, and for a base naming one of own's
// hosts however it is written: in any letter case, with a trailing dot, with
// a port, a path or userinfo, or with spaces around it.
func UserNamed(base string, own ...string) bool {
	b := urlHost(base)
	if b == "" {
		return false
	}
	for _, o := range own {
		if urlHost(o) == b {
			return false
		}
	}
	return true
}

// urlHost returns the host of raw, lowercased and without a trailing dot, or
// "" when raw does not parse as a URL with a host.
func urlHost(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return ""
	}
	return strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
}
