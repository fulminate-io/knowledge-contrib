// SPDX-License-Identifier: Apache-2.0

package awswalk

import (
	"cmp"
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient"
)

// params_test.go — THE SELECTORS, observed to be HONORED rather than merely
// accepted.
//
// A defaulting bug here ships green and stays invisible: every node still carries
// a plausible region, every edge still resolves, and only a live account against
// a second region would show that the collect walked the wrong one. So each arm
// asserts on the REGION THE CLIENTS WERE BUILT FOR and on the region stamped into
// the emitted nodes, never on the absence of an error.

// TestParams_TheStampedRegionIsTheRegionTheClientsWereBuiltFor walks the
// fixture account once per row and requires the clients to be built for the
// row's region and every vpc node to carry that region, in its metadata and in
// its id. A named region is honored; with none, the credential chain's own
// default is walked, which is the control for the first row (a collector that
// always walked eu-west-1 would pass it); and when the config resolves a region
// other than the one requested, the stamp follows the config, because the
// service clients are built from it and the graph must not describe a region
// the walk never visited.
func TestParams_TheStampedRegionIsTheRegionTheClientsWereBuiltFor(t *testing.T) {
	for _, tc := range []struct {
		name    string
		params  Params
		resolve func(requested string) string
		want    string
	}{
		{
			name:    "region selector honored",
			params:  Params{Region: "eu-west-1"},
			resolve: func(requested string) string { return cmp.Or(requested, fixtureRegion) },
			want:    "eu-west-1",
		},
		{
			name:    "no region selector",
			resolve: func(requested string) string { return cmp.Or(requested, "ap-south-1") },
			want:    "ap-south-1",
		},
		{
			name:    "config resolves another region",
			params:  Params{Region: "eu-west-1"},
			resolve: func(string) string { return "sa-east-1" },
			want:    "sa-east-1",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var built string
			c := &Collector{
				loadConfig: func(_ context.Context, region string) (aws.Config, error) {
					built = tc.resolve(region)
					return aws.Config{Region: built}, nil
				},
				newClients: func(aws.Config) *Clients { return fixtureClients() },
				identity:   func(context.Context, aws.Config) (string, error) { return fixtureAccount, nil },
			}
			res, err := c.Walk(context.Background(), "acct", tc.params, collectorclient.ForeignContext{})
			if err != nil {
				t.Fatalf("walk: %v", err)
			}
			if built != tc.want {
				t.Errorf("the clients were built for region %q, want %q", built, tc.want)
			}
			vpcs := nodesOfType(res, ResourceTypeVPC)
			if len(vpcs) == 0 {
				t.Fatal("no vpc node was emitted, so the region assertions below would pass on nothing")
			}
			for _, n := range vpcs {
				if n.Metadata[MetaRegion] != built {
					t.Errorf("node %s is stamped with region %q while the clients were built for %q; the stamp and "+
						"the walk must be one value", n.ID, n.Metadata[MetaRegion], built)
				}
				if !strings.Contains(n.ID, ":"+built+":") {
					t.Errorf("node id %s does not carry the walked region %q", n.ID, built)
				}
			}
		})
	}
}

// TestParams_TheAccountSelectorMustMatchTheCredential: this collector assumes
// no role, so a collect naming an account the credential does not resolve to is
// refused naming both accounts, and one naming the account it does resolve to
// proceeds, which is the control for the refusal.
func TestParams_TheAccountSelectorMustMatchTheCredential(t *testing.T) {
	t.Run("mismatch", func(t *testing.T) {
		_, err := newTestCollector(fixtureClients()).Walk(context.Background(), "acct",
			Params{Account: "999999999999"}, collectorclient.ForeignContext{})
		if err == nil {
			t.Fatal("a collect naming an account the credential does not resolve to must be REFUSED; this collector " +
				"assumes no role, so walking the other account would produce a graph that looks entirely correct " +
				"and describes the wrong account")
		}
		if !strings.Contains(err.Error(), "999999999999") || !strings.Contains(err.Error(), fixtureAccount) {
			t.Errorf("the refusal must name BOTH the requested and the resolved account; got %v", err)
		}
	})
	t.Run("match", func(t *testing.T) {
		res := runWalk(t, fixtureClients(), Params{Account: fixtureAccount})
		if len(res.Nodes) == 0 {
			t.Fatal("a collect naming the account the credential DOES resolve to must proceed")
		}
	})
}

