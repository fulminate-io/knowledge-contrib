// SPDX-License-Identifier: Apache-2.0

package lokiapi

import (
	"strings"
	"testing"
)

// TestAnAddressCarryingCredentialsIsRefusedWithoutEchoingThem: a Loki address
// with a user and password is refused, naming LOKI_USERNAME and LOKI_PASSWORD
// and showing the address with its password redacted, and an address that does
// not parse is refused without printing the password it carries.
func TestAnAddressCarryingCredentialsIsRefusedWithoutEchoingThem(t *testing.T) {
	const password = "s3cr3t-pass"
	_, err := NormalizeAddress("http://alice:" + password + "@127.0.0.1:9")
	if err == nil {
		t.Fatal("an address carrying a user and password was accepted")
	}
	for _, want := range []string{EnvUsername, EnvPassword, "http://alice:xxxxx@127.0.0.1:9"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the refusal does not carry %q: %v", want, err)
		}
	}
	for _, address := range []string{
		"http://alice:" + password + "@127.0.0.1:9",
		"http://alice:" + password + "@[::1",
	} {
		_, err := NormalizeAddress(address)
		if err == nil {
			t.Errorf("NormalizeAddress(%q) was accepted", address)
			continue
		}
		if strings.Contains(err.Error(), password) {
			t.Errorf("the refusal of %q prints the password: %v", address, err)
		}
	}
}

// TestTheProxyURLMessagesNeverPrintItsCredentials: each refusal of
// LOKI_HTTP_PROXY_URL names the variable and never prints the password the
// value carries, whether the value does not parse or names no host.
func TestTheProxyURLMessagesNeverPrintItsCredentials(t *testing.T) {
	const password = "pr0xy-pass"
	for _, value := range []string{
		"http://bob:" + password + "@proxy:bad-port",
		"http://bob:" + password + "@",
	} {
		_, err := NewClient("http://loki.example:3100", mustSettings(t, map[string]string{EnvHTTPProxyURL: value}))
		if err == nil {
			t.Errorf("%s=%q was accepted", EnvHTTPProxyURL, value)
			continue
		}
		if !strings.Contains(err.Error(), EnvHTTPProxyURL) {
			t.Errorf("the refusal of %q does not name %s: %v", value, EnvHTTPProxyURL, err)
		}
		if strings.Contains(err.Error(), password) {
			t.Errorf("the refusal of %q prints the password: %v", value, err)
		}
	}
}
