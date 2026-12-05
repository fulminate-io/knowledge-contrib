// SPDX-License-Identifier: Apache-2.0

package awswalk

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	"github.com/aws/aws-sdk-go-v2/service/iam"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient"
)

// walk_test.go — the WALK'S OWN behavior: determinism, completeness, and the
// error arms.

// TestWalk_TwoCollectsOfAnUnchangedAccountAreIdentical is R6's precondition, and
// it is stricter than it looks.
//
// The client's carry-forward diff keys on the NODE ID, so a second collect of an
// unchanged account writes zero rows only if this collector emits every node with
// a byte-identical id AND byte-identical content. A collect timestamp in a
// content blob, a Go map ranged in place, or a slice appended from the
// bounded-concurrency fan-out would each defeat that — and the first two would
// survive a set-comparison, which is why this asserts the full ordered slices
// rather than sets.
func TestWalk_TwoCollectsOfAnUnchangedAccountAreIdentical(t *testing.T) {
	first := runWalk(t, fixtureClients(), Params{})
	second := runWalk(t, fixtureClients(), Params{})

	if !cmp.Equal(first.Nodes, second.Nodes) {
		t.Errorf(`two collects of one unchanged account produced different NODE slices; the carry-forward diff would write a row for every difference.
first=%d nodes second=%d nodes
%s`,
			len(first.Nodes), len(second.Nodes), firstNodeDifference(first, second))
	}
	if !cmp.Equal(first.Edges, second.Edges) {
		t.Errorf("two collects of one unchanged account produced different EDGE slices; first=%d second=%d",
			len(first.Edges), len(second.Edges))
	}
}

// firstNodeDifference names the first differing node, so a failure above points
// at one resource rather than at two slice lengths.
func firstNodeDifference(a, b collectorclient.Result) string {
	for i := range a.Nodes {
		if i >= len(b.Nodes) {
			return "the second walk is shorter, first missing node: " + a.Nodes[i].ID
		}
		if !cmp.Equal(a.Nodes[i], b.Nodes[i]) {
			return "first differing node at index " + a.Nodes[i].ID
		}
	}
	return ""
}

// TestWalk_EveryFailingServiceIsNamedInAStableOrder guards the reason string
// itself: the fan-out finishes in whatever order the API answers, so an unsorted
// reason would differ between two runs that failed identically.
func TestWalk_EveryFailingServiceIsNamedInAStableOrder(t *testing.T) {
	build := func() *Clients {
		clients := fixtureClients()
		clients.EC2.(*fakeEC2).describeVpcs = func(*ec2.DescribeVpcsInput) (*ec2.DescribeVpcsOutput, error) {
			return nil, errors.New("vpc denied")
		}
		clients.IAM.(*fakeIam).listUsers = func(*iam.ListUsersInput) (*iam.ListUsersOutput, error) {
			return nil, errors.New("users denied")
		}
		return clients
	}
	first := runWalk(t, build(), Params{}).Complete.Reason()
	for range 5 {
		if got := runWalk(t, build(), Params{}).Complete.Reason(); got != first {
			t.Fatalf("the incomplete reason is not stable across runs:\nfirst: %s\nlater: %s", first, got)
		}
	}
	if !strings.Contains(first, "vpc") || !strings.Contains(first, "iam-user") {
		t.Errorf("both failing services must be named; got %q", first)
	}
}

// TestWalk_CancellationYieldsAnIncompleteResult covers the context arm.
//
// A CANCELLED WALK IS ALWAYS INCOMPLETE, even when every walk that got to run
// succeeded: the walks that never started enumerated nothing, and a complete
// assertion over them is the same deletion hazard as a denied service.
func TestWalk_CancellationYieldsAnIncompleteResult(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	res, err := newTestCollector(fixtureClients()).Walk(ctx, "acct", Params{}, collectorclient.ForeignContext{})
	if err != nil {
		// A cancelled context may surface either as a refused walk or as an
		// incomplete one depending on where it lands; both are correct and
		// neither may be a complete result.
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("a cancelled walk must fail with the cancellation, got %v", err)
		}
		return
	}
	if res.Complete.IsComplete() {
		t.Fatal("a cancelled walk asserted a COMPLETE enumeration")
	}
	if !strings.Contains(res.Complete.Reason(), "cancel") {
		t.Errorf("the reason must name the cancellation; got %q", res.Complete.Reason())
	}
}