// TestParams_MalformedSelectorsAreRefusedBeforeAnyAPICall covers the bad-input
// rule: a selector this collector cannot honor errors, naming the field, and
// costs no round trip.
func TestParams_MalformedSelectorsAreRefusedBeforeAnyAPICall(t *testing.T) {
	cases := []struct {
		name   string
		params Params
		want   string
	}{
		{name: "a region that is not a region name", params: Params{Region: "US-East-1"}, want: "params.region"},
		{name: "a region with no separators", params: Params{Region: "useast1"}, want: "params.region"},
		{name: "a region that is punctuation", params: Params{Region: "-----"}, want: "params.region"},
		{name: "an account that is not twelve digits", params: Params{Account: "12345"}, want: "params.account"},
		{name: "an account with a letter in it", params: Params{Account: "12345678901x"}, want: "params.account"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// THE CONFIG SEAM PANICS, which is how this asserts "before any API
			// call": a collector that validated after resolving credentials would
			// reach it.
			c := &Collector{
				loadConfig: func(context.Context, string) (aws.Config, error) {
					t.Fatal("params were validated AFTER the credential chain was resolved; a caller error " +
						"must cost no round trip")
					return aws.Config{}, nil
				},
			}
			_, err := c.Walk(context.Background(), "acct", tc.params, collectorclient.ForeignContext{})
			if err == nil {
				t.Fatalf("%s must be refused", tc.name)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("the refusal must name the field; want %q in %v", tc.want, err)
			}
		})
	}
}

// TestParams_WellFormedSelectorsAreAdmitted is the known positive for the
// refusals above: without it they are satisfied by a validator that refuses
// everything.
func TestParams_WellFormedSelectorsAreAdmitted(t *testing.T) {
	for _, region := range []string{"us-east-1", "eu-west-3", "ap-southeast-2", "us-gov-west-1", "cn-north-1"} {
		if err := (Params{Region: region}).validate(); err != nil {
			t.Errorf("region %q must be admitted: %v", region, err)
		}
	}
	if err := (Params{Account: "123456789012"}).validate(); err != nil {
		t.Errorf("a twelve-digit account must be admitted: %v", err)
	}
	if err := (Params{}).validate(); err != nil {
		t.Errorf("empty params must be admitted; the collect that carries none is the ordinary case: %v", err)
	}
}

// TestParams_TheRealConfigLoaderReceivesTheRegion closes the one line the seam
// hides.
//
// Every other region assertion in this file replaces the config loader, so none
// of them exercises the production closure that turns params.Region into a
// config.WithRegion option — and the mutation battery found exactly that: with
// the option dropped, every other test stayed green. This drives the REAL loader.
//
// IT NEEDS NO CREDENTIAL AND NO NETWORK. LoadDefaultConfig resolves credentials
// LAZILY, so a config resolves fine with none; the instance metadata service is
// disabled explicitly so the call cannot dial anything, and the environment is
// scrubbed of the region variables so the only region in play is the one passed.
func TestParams_TheRealConfigLoaderReceivesTheRegion(t *testing.T) {
	t.Setenv("AWS_EC2_METADATA_DISABLED", "true")
	t.Setenv("AWS_REGION", "")
	t.Setenv("AWS_DEFAULT_REGION", "")
	t.Setenv("AWS_PROFILE", "")
	t.Setenv("AWS_CONFIG_FILE", filepath.Join(t.TempDir(), "no-such-config"))
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", filepath.Join(t.TempDir(), "no-such-credentials"))

	// NO loadConfig OVERRIDE: this is the production closure.
	c := &Collector{}

	cfg, err := c.resolveConfig(context.Background(), "eu-north-1")
	if err != nil {
		t.Fatalf("resolving a config for a named region must succeed with no credential: %v", err)
	}
	if cfg.Region != "eu-north-1" {
		t.Errorf("the resolved config carries region %q; the collect's region selector must reach the config "+
			"loader, because the SERVICE CLIENTS are built from this value", cfg.Region)
	}

	// THE SAME-RUN CONTROL: with no region named, the loader resolves whatever the
	// scrubbed environment gives it, which is nothing. Without this the assertion
	// above is satisfied by a loader that hardcoded eu-north-1.
	empty, err := c.resolveConfig(context.Background(), "")
	if err != nil {
		t.Fatalf("resolving a config with no region must succeed: %v", err)
	}
	if empty.Region == "eu-north-1" {
		t.Error("a config resolved with NO region carries the previous call's region; the loader is not reading " +
			"the argument")
	}
}
