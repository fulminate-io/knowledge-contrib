// SPDX-License-Identifier: Apache-2.0

package main

import (
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apiextfake "k8s.io/apiextensions-apiserver/pkg/client/clientset/clientset/fake"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	kubefake "k8s.io/client-go/kubernetes/fake"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient"
	"github.com/fulminate-io/knowledge-contrib/common/collectorclient/collectortest"
	knowledgev1 "github.com/fulminate-io/knowledge-contrib/common/collectorclient/knowledge/v1"
)

// programModeEnv switches this test binary into the collector program, its
// credential resolved from the KUBECONFIG the parent names and its clients
// answering the fixture cluster below.
const programModeEnv = "K8S_COLLECTOR_PROGRAM_MODE"

// The fixture cluster's two objects and the foreign nodes they link to.
const (
	programServiceAccountID = "prod/ServiceAccount/api-sa"
	programDeploymentID     = "prod/Deployment/api-server"
	programChartFileID      = "charts/api/Chart.yaml"
	programAzureClientID    = "11111111-2222-3333-4444-555555555555"
	programAzureIdentityID  = "/subscriptions/sub-abc/resourceGroups/rg/providers/identity/api-identity"
)

// runAsProgram runs collectorclient.Main over this module's collector, its
// credential resolved by defaultCredentialSources and its clients fake
// clientsets holding a ServiceAccount bound to an Azure client id and a
// Deployment carrying a Helm chart label, and answers the exit status.
func runAsProgram() int {
	replicas := int32(1)
	sa := &corev1.ServiceAccount{ObjectMeta: metav1.ObjectMeta{
		Name: "api-sa", Namespace: "prod",
		Annotations: map[string]string{annotationAzureClientID: programAzureClientID},
	}}
	dep := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{
			Name: "api-server", Namespace: "prod",
			Labels: map[string]string{"app.kubernetes.io/name": "api"},
		},
		Spec: appsv1.DeploymentSpec{
			Replicas: &replicas,
			Selector: &metav1.LabelSelector{MatchLabels: map[string]string{"app": "api"}},
			Template: corev1.PodTemplateSpec{Spec: corev1.PodSpec{
				Containers: []corev1.Container{{Name: "api", Image: "ghcr.io/org/api:v1"}}}},
		},
	}
	c := &k8sCollector{
		sources: defaultCredentialSources(),
		newClients: func(cred credential) (clientBundle, error) {
			return clientBundle{
				typed:       kubefake.NewSimpleClientset(sa, dep),
				apiext:      apiextfake.NewSimpleClientset(),
				dynamic:     dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), emptyDynamic()),
				contextName: cred.ContextName,
			}, nil
		},
	}
	return collectorclient.Main(collectorclient.Spec{Name: "k8s", Summary: "Kubernetes resource inventory"}, c)
}

