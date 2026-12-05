// SPDX-License-Identifier: Apache-2.0

package awswalk

import (
	"errors"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/acm"
	"github.com/aws/aws-sdk-go-v2/service/apigateway"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/ecs"
	elbv2 "github.com/aws/aws-sdk-go-v2/service/elasticloadbalancingv2"
	"github.com/aws/aws-sdk-go-v2/service/eventbridge"
)

// completeness_census_test.go — a sub-read that is denied keeps what the walk read
// and marks the account incomplete. The census over every SDK call's failure is
// completeness_census_policing_test.go's.

// deniedRead is the error an IAM policy produces for a read the principal is not
// authorized to make. It is the exact failure mode the completeness contract
// exists for: not an outage, not a bug, just a permission that was tightened
// between two collects.
var deniedRead = errors.New("AccessDeniedException: User is not authorized to perform this operation")

// TestCompleteness_ADeniedSubReadMakesTheAccountIncomplete is the BEHAVIORAL arm,
// one subtest per per-resource read.
//
// The census above is structural: it reads the source and says every failure has
// somewhere to go. This drives the real walk with one sub-read denied and asserts
// the THREE things that matter TOGETHER — the account is INCOMPLETE, the reason
// NAMES the operation, and the rest of the account still ships. Each alone is
// satisfiable by a wrong fix: failing the whole walk gives incomplete with nothing
// shipped, and swallowing gives everything shipped under a false complete. Only
// all three together describe the outcome the deletion hazard requires.
func TestCompleteness_ADeniedSubReadMakesTheAccountIncomplete(t *testing.T) {
	// THE HEALTHY BASELINE, measured once through the same walk, so "the rest of
	// the account still ships" is a comparison rather than an adjective.
	healthy := runWalk(t, fixtureClients(), Params{})

	for _, tc := range []struct {
		operation string
		deny      func(*Clients)
	}{{
		operation: "elbv2.DescribeListeners",
		deny: func(c *Clients) {
			c.ELBv2.(*fakeElbv2).describeListeners = func(*elbv2.DescribeListenersInput) (*elbv2.DescribeListenersOutput, error) {
				return nil, deniedRead
			}
		},
	}, {
		operation: "elbv2.DescribeTargetHealth",
		deny: func(c *Clients) {
			c.ELBv2.(*fakeElbv2).describeTargetHealth = func(*elbv2.DescribeTargetHealthInput) (*elbv2.DescribeTargetHealthOutput, error) {
				return nil, deniedRead
			}
		},
	}, {
		operation: "apigateway.GetBasePathMappings",
		deny: func(c *Clients) {
			c.APIGateway.(*fakeAPIGateway).getBasePathMappings = func(*apigateway.GetBasePathMappingsInput) (*apigateway.GetBasePathMappingsOutput, error) {
				return nil, deniedRead
			}
		},
	}, {
		operation: "eventbridge.ListTargetsByRule",
		deny: func(c *Clients) {
			c.EventBridge.(*fakeEventBridge).listTargetsByRule = func(*eventbridge.ListTargetsByRuleInput) (*eventbridge.ListTargetsByRuleOutput, error) {
				return nil, deniedRead
			}
		},
	}, {
		operation: "ecs.DescribeTaskDefinition",
		deny: func(c *Clients) {
			c.ECS.(*fakeEcs).describeTaskDefinition = func(*ecs.DescribeTaskDefinitionInput) (*ecs.DescribeTaskDefinitionOutput, error) {
				return nil, deniedRead
			}
		},
	}, {
		// THE LAST TWO WERE FOUND BY THE CENSUS ABOVE, not by the review that
		// prompted this file. The review censused the sites matching two `return`
		// shapes and named six; the census parses every SDK call and classifies its
		// enclosing function, and it named these two as well — both write their
		// error into a compound condition (`err != nil || out.X == nil`) that the
		// shape-matched search did not see. That difference is the argument for
		// the census over a list.
		operation: "dynamodb.DescribeContinuousBackups",
		deny: func(c *Clients) {
			c.DynamoDB.(*fakeDynamoDB).describeContinuousBackups = func(*dynamodb.DescribeContinuousBackupsInput) (*dynamodb.DescribeContinuousBackupsOutput, error) {
				return nil, deniedRead
			}
		},
	}, {
		operation: "acm.DescribeCertificate",
		deny: func(c *Clients) {
			c.ACM.(*fakeAcm).describeCertificate = func(*acm.DescribeCertificateInput) (*acm.DescribeCertificateOutput, error) {
				return nil, deniedRead
			}
		},
	}} {
		t.Run(tc.operation, func(t *testing.T) {
			clients := fixtureClients()
			tc.deny(clients)
			res := runWalk(t, clients, Params{})

			// ONE: the account is not complete.
			if !res.Complete.IsAsserted() {
				t.Fatal("the walk returned an unasserted Completeness, which the collectorclient module refuses")
			}
			if res.Complete.IsComplete() {
				t.Fatalf("%s was DENIED and the walk still asserts a COMPLETE enumeration of the account. "+
					"Every registered custom family is on full-replace deletion, so this assertion tells the "+
					"server that every record the denied read would have named is gone — and the next collect "+
					"deletes them.", tc.operation)
			}

			// TWO: the reason names the read, so the operator knows which
			// permission to look at.
			if !strings.Contains(res.Complete.Reason(), tc.operation) {
				t.Errorf(`the incomplete reason does not name %s.
reason: %s
A reason that does not name the failed read sends the operator to the console with nothing to look up.`,
					tc.operation, res.Complete.Reason())
			}

			// THREE: the rest of the account still ships. A fix that failed the
			// whole service walk would satisfy the first two assertions and throw
			// away every other resource that service enumerated.
			const keepAtLeast = 0.9
			if float64(len(res.Nodes)) < keepAtLeast*float64(len(healthy.Nodes)) {
				t.Errorf("denying %s cost %d of %d nodes, more than the %.0f%% this read could legitimately "+
					"account for. The failure is being propagated up and failing a whole service walk, which "+
					"throws away resources that were read successfully.",
					tc.operation, len(healthy.Nodes)-len(res.Nodes), len(healthy.Nodes), (1-keepAtLeast)*100)
			}
			if len(res.Nodes) == 0 {
				t.Errorf("denying %s produced an empty result; a per-resource denial must not empty the account",
					tc.operation)
			}

			// AND THE EDGES ARE ACTUALLY MISSING, which is the known positive for
			// the whole subtest: if the denial changed nothing at all, the three
			// assertions above would be measuring a walk that never called the
			// denied read.
			if len(res.Edges) >= len(healthy.Edges) {
				t.Errorf("denying %s left the edge count at %d against a healthy %d, so the denial reached "+
					"nothing. The assertions above would then be describing an ordinary walk.",
					tc.operation, len(res.Edges), len(healthy.Edges))
			}
		})
	}
}
