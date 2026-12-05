// SPDX-License-Identifier: Apache-2.0

//go:build go1.27

// Package sdktls hands the TLS profile to the SDK clients this collector
// builds, through the SDK's own hook: a client-go REST config's transport.
package sdktls

import (
	"crypto/x509"
	"errors"
	"fmt"
	"net/http"
	"os"
	"sync"

	utilnet "k8s.io/apimachinery/pkg/util/net"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/transport"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient/tlsprofile"
)

// Kube returns a copy of rc whose requests run on a transport of its own,
// with client-go's transport defaults (utilnet.SetTransportDefaults: proxy,
// dialer, handshake timeout, HTTP/2 health checks), tlsprofile.External() as
// its TLS configuration, the CA of rc's CAData or CAFile as RootCAs and rc's
// ServerName and NextProtos, and rc's TLS fields cleared, which is
// what client-go requires of a caller-built transport (k8s.io/client-go
// transport/transport.go New). rc's bearer token and token file stay on the
// copy, where client-go's wrappers send them. It returns err unchanged when err
// is not nil, and an error when rc names client certificates, the insecure
// flag or an exec credential plugin, which client-go cannot apply to a
// caller-built transport.
func Kube(rc *rest.Config, err error) (*rest.Config, error) {
	if err != nil {
		return nil, err
	}
	t := rc.TLSClientConfig
	switch {
	case t.Insecure:
		return nil, errors.New("sdktls: the REST config skips certificate verification")
	case t.CertFile != "" || len(t.CertData) != 0 || t.KeyFile != "" || len(t.KeyData) != 0:
		return nil, errors.New("sdktls: the REST config authenticates with a client certificate")
	case rc.ExecProvider != nil:
		return nil, fmt.Errorf("sdktls: the REST config authenticates through the exec plugin %q", rc.ExecProvider.Command)
	}
	pool, err := kubeCAPool(t)
	if err != nil {
		return nil, err
	}
	cfg := tlsprofile.External()
	cfg.RootCAs = pool
	cfg.ServerName = t.ServerName
	cfg.NextProtos = t.NextProtos
	out := rest.CopyConfig(rc)
	out.TLSClientConfig = rest.TLSClientConfig{}
	out.Transport = utilnet.SetTransportDefaults(&http.Transport{TLSClientConfig: cfg})
	return out, nil
}

// UserHostKube returns a copy of rc, a REST config read from a user's
// kubeconfig, whose requests client-go hands, through WrapTransport, to a
// transport carrying the TLS settings client-go derives from rc (the CA, the
// client certificate of the kubeconfig or of its exec plugin, the insecure
// flag and tls-server-name), rc's proxy and disable-compression, and
// client-go's transport defaults (utilnet.SetTransportDefaults), with its TLS
// connections dialed by tlsprofile.UserHostDialer and a proxied request's on
// those settings over tlsprofile.External(). rc's bearer token, token file or
// exec plugin token rides each request through client-go's wrappers around
// that transport, and rc's own WrapTransport, if any, wraps it. When the
// transport cannot be built (an unreadable CA or key pair, or an exec plugin
// client-go refuses), every request fails with the reason.
func UserHostKube(rc *rest.Config) *rest.Config {
	out := rest.CopyConfig(rc)
	build := sync.OnceValues(func() (*http.Transport, error) { return userHostKubeTransport(rc) })
	prev := rc.WrapTransport
	out.WrapTransport = func(http.RoundTripper) http.RoundTripper {
		rt := builtRoundTripper(build)
		if prev != nil {
			return prev(rt)
		}
		return rt
	}
	return out
}

// builtRoundTripper returns build's transport, or a round tripper failing
// every request with build's error.
func builtRoundTripper(build func() (*http.Transport, error)) http.RoundTripper {
	t, err := build()
	if err != nil {
		return failedRoundTripper{err}
	}
	return t
}

// userHostKubeTransport builds UserHostKube's transport for rc: the TLS
// settings of transport.TLSConfigFor over rc.TransportConfig() set on
// tlsprofile.External(), 25 idle connections kept per host as client-go's own
// transport keeps, and TCP connections dialed through that transport config's
// dial holder when it has one, which is the exec plugin's when rc names one,
// so that the plugin closes them when its certificate rotates.
func userHostKubeTransport(rc *rest.Config) (*http.Transport, error) {
	tc, err := rc.TransportConfig()
	if err != nil {
		return nil, err
	}
	kube, err := transport.TLSConfigFor(tc)
	if err != nil {
		return nil, err
	}
	base := tlsprofile.External()
	if kube != nil {
		base.RootCAs = kube.RootCAs
		base.ServerName = kube.ServerName
		base.GetClientCertificate = kube.GetClientCertificate
		base.InsecureSkipVerify = kube.InsecureSkipVerify //nolint:gosec // G402: set only from the kubeconfig's insecure-skip-tls-verify
	}
	tr := utilnet.SetTransportDefaults(&http.Transport{
		Proxy:               rc.Proxy,
		DisableCompression:  rc.DisableCompression,
		MaxIdleConnsPerHost: 25,
		TLSClientConfig:     base,
	})
	if tc.DialHolder != nil {
		tr.DialContext = tc.DialHolder.Dial
	}
	tr.DialTLSContext = tlsprofile.UserHostDialer(tr, base)
	return tr, nil
}

// kubeCAPool returns the pool of t's CAData, or of the file t.CAFile names,
// or nil when t names no CA.
func kubeCAPool(t rest.TLSClientConfig) (*x509.CertPool, error) {
	ca := t.CAData
	if len(ca) == 0 && t.CAFile != "" {
		var err error
		if ca, err = os.ReadFile(t.CAFile); err != nil {
			return nil, fmt.Errorf("sdktls: read the cluster CA: %w", err)
		}
	}
	if len(ca) == 0 {
		return nil, nil
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(ca) {
		source := "CAData"
		if len(t.CAData) == 0 {
			source = t.CAFile
		}
		return nil, fmt.Errorf("sdktls: the cluster CA (%s) holds no PEM certificate", source)
	}
	return pool, nil
}

// failedRoundTripper fails every request with err.
type failedRoundTripper struct{ err error }

// RoundTrip returns f.err.
func (f failedRoundTripper) RoundTrip(*http.Request) (*http.Response, error) { return nil, f.err }