// TestTheProgramSendsItsWalkToTheService runs the collector program against a
// collector service holding a code graph with a Chart.yaml and an azure graph
// with a managed identity, which it answers for the families the program's
// registration declares. With no --params it exits 0, its one registration
// carries exactly the context declaredForeignContext names, and the one
// finished, complete collection of k8s/prod-cluster holds the fixture's
// two objects, the DEPLOYS edge from the chart file naming the code family in
// source_graph, and the WORKLOAD_IDENTITY edge to the managed identity naming
// azure in target_graph.
func TestTheProgramSendsItsWalkToTheService(t *testing.T) {
	kubeconfig := writeMinimalKubeconfigUnderHome(t, t.TempDir())
	svc := collectortest.NewService(t)
	svc.Context = map[string]*knowledgev1.CollectorContextFamily{
		collectorclient.FamilyCode: {Graphs: []*knowledgev1.CollectorContextGraph{{
			GraphName: "infra",
			Nodes: []*knowledgev1.CollectorContextNode{{
				Id: programChartFileID, Type: "file", FilePath: programChartFileID,
				Content: "apiVersion: v2\nname: api\nversion: 1.2.3\n",
			}},
		}}},
		familyAzure: {Graphs: []*knowledgev1.CollectorContextGraph{{
			GraphName: "prod-subscription",
			Nodes: []*knowledgev1.CollectorContextNode{{
				Id: programAzureIdentityID, Type: azureNodeTypeCloudResource,
				Metadata: map[string]string{"client_id": programAzureClientID},
			}},
		}}},
	}

	self, err := os.Executable()
	if err != nil {
		t.Fatalf("resolving the test binary: %v", err)
	}
	dir := t.TempDir()
	stdoutPath, stderrPath := filepath.Join(dir, "stdout"), filepath.Join(dir, "stderr")
	stdout, err := os.Create(stdoutPath)
	if err != nil {
		t.Fatal(err)
	}
	stderr, err := os.Create(stderrPath)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(self, "--graph-name", "prod-cluster")
	cmd.Env = []string{
		programModeEnv + "=1",
		"KUBECONFIG=" + kubeconfig,
		"KNOWLEDGE_CLIENT_URL=" + svc.URL,
		"KNOWLEDGE_COLLECTOR_TOKEN=" + svc.Token,
		"PATH=" + os.Getenv("PATH"),
	}
	cmd.Stdout, cmd.Stderr = stdout, stderr
	runErr := cmd.Run()
	_ = stdout.Close()
	_ = stderr.Close()
	out, _ := os.ReadFile(stdoutPath)
	errOut, _ := os.ReadFile(stderrPath)
	if runErr != nil {
		t.Fatalf("the program failed: %v\nstdout: %s\nstderr: %s", runErr, out, errOut)
	}

	regs := svc.Registrations()
	if len(regs) != 1 {
		t.Fatalf("the program made %d Register calls, want 1", len(regs))
	}
	declared := declaredForeignContext()
	registered := regs[0].GetSettings().GetContext()
	if got := slices.Sorted(maps.Keys(registered)); !slices.Equal(got, declared.Families()) {
		t.Errorf("the registration's context declares the families %v, want %v", got, declared.Families())
	}
	for _, family := range declared.Families() {
		r, d := registered[family], declared[family]
		for _, field := range []struct {
			name      string
			got, want []string
		}{
			{name: "node_types", got: r.GetNodeTypes(), want: d.NodeTypes},
			{name: "node_fields", got: r.GetNodeFields(), want: d.NodeFields},
			{name: "metadata_keys", got: r.GetMetadataKeys(), want: d.MetadataKeys},
			{name: "path_basenames", got: r.GetPathBasenames(), want: d.PathBasenames},
		} {
			if !slices.Equal(field.got, field.want) {
				t.Errorf("the registration's %s context carries %s %v, want %v", family, field.name, field.got, field.want)
			}
		}
	}

	cols := svc.Collections()
	if len(cols) != 1 || !cols[0].Finished || !cols[0].Complete || cols[0].GraphType != "k8s" || cols[0].GraphName != "prod-cluster" {
		t.Fatalf("collections = %+v, want one finished complete collection of k8s/prod-cluster; stderr: %s", cols, errOut)
	}
	if cols[0].Scope != "{}" {
		t.Errorf("the collection's scope is %q, want {} for a run naming no kubeconfig context", cols[0].Scope)
	}

	nodes := map[string]bool{}
	for _, n := range cols[0].Nodes {
		nodes[n.GetId()] = true
	}
	for _, id := range []string{programServiceAccountID, programDeploymentID} {
		if !nodes[id] {
			t.Errorf("the collection holds no node %s; it holds %d nodes", id, len(cols[0].Nodes))
		}
	}

	var deploys, azureIdentity int
	for _, e := range cols[0].Edges {
		switch {
		case e.GetType() == edgeDeploys && e.GetFromId() == programChartFileID && e.GetToId() == programDeploymentID:
			deploys++
			if e.GetSourceGraph() != collectorclient.FamilyCode || e.GetTargetGraph() != "" {
				t.Errorf("the DEPLOYS edge names source_graph %q and target_graph %q, want %q and none",
					e.GetSourceGraph(), e.GetTargetGraph(), collectorclient.FamilyCode)
			}
		case e.GetType() == edgeWorkloadIdentity && e.GetFromId() == programServiceAccountID && e.GetToId() == programAzureIdentityID:
			azureIdentity++
			if e.GetTargetGraph() != familyAzure || e.GetSourceGraph() != "" {
				t.Errorf("the azure WORKLOAD_IDENTITY edge names target_graph %q and source_graph %q, want %q and none",
					e.GetTargetGraph(), e.GetSourceGraph(), familyAzure)
			}
		}
	}
	if deploys != 1 {
		t.Errorf("the collection holds %d DEPLOYS edges from %s to %s, want 1 from the code context", deploys, programChartFileID, programDeploymentID)
	}
	if azureIdentity != 1 {
		t.Errorf("the collection holds %d WORKLOAD_IDENTITY edges from %s to %s, want 1 from the azure context",
			azureIdentity, programServiceAccountID, programAzureIdentityID)
	}
}
