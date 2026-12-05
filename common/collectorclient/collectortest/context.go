// SPDX-License-Identifier: Apache-2.0

package collectortest

import (
	"maps"
	"path/filepath"
	"slices"
	"strings"

	knowledgev1 "github.com/fulminate-io/knowledge-contrib/common/collectorclient/knowledge/v1"
)

// answerContext is the BeginCollect context answer to a registration whose
// context declaration is decl, drawn from held. Each declared family is a key:
// it holds held's graphs of that family, each projected by projectGraph, and
// no graph when held has none. A family held but not declared is not
// answered, and a registration declaring no family is answered none.
func answerContext(held map[string]*knowledgev1.CollectorContextFamily, decl map[string]*knowledgev1.CollectorContextRequest) map[string]*knowledgev1.CollectorContextFamily {
	out := make(map[string]*knowledgev1.CollectorContextFamily, len(decl))
	for family, req := range decl {
		fam := &knowledgev1.CollectorContextFamily{}
		for _, g := range held[family].GetGraphs() {
			fam.Graphs = append(fam.Graphs, projectGraph(g, req))
		}
		out[family] = fam
	}
	return out
}

// answerReport is the BeginCollect context report to a registration whose
// context declaration is decl, drawn from held: "foreign context: ", then each
// declared family held has no graph of, in sorted order, followed by
// " (no collector registered here; answered empty)", joined by "; " and ended
// with "."; "" when held has a graph of every declared family. Those are the
// knowledge client's words for a declared family no collector registered on it.
func answerReport(held map[string]*knowledgev1.CollectorContextFamily, decl map[string]*knowledgev1.CollectorContextRequest) string {
	var parts []string
	for _, family := range slices.Sorted(maps.Keys(decl)) {
		if len(held[family].GetGraphs()) == 0 {
			parts = append(parts, family+" (no collector registered here; answered empty)")
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return "foreign context: " + strings.Join(parts, "; ") + "."
}

// projectGraph is g carrying what req selects: the nodes of a declared type
// (every node under all_node_types) whose file path's base name is one of
// path_basenames when it lists any, each holding only the declared node fields
// and the declared metadata keys it has a non-empty value for; and, when req
// declares edge fields, the edges with an endpoint among the carried nodes'
// ids, each holding only the declared edge fields.
func projectGraph(g *knowledgev1.CollectorContextGraph, req *knowledgev1.CollectorContextRequest) *knowledgev1.CollectorContextGraph {
	out := &knowledgev1.CollectorContextGraph{GraphName: g.GetGraphName()}
	carried := map[string]bool{}
	for _, n := range g.GetNodes() {
		if !req.GetAllNodeTypes() && !slices.Contains(req.GetNodeTypes(), n.GetType()) {
			continue
		}
		if len(req.GetPathBasenames()) > 0 && !slices.Contains(req.GetPathBasenames(), filepath.Base(n.GetFilePath())) {
			continue
		}
		p := projectNode(n, req)
		if p.GetId() != "" {
			carried[p.GetId()] = true
		}
		out.Nodes = append(out.Nodes, p)
	}
	if len(req.GetEdgeFields()) == 0 {
		return out
	}
	for _, e := range g.GetEdges() {
		if !carried[e.GetFromId()] && !carried[e.GetToId()] {
			continue
		}
		p := &knowledgev1.CollectorContextEdge{}
		for _, field := range req.GetEdgeFields() {
			switch field {
			case "from_id":
				p.FromId = e.GetFromId()
			case "to_id":
				p.ToId = e.GetToId()
			}
		}
		out.Edges = append(out.Edges, p)
	}
	return out
}

// projectNode is n holding only req's node fields and the metadata keys of
// req that n holds a non-empty value for.
func projectNode(n *knowledgev1.CollectorContextNode, req *knowledgev1.CollectorContextRequest) *knowledgev1.CollectorContextNode {
	out := &knowledgev1.CollectorContextNode{}
	for _, field := range req.GetNodeFields() {
		switch field {
		case "id":
			out.Id = n.GetId()
		case "type":
			out.Type = n.GetType()
		case "symbol_name":
			out.SymbolName = n.GetSymbolName()
		case "file_path":
			out.FilePath = n.GetFilePath()
		case "content":
			out.Content = n.GetContent()
		}
	}
	for _, key := range req.GetMetadataKeys() {
		v := n.GetMetadata()[key]
		if v == "" {
			continue
		}
		if out.Metadata == nil {
			out.Metadata = make(map[string]string, len(req.GetMetadataKeys()))
		}
		out.Metadata[key] = v
	}
	return out
}
