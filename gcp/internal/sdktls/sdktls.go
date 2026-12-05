// SPDX-License-Identifier: Apache-2.0

//go:build go1.27

// Package sdktls hands the TLS profile to the SDK clients this collector
// builds, through the SDK's own hook: a Google Cloud gRPC dial option.
package sdktls

import (
	"google.golang.org/api/option"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient/tlsprofile"
)

// Google returns the client option that dials a Google Cloud client's gRPC
// connections on tlsprofile.External(). A client that speaks HTTP instead
// clones http.DefaultTransport, which tlsprofile.Apply dials on the profile.
func Google() option.ClientOption {
	return option.WithGRPCDialOption(grpc.WithTransportCredentials(credentials.NewTLS(tlsprofile.External())))
}
