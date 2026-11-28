// SPDX-License-Identifier: Apache-2.0

package gcpcontent_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/fulminate-io/knowledge-contrib/gcp/internal/gcpcontent"
)

// gcpcontent_test.go — WHAT KEYS THE STORED CONTENT ACTUALLY CARRIES.
//
// THE INSTRUMENT MATTERS HERE AND THE OBVIOUS ONE IS WORTHLESS. Marshaling a
// value of type T and unmarshaling it back into a T proves nothing about key
// spellings: writer and reader are the same struct tag, so renaming the tag
// renames both sides and the assertion still passes. That round trip was written
// first, mutated, and stayed green — it is an identity check whose subject
// supplies its own answer key.
//
// So the assertion below is against an EXTERNAL expectation: the literal key
// names, written out in the test. A tag that drifts changes the encoded document
// and reds a named case, which is the property that matters, because the stored
// content is read by consumers this module does not compile against.

// keysOf decodes the encoded form into a generic map and returns its top-level
// keys, which is what a consumer that does not import this package sees.
func keysOf(t *testing.T, v any) []string {
	t.Helper()
	raw, err := gcpcontent.Marshal(v)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	var generic map[string]json.RawMessage
	if err := json.Unmarshal(raw, &generic); err != nil {
		t.Fatalf("decoding the encoded content generically: %v", err)
	}
	keys := make([]string, 0, len(generic))
	for k := range generic {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

func checkKeys(got, want []string) error {
	var errs []error
	for _, w := range want {
		if !slices.Contains(got, w) {
			errs = append(errs, fmt.Errorf("stored content is missing the key %q; it carries %v", w, got))
		}
	}
	for _, g := range got {
		if !slices.Contains(want, g) {
			errs = append(errs, fmt.Errorf("stored content carries the unexpected key %q; the declared set is %v", g, want))
		}
	}
	return errors.Join(errs...)
}

// TestContentKeys pins every key of each curated type's stored content, built
// with every field set, against the literal key list a consumer reads.
func TestContentKeys(t *testing.T) {
	for _, row := range []struct {
		name  string
		value any
		keys  []string
	}{
		// Three instance keys are read by a resolver on the far side of the
		// walk — tags, serviceAccounts and networkInterfaces — and a drift in any
		// of them empties an index rather than raising an error.
		{name: "Instance", value: gcpcontent.Instance{
			Name: "vm-1", SelfLink: "self", Zone: "z", MachineType: "e2", Status: "RUNNING",
			CreationTimestamp: "t", Labels: map[string]string{"env": "prod"},
			Tags: []string{"web"}, ServiceAccounts: []string{"svc@p.iam.gserviceaccount.com"},
			NetworkInterfaces: []gcpcontent.NetworkInterface{{Network: "n"}},
			Disks:             []string{"d"},
		}, keys: []string{
			"creationTimestamp", "disks", "labels", "machineType", "name",
			"networkInterfaces", "selfLink", "serviceAccounts", "status", "tags", "zone",
		}},
		{name: "NetworkInterface", value: gcpcontent.NetworkInterface{
			Network: "n", Subnetwork: "s", NetworkIP: "10.0.0.1", ExternalIP: "34.1.2.3",
		}, keys: []string{"externalIP", "network", "networkIP", "subnetwork"}},
		// The firewall rule shape the firewall resolver dispatches on: the
		// direction picks the arm and the edge type, the three source families
		// pick the cell, and disabled and allowed decide whether the rule
		// contributes at all.
		{name: "Firewall", value: gcpcontent.Firewall{
			Name: "fw", SelfLink: "self", Network: "n", Direction: "INGRESS", Disabled: true,
			Priority: 1000, TargetTags: []string{"t"}, TargetServiceAccounts: []string{"tsa"},
			SourceRanges: []string{"0.0.0.0/0"}, SourceTags: []string{"s"},
			SourceServiceAccounts: []string{"ssa"}, DestinationRanges: []string{"10.0.0.0/8"},
			Allowed: []gcpcontent.FirewallRule{{Protocol: "tcp"}},
			Denied:  []gcpcontent.FirewallRule{{Protocol: "udp"}},
		}, keys: []string{
			"allowed", "denied", "destinationRanges", "direction", "disabled", "name",
			"network", "priority", "selfLink", "sourceRanges", "sourceServiceAccounts",
			"sourceTags", "targetServiceAccounts", "targetTags",
		}},
		{name: "FirewallRule", value: gcpcontent.FirewallRule{Protocol: "tcp", Ports: []string{"443"}},
			keys: []string{"ports", "protocol"}},
		{name: "Subnetwork", value: gcpcontent.Subnetwork{
			Name: "sn", SelfLink: "self", Network: "n", Region: "r",
			IPCIDRRange: "10.0.0.0/24", Purpose: "PRIVATE",
		}, keys: []string{"ipCidrRange", "name", "network", "purpose", "region", "selfLink"}},
		{name: "RunService", value: gcpcontent.RunService{
			Name: "svc", URI: "https://svc", Images: []string{"gcr.io/p/app"},
			Ingress: "all", ServiceAcc: "svc@p.iam.gserviceaccount.com",
		}, keys: []string{"images", "ingress", "name", "serviceAccount", "uri"}},
		{name: "RecordSet", value: gcpcontent.RecordSet{
			Name: "a.example.com.", Type: "A", TTL: 300, Rrdatas: []string{"34.1.2.3"}, Zone: "z",
		}, keys: []string{"name", "rrdatas", "ttl", "type", "zone"}},
		{name: "SQLInstance", value: gcpcontent.SQLInstance{
			Name: "db", DatabaseVersion: "POSTGRES_15", Region: "r", State: "RUNNABLE",
			Tier: "db-f1-micro", IPAddresses: []string{"35.1.2.3"},
		}, keys: []string{"databaseVersion", "ipAddresses", "name", "region", "state", "tier"}},
		{name: "ForwardingRule", value: gcpcontent.ForwardingRule{
			Name: "fr", SelfLink: "self", IPAddress: "34.9.9.9", IPProtocol: "TCP",
			PortRange: "443", Target: "t", Network: "n", Subnetwork: "s", Region: "r",
		}, keys: []string{
			"ipAddress", "ipProtocol", "name", "network", "portRange", "region",
			"selfLink", "subnetwork", "target",
		}},
		{name: "Generic", value: gcpcontent.Generic{
			Name: "n", SelfLink: "self", Description: "d", State: "s", Location: "l",
			CreateTime: "t", Labels: map[string]string{"a": "b"}, Fields: map[string]string{"c": "d"},
		}, keys: []string{
			"createTime", "description", "fields", "labels", "location", "name", "selfLink", "state",
		}},
	} {
		t.Run(row.name, func(t *testing.T) {
			if err := checkKeys(keysOf(t, row.value), row.keys); err != nil {
				t.Error(err)
			}
		})
	}
}

// TestOmitemptyKeepsAnEmptyResourceSmall is the other half of the key
// assertions: every field is omitempty, so a resource with nothing to say stores
// an empty document rather than a page of nulls a search index would then embed.
func TestOmitemptyKeepsAnEmptyResourceSmall(t *testing.T) {
	raw, err := gcpcontent.Marshal(gcpcontent.Instance{})
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	if string(raw) != "{}" {
		t.Errorf("an empty instance encodes as %s, want {}", raw)
	}
}

// TestUnmarshalTreatsEmptyContentAsAbsentAndCorruptContentAsAFailure keeps the
// two apart: a resource whose converter stored nothing is not a decode error,
// and content that is present and not decodable is an error naming the target
// type, never a zero-valued struct a resolver would read as "this resource has
// nothing". A resolver that could not tell them apart would swallow real
// corruption.
func TestUnmarshalTreatsEmptyContentAsAbsentAndCorruptContentAsAFailure(t *testing.T) {
	for _, row := range []struct {
		name    string
		raw     []byte
		wantErr bool
	}{
		{name: "nil content", raw: nil},
		{name: "empty content", raw: []byte("")},
		{name: "corrupt content", raw: []byte("{not json"), wantErr: true},
	} {
		t.Run(row.name, func(t *testing.T) {
			var got gcpcontent.Instance
			present, err := gcpcontent.Unmarshal(row.raw, &got)
			if present {
				t.Errorf("%s reported as present", row.name)
			}
			if !row.wantErr {
				if err != nil {
					t.Errorf("%s: got err=%v, want nil", row.name, err)
				}
				return
			}
			if err == nil {
				t.Fatal("corrupt content decoded without an error")
			}
			if !strings.Contains(err.Error(), "gcpcontent.Instance") {
				t.Errorf("error %q does not name the target type", err)
			}
		})
	}
}

// TestUnmarshalRoundTripsThroughTheDeclaredKeys is the positive control for the
// key assertions above: the keys they pin are the ones a decode actually binds,
// so a set that were merely well-formed and wrong would still be caught here.
func TestUnmarshalRoundTripsThroughTheDeclaredKeys(t *testing.T) {
	// The document is written out BY HAND rather than produced by Marshal, so
	// this reads the reader against an external expectation too.
	const doc = `{
		"name":"vm-1",
		"tags":["web"],
		"serviceAccounts":["svc@p.iam.gserviceaccount.com"],
		"networkInterfaces":[{"network":"vpc","externalIP":"34.1.2.3"}]
	}`
	var got gcpcontent.Instance
	if _, err := gcpcontent.Unmarshal([]byte(doc), &got); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if got.Name != "vm-1" {
		t.Errorf("name did not bind: %q", got.Name)
	}
	if len(got.Tags) != 1 {
		t.Errorf("tags did not bind: %v — the firewall byTag index reads this", got.Tags)
	}
	if len(got.ServiceAccounts) != 1 {
		t.Errorf("serviceAccounts did not bind: %v — the firewall bySA index reads this",
			got.ServiceAccounts)
	}
	if len(got.NetworkInterfaces) != 1 {
		t.Fatalf("networkInterfaces did not bind: %v — the firewall byNetwork index and the "+
			"DNS address index read this", got.NetworkInterfaces)
	}
	if got.NetworkInterfaces[0].ExternalIP != "34.1.2.3" {
		t.Errorf("externalIP did not bind: %q — the DNS address index reads this",
			got.NetworkInterfaces[0].ExternalIP)
	}
}
