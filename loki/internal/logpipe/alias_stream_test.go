// SPDX-License-Identifier: Apache-2.0

package logpipe

import (
	"strings"
	"testing"
)

// alias_stream_test.go — the stream alias deriver, on three axes.
//
// AXIS 1 is the dispatch: every arm of inferProvider, one case each, in its
// order. AXIS 2 is the component chain and its collapse, one case per link and
// one per collapse, ON ALL FOUR NAMED ARMS rather than only the Loki one — this
// is the axis an implementation written from the shape strings fails, because
// it emits a bare separator where a component is absent. AXIS 3 is the
// character rules.
//
// EVERY CASE GOES THROUGH AliasFor, never through an arm directly, so each one
// proves its arm is REACHABLE through the real dispatch. Three arms carry an
// empty-discriminator branch that the dispatch makes unreachable — aliasK8s's
// empty reason, aliasLoki's empty app, aliasStackdriver's empty resource type —
// and no case below asserts one, because a case that can only be reached by a
// direct call would be a test of dead code.

func aliasOf(labels map[string]string) string { return AliasFor(&Stream{Labels: labels}) }

// TestStreamAliasDerivation holds every case of the three axes, each through
// AliasFor. Every non-empty alias is first checked for a leading or trailing
// reserved separator: an arm written as an unconditional sanitize(a) +
// separator + sanitize(b) emits ".OOMKilled", ".rt", ".lg" and "ls." on the
// collapse cases, and a collapsed alias carries no separator at all.
func TestStreamAliasDerivation(t *testing.T) {
	cases := []struct {
		axis   string
		name   string
		labels map[string]string
		want   string
	}{
		// AXIS 1, the dispatch: every arm of inferProvider in its order.
		{axis: "dispatch", name: "k8s wins on reason", labels: map[string]string{"reason": "OOMKilled", "pod_name": "api-7b6"}, want: "api-7b6.OOMKilled"},
		{axis: "dispatch", name: "cloudwatch on log_stream", labels: map[string]string{"log_stream": "ecs-task", "service": "api-server"}, want: "ecs-task.api-server"},
		// The leading slash of a log group name is unsafe, so it would open the
		// component with a dash; sanitize TRIMS it, which is why this reads
		// "aws-lambda-fn" and not "-aws-lambda-fn".
		{axis: "dispatch", name: "cloudwatch on log_group", labels: map[string]string{"log_group": "/aws/lambda/fn", "log_stream": "s1"}, want: "s1.aws-lambda-fn"},
		{axis: "dispatch", name: "stackdriver on resource_type", labels: map[string]string{"resource_type": "k8s_container", "host": "api-7b6"}, want: "api-7b6.k8s_container"},
		{axis: "dispatch", name: "loki on app", labels: map[string]string{"app": "checkout", "instance": "host-3"}, want: "checkout@host-3"},
		{axis: "dispatch", name: "generic when no discriminator", labels: map[string]string{"job": "j1", "namespace": "prod"}, want: "job=j1.namespace=prod"},
		// THE ORDER IS WHAT THESE ASSERT. Each set carries two discriminators,
		// and the earlier check has to win; reordering inferProvider re-aliases
		// every stream that carries both.
		{axis: "dispatch", name: "reason beats resource_type", labels: map[string]string{"reason": "Evicted", "resource_type": "k8s_container", "pod_name": "p1"}, want: "p1.Evicted"},
		{axis: "dispatch", name: "reason beats log_group", labels: map[string]string{"reason": "Evicted", "log_group": "g", "log_stream": "s"}, want: "Evicted"},
		{axis: "dispatch", name: "log_group beats resource_type", labels: map[string]string{"log_group": "g1", "resource_type": "gce_instance"}, want: "g1"},
		{axis: "dispatch", name: "resource_type beats app", labels: map[string]string{"resource_type": "gce_instance", "app": "checkout"}, want: "gce_instance"},

		// AXIS 2, the component chain: every link of every arm's firstNonEmpty
		// chain, reached by dropping the link before it. K8s object = pod_name,
		// service, related_name, kind.
		{axis: "chain", name: "k8s pod_name", labels: map[string]string{"reason": "OOMKilled", "pod_name": "p1", "service": "s1", "related_name": "r1", "kind": "k1"}, want: "p1.OOMKilled"},
		{axis: "chain", name: "k8s service", labels: map[string]string{"reason": "OOMKilled", "service": "s1", "related_name": "r1", "kind": "k1"}, want: "s1.OOMKilled"},
		{axis: "chain", name: "k8s related_name", labels: map[string]string{"reason": "OOMKilled", "related_name": "r1", "kind": "k1"}, want: "r1.OOMKilled"},
		{axis: "chain", name: "k8s kind", labels: map[string]string{"reason": "OOMKilled", "kind": "k1"}, want: "k1.OOMKilled"},
		// Stackdriver host = host, pod_name, instance_id, service.
		{axis: "chain", name: "stackdriver host", labels: map[string]string{"resource_type": "rt", "host": "h", "pod_name": "p", "instance_id": "i", "service": "s"}, want: "h.rt"},
		{axis: "chain", name: "stackdriver pod_name", labels: map[string]string{"resource_type": "rt", "pod_name": "p", "instance_id": "i", "service": "s"}, want: "p.rt"},
		{axis: "chain", name: "stackdriver instance_id", labels: map[string]string{"resource_type": "rt", "instance_id": "i", "service": "s"}, want: "i.rt"},
		{axis: "chain", name: "stackdriver service", labels: map[string]string{"resource_type": "rt", "service": "s"}, want: "s.rt"},
		// CloudWatch svc = service, log_group.
		{axis: "chain", name: "cloudwatch service", labels: map[string]string{"log_stream": "ls", "service": "s", "log_group": "lg"}, want: "ls.s"},
		{axis: "chain", name: "cloudwatch log_group", labels: map[string]string{"log_stream": "ls", "log_group": "lg"}, want: "ls.lg"},
		// Loki instance = instance, host, pod, pod_name. The instance link is
		// the dispatch row "loki on app".
		{axis: "chain", name: "loki host", labels: map[string]string{"app": "checkout", "host": "h-9"}, want: "checkout@h-9"},
		{axis: "chain", name: "loki pod", labels: map[string]string{"app": "checkout", "pod": "p-1"}, want: "checkout@p-1"},
		{axis: "chain", name: "loki pod_name", labels: map[string]string{"app": "checkout", "pod_name": "pn-2"}, want: "checkout@pn-2"},
		// A key present with an EMPTY value falls through to the next link, the
		// cell that separates a chain walking values from one checking presence.
		{axis: "chain", name: "loki empty instance falls to host", labels: map[string]string{"app": "checkout", "instance": "", "host": "h-9"}, want: "checkout@h-9"},
		{axis: "chain", name: "k8s empty pod_name falls to service", labels: map[string]string{"reason": "OOMKilled", "pod_name": "", "service": "s1"}, want: "s1.OOMKilled"},
		{axis: "chain", name: "stackdriver empty host falls to pod_name", labels: map[string]string{"resource_type": "rt", "host": "", "pod_name": "p"}, want: "p.rt"},
		{axis: "chain", name: "cloudwatch empty service falls to log_group", labels: map[string]string{"log_stream": "ls", "service": "", "log_group": "lg"}, want: "ls.lg"},
		// Each arm collapses to its single present component.
		{axis: "collapse", name: "k8s reason alone", labels: map[string]string{"reason": "OOMKilled"}, want: "OOMKilled"},
		{axis: "collapse", name: "stackdriver resource_type alone", labels: map[string]string{"resource_type": "rt"}, want: "rt"},
		{axis: "collapse", name: "cloudwatch log_group alone", labels: map[string]string{"log_group": "lg"}, want: "lg"},
		{axis: "collapse", name: "cloudwatch log_stream alone", labels: map[string]string{"log_stream": "ls"}, want: "ls"},
		{axis: "collapse", name: "loki app alone", labels: map[string]string{"app": "checkout"}, want: "checkout"},
		// The generic arm's own value-not-key rule: "aaa" and "bbb" sort first but
		// carry nothing, so they take neither slot.
		{axis: "collapse", name: "generic drops empty-valued labels", labels: map[string]string{"aaa": "", "bbb": "", "job": "j1", "zone": "z1"}, want: "job=j1.zone=z1"},
		{axis: "collapse", name: "generic over only empty values derives nothing", labels: map[string]string{"aaa": "", "bbb": ""}, want: ""},

		// AXIS 3, the character rules.
		{axis: "characters", name: "unsafe runs collapse to one dash and are trimmed", labels: map[string]string{"app": "  my  weird//name  ", "instance": "h"}, want: "my-weird-name@h"},
		// OOMKilled is itself a Kubernetes reason, so this case is also the
		// dispatch discriminator arriving in its real spelling.
		{axis: "characters", name: "case is preserved", labels: map[string]string{"reason": "OOMKilled", "pod_name": "API-7b6"}, want: "API-7b6.OOMKilled"},
		// A '.' or '@' inside a value would otherwise read as a component
		// boundary, so both collapse to a dash.
		{axis: "characters", name: "the reserved separators are unsafe inside a component", labels: map[string]string{"app": "a.b@c", "instance": "h"}, want: "a-b-c@h"},
		{axis: "characters", name: "underscore colon and digits survive", labels: map[string]string{"resource_type": "k8s_container:v2"}, want: "k8s_container:v2"},
	}
	for _, tc := range cases {
		t.Run(tc.axis+"/"+tc.name, func(t *testing.T) {
			got := aliasOf(tc.labels)
			for _, sep := range []string{".", "@"} {
				if strings.HasPrefix(got, sep) || strings.HasSuffix(got, sep) {
					t.Fatalf("AliasFor(%v) = %q, which begins or ends with the reserved separator %q; "+
						"a collapsed alias carries no separator at all", tc.labels, got, sep)
				}
			}
			if got != tc.want {
				t.Fatalf("AliasFor(%v) = %q, want %q", tc.labels, got, tc.want)
			}
		})
	}
}

