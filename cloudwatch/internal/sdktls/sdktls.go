// SPDX-License-Identifier: Apache-2.0

//go:build go1.27

// Package sdktls hands the TLS profile to the SDK clients this collector
// builds, through the SDK's own hook: AWS's HTTP client.
package sdktls

import (
	"net/http"

	awshttp "github.com/aws/aws-sdk-go-v2/aws/transport/http"
	"github.com/aws/aws-sdk-go-v2/config"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient/tlsprofile"
)

// AWS returns the config option that sends an AWS client's requests through
// the SDK's own buildable HTTP client with tlsprofile.External() as its TLS
// configuration.
func AWS() config.LoadOptionsFunc {
	return config.WithHTTPClient(awshttp.NewBuildableClient().WithTransportOptions(func(t *http.Transport) {
		t.TLSClientConfig = tlsprofile.External()
	}))
}