// TestWalk_AnEmptyAccountIsCompleteAndEmpty is the empty-response class, at the
// whole-account level.
//
// IT ASSERTS COMPLETE, and that distinction matters: an account with no resources
// is fully enumerated. Asserting incomplete for it would disable the server's
// deletion phase for every empty region, which is the state a decommissioned one
// is in and exactly when deletion matters.
func TestWalk_AnEmptyAccountIsCompleteAndEmpty(t *testing.T) {
	res := runWalk(t, emptyClients(), Params{})
	if !res.Complete.IsComplete() {
		t.Fatalf("an account where every service answered with nothing is fully enumerated; got incomplete: %s",
			res.Complete.Reason())
	}
	if len(res.Nodes) != 0 || len(res.Edges) != 0 {
		t.Fatalf("an empty account must produce no nodes and no edges; got %d nodes and %d edges",
			len(res.Nodes), len(res.Edges))
	}
}

// emptyClients is every service answering with an empty successful response,
// which is what each fake does by default.
func emptyClients() *Clients {
	return &Clients{
		ACM: &fakeAcm{}, APIGateway: &fakeAPIGateway{}, APIGatewayV2: &fakeAPIGatewayV2{},
		CloudFront: &fakeCloudFront{}, CloudTrail: &fakeCloudTrail{}, CloudWatch: &fakeCloudWatch{},
		CloudWatchLogs: &fakeCloudWatchLogs{}, DynamoDB: &fakeDynamoDB{}, EC2: &fakeEC2{},
		ECR: &fakeEcr{}, ECS: &fakeEcs{}, EFS: &fakeEfs{}, EKS: &fakeEks{},
		ElastiCache: &fakeElastiCache{}, ELBv2: &fakeElbv2{}, EventBridge: &fakeEventBridge{},
		IAM: &fakeIam{}, Kinesis: &fakeKinesis{}, KMS: &fakeKms{}, Lambda: &fakeLambda{},
		OpenSearch: &fakeOpenSearch{}, RDS: &fakeRds{}, Redshift: &fakeRedshift{},
		Route53: &fakeRoute53{}, S3: &fakeS3{}, SecretsManager: &fakeSecretsManager{},
		SES: &fakeSes{}, SFN: &fakeSfn{}, SNS: &fakeSns{}, SQS: &fakeSqs{},
	}
}

// TestWalk_ACollectThatCannotProceedFailsNamingWhatToSet breaks one step of
// the walk's setup per row and requires the collect to fail with an error that
// carries every listed phrase: an unresolvable credential names every source the
// chain would have used (the SDK's own error rarely says what an operator
// should do), a credential the API rejects carries the cause and the chain, an
// identity with no account id names the consequence (every composed EC2-family
// ARN carries the account id), and a collect with no region names every way to
// set one.
func TestWalk_ACollectThatCannotProceedFailsNamingWhatToSet(t *testing.T) {
	for _, tc := range []struct {
		name      string
		collector func() *Collector
		want      []string
	}{
		{
			name: "unresolvable credential",
			collector: func() *Collector {
				return &Collector{loadConfig: func(context.Context, string) (aws.Config, error) {
					return aws.Config{}, errors.New("no EC2 IMDS role found")
				}}
			},
			want: []string{"AWS_ACCESS_KEY_ID", "AWS_PROFILE", "HOME", "AWS_WEB_IDENTITY_TOKEN_FILE"},
		},
		{
			name: "credential the API rejects",
			collector: func() *Collector {
				c := newTestCollector(fixtureClients())
				c.identity = func(context.Context, aws.Config) (string, error) {
					return "", errors.New("ExpiredToken: The security token included in the request is expired")
				}
				return c
			},
			want: []string{"ExpiredToken", "AWS_PROFILE"},
		},
		{
			name: "identity with no account id",
			collector: func() *Collector {
				c := newTestCollector(fixtureClients())
				c.identity = func(context.Context, aws.Config) (string, error) { return "", nil }
				return c
			},
			want: []string{"no account id"},
		},
		{
			name: "no region anywhere",
			collector: func() *Collector {
				c := newTestCollector(fixtureClients())
				c.loadConfig = func(context.Context, string) (aws.Config, error) { return aws.Config{}, nil }
				return c
			},
			want: []string{"params.region", "AWS_REGION", "AWS_DEFAULT_REGION"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := tc.collector().Walk(context.Background(), "acct", Params{}, collectorclient.ForeignContext{})
			if err == nil {
				t.Fatalf("a collect with an %s must fail rather than producing an empty graph", tc.name)
			}
			for _, want := range tc.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("the failure must name %q; it is absent from: %v", want, err)
				}
			}
		})
	}
}
