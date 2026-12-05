// SPDX-License-Identifier: Apache-2.0

//go:build go1.27

// Package sdktls hands the TLS profile to the SDK clients this collector
// builds, through the SDK's own hook: the transport of Azure's client options.
package sdktls

import (
	"net/http"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"
)

// Azure returns Azure client options whose requests go through
// http.DefaultTransport, which tlsprofile.Apply dials on the profile, instead
// of the Azure SDK's own transport.
func Azure() policy.ClientOptions {
	return policy.ClientOptions{Transport: &http.Client{Transport: http.DefaultTransport}}
}
