// SPDX-License-Identifier: Apache-2.0

package glclients

import (
	"net/http"
	"testing"
)

func TestHTTPClientKeepsGitLabComStrictHoweverItIsSpelled(t *testing.T) {
	def, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		t.Fatalf("http.DefaultTransport is %T", http.DefaultTransport)
	}
	for _, base := range []string{"", DefaultBaseURL, "https://gitlab.com", "https://GITLAB.COM/", "https://gitlab.com:443/",
		"https://gitlab.com./", "https://u@gitlab.com/", "HTTPS://gitlab.com/", " https://gitlab.com/", "https://gitlab.com/api/v4"} {
		if c := httpClient(def, base); c.Transport != def {
			t.Errorf("base %q: the client's transport is not http.DefaultTransport; want the profile alone for gitlab.com", base)
		}
	}
	if c := httpClient(def, "https://gitlab.example.com/"); c.Transport == def {
		t.Error("a self-managed instance's client is on http.DefaultTransport; want the user-host dialer")
	}
}