// TestShortHashIsTheFirstEightHex covers the collision suffix the reading layer
// appends. This collector does not de-collide, so the rule it owes is only that
// the suffix it would produce is the documented one.
func TestShortHashIsTheFirstEightHex(t *testing.T) {
	if got := ShortHash("0123456789abcdef"); got != "01234567" {
		t.Fatalf("ShortHash = %q, want %q", got, "01234567")
	}
	if got := ShortHash("short"); got != "short" {
		t.Fatalf("an input shorter than eight is returned whole, got %q", got)
	}
}

// TestAliasForEmptyStreamSets covers the two arms that derive nothing.
func TestAliasForEmptyStreamSets(t *testing.T) {
	if got := AliasFor(nil); got != "" {
		t.Fatalf("AliasFor(nil) = %q, want the empty string", got)
	}
	if got := AliasFor(&Stream{}); got != "" {
		t.Fatalf("AliasFor over a stream with no labels = %q, want the empty string", got)
	}
	// The low-cardinality set is the fallback when the full set is absent,
	// which is the arm a stream reconstructed from a node takes.
	s := &Stream{LowCardLabels: map[string]string{"app": "checkout"}}
	if got := AliasFor(s); got != "checkout" {
		t.Fatalf("AliasFor over low-cardinality labels = %q, want %q", got, "checkout")
	}
}
