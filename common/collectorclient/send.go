// SPDX-License-Identifier: Apache-2.0

package collectorclient

import (
	"context"
	"errors"
	"fmt"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"

	knowledgev1 "github.com/fulminate-io/knowledge-contrib/common/collectorclient/knowledge/v1"
	"github.com/fulminate-io/knowledge-contrib/common/collectorclient/knowledge/v1/knowledgev1connect"
)

// maxRequestBytes is the largest request message the collector service reads:
// "Each request message is at most 4 MiB" (collector.proto).
const maxRequestBytes = 4 << 20

// The field numbers of SendRowsRequest (collector.proto).
const (
	sendRowsCollectionIDField  = 1
	sendRowsSequenceField      = 2
	sendRowsNodesField         = 3
	sendRowsEdgesField         = 4
	sendRowsRemoveNodeIDsField = 5
)

// nodeProto is the CollectorNode of n, field for field, each string and each
// metadata key and value passed through wireText.
func nodeProto(n *Node) *knowledgev1.CollectorNode {
	return &knowledgev1.CollectorNode{
		Id:          wireText(n.ID),
		Type:        wireText(n.Type),
		SymbolName:  wireText(n.SymbolName),
		FilePath:    wireText(n.FilePath),
		Language:    wireText(n.Language),
		StartLine:   int32(n.StartLine),
		EndLine:     int32(n.EndLine),
		Content:     wireText(n.Content),
		Signature:   wireText(n.Signature),
		Summary:     wireText(n.Summary),
		Description: wireText(n.Description),
		Source:      wireText(n.Source),
		Status:      wireText(n.Status),
		Keywords:    wireText(n.Keywords),
		IsExported:  n.IsExported,
		Metadata:    wireMetadata(n.Metadata),
	}
}

// edgeProto is the CollectorEdge of e, field for field, each string passed
// through wireText.
func edgeProto(e *Edge) *knowledgev1.CollectorEdge {
	return &knowledgev1.CollectorEdge{
		FromId:      wireText(e.FromID),
		ToId:        wireText(e.ToID),
		Type:        wireText(e.Type),
		Weight:      e.Weight,
		Confidence:  e.Confidence,
		Method:      wireText(e.Method),
		Evidence:    wireText(e.Evidence),
		SourceGraph: wireText(e.SourceGraph),
		TargetGraph: wireText(e.TargetGraph),
	}
}

// contextOf is the ForeignContext of BeginCollect's context answer m: every
// family of m is a key, an empty slice for a family with no graphs, and the
// family own, when m holds it, is keyed FamilyOwn.
func contextOf(m map[string]*knowledgev1.CollectorContextFamily, own string) ForeignContext {
	out := make(ForeignContext, len(m))
	for family, fam := range m {
		if family == own {
			family = FamilyOwn
		}
		graphs := make([]ForeignGraph, 0, len(fam.GetGraphs()))
		for _, g := range fam.GetGraphs() {
			fg := ForeignGraph{GraphName: g.GetGraphName()}
			for _, n := range g.GetNodes() {
				fg.Nodes = append(fg.Nodes, ForeignNode{
					ID:         n.GetId(),
					Type:       n.GetType(),
					SymbolName: n.GetSymbolName(),
					FilePath:   n.GetFilePath(),
					Content:    n.GetContent(),
					Metadata:   n.GetMetadata(),
				})
			}
			for _, e := range g.GetEdges() {
				fg.Edges = append(fg.Edges, ForeignEdge{FromID: e.GetFromId(), ToID: e.GetToId()})
			}
			graphs = append(graphs, fg)
		}
		out[family] = graphs
	}
	return out
}

// checkResult refuses a result whose completeness was never asserted, an
// incomplete result with no reason, a node with an empty type, an empty id in
// RemoveNodeIDs and an id in RemoveNodeIDs that is also the id of a node.
func checkResult(r Result) error {
	if !r.Complete.IsAsserted() {
		return errors.New("the walk returned a zero Completeness, which asserts nothing; " +
			"a walk returns collectorclient.Complete() or collectorclient.Incomplete(reason)")
	}
	if !r.Complete.IsComplete() && r.Complete.Reason() == "" {
		return errors.New("the walk asserted an incomplete walk with no reason; collectorclient.Incomplete takes the reason")
	}
	for i := range r.Nodes {
		n := &r.Nodes[i]
		if n.Type == "" {
			return fmt.Errorf("nodes[%d] (id %q) has an empty type", i, n.ID)
		}
	}
	return checkRemovals(r)
}

// checkRemovals refuses an empty id in r.RemoveNodeIDs and an id there that is
// also the id of a node of r, naming the first in RemoveNodeIDs' order. It
// reads r.Nodes only when RemoveNodeIDs is not empty.
func checkRemovals(r Result) error {
	if len(r.RemoveNodeIDs) == 0 {
		return nil
	}
	nodeAt := make(map[string]int, len(r.Nodes))
	for j := range r.Nodes {
		if _, ok := nodeAt[r.Nodes[j].ID]; !ok {
			nodeAt[r.Nodes[j].ID] = j
		}
	}
	for i, id := range r.RemoveNodeIDs {
		if id == "" {
			return fmt.Errorf("RemoveNodeIDs[%d] is empty, and an empty id names no node", i)
		}
		if j, ok := nodeAt[id]; ok {
			return fmt.Errorf("RemoveNodeIDs[%d] (%q) is also the id of nodes[%d], and a result does not both send a node and remove it", i, id, j)
		}
	}
	return nil
}

// callFailure says that call failed: refused by the knowledge client when the
// client answered with err, and failed before an answer otherwise (no client
// at the address, a broken connection, a request that could not be built).
func callFailure(call string, err error) string {
	if connect.IsWireError(err) {
		return fmt.Sprintf("%s was refused by the knowledge client: %v", call, err)
	}
	return fmt.Sprintf("%s failed before the knowledge client answered: %v", call, err)
}

// send sends r's rows to collection collectionID, nodes then edges then the ids
// r names for removal, each passed through wireText, in the order r holds them,
// in SendRows requests numbered from 1, each filled until the next row or id
// would take it past maxRequestBytes, and answers the number of the last
// request sent, 0 when r has no rows and names no removal. A row or id too
// large for a request of its own is refused, naming it and its size, before
// any later request is sent.
func send(ctx context.Context, client knowledgev1connect.CollectorServiceClient, token, collectionID string, r Result) (uint32, error) {
	b := &rowBatch{client: client, token: token, collectionID: collectionID}
	for i := range r.Nodes {
		m := nodeProto(&r.Nodes[i])
		if size, ok, err := b.add(ctx, m, sendRowsNodesField); err != nil {
			return b.seq, err
		} else if !ok {
			return b.seq, rowTooLarge(fmt.Sprintf("nodes[%d] (id %q)", i, r.Nodes[i].ID), size)
		}
		b.req.Nodes = append(b.req.Nodes, m)
	}
	for i := range r.Edges {
		m := edgeProto(&r.Edges[i])
		if size, ok, err := b.add(ctx, m, sendRowsEdgesField); err != nil {
			return b.seq, err
		} else if !ok {
			return b.seq, rowTooLarge(fmt.Sprintf("edges[%d] (%q to %q)", i, r.Edges[i].FromID, r.Edges[i].ToID), size)
		}
		b.req.Edges = append(b.req.Edges, m)
	}
	for i, id := range r.RemoveNodeIDs {
		id = wireText(id)
		if ok, err := b.room(ctx, protowire.SizeTag(sendRowsRemoveNodeIDsField)+protowire.SizeBytes(len(id))); err != nil {
			return b.seq, err
		} else if !ok {
			return b.seq, rowTooLarge(fmt.Sprintf("RemoveNodeIDs[%d]", i), len(id))
		}
		b.req.RemoveNodeIds = append(b.req.RemoveNodeIds, id)
	}
	return b.seq, b.flush(ctx)
}

// rowTooLarge is the refusal of the row label names, size bytes encoded.
func rowTooLarge(label string, size int) error {
	return fmt.Errorf("%s is %d bytes encoded, and a SendRows request holding it alone would be over the service's %d-byte bound",
		label, size, maxRequestBytes)
}

// rowBatch is the SendRows request being filled for one collection.
type rowBatch struct {
	client       knowledgev1connect.CollectorServiceClient
	token        string
	collectionID string
	// seq is the number of the last request sent, 0 before the first.
	seq uint32
	// req is the request being filled, nil when none is; size is its encoded
	// size.
	req  *knowledgev1.SendRowsRequest
	size int
}

// add makes room in b.req for row, the next element of the request's field
// field, as room does, and answers row's encoded size. The caller appends row
// to b.req when ok.
func (b *rowBatch) add(ctx context.Context, row proto.Message, field protowire.Number) (int, bool, error) {
	rowSize := proto.Size(row)
	ok, err := b.room(ctx, protowire.SizeTag(field)+protowire.SizeBytes(rowSize))
	return rowSize, ok, err
}

// room makes room in b.req for an element whose encoding, tag included, is
// cost bytes. An element that fits the request being filled is counted into
// it. An element that would fit only a request of its own is answered with ok
// false and nothing is sent; otherwise the request being filled is sent and a
// new one is started. The caller appends the element to b.req when ok.
func (b *rowBatch) room(ctx context.Context, cost int) (bool, error) {
	if b.req != nil && b.size+cost <= maxRequestBytes {
		b.size += cost
		return true, nil
	}
	next := b.seq + 1
	if b.req != nil {
		next++
	}
	if requestBaseSize(b.collectionID, next)+cost > maxRequestBytes {
		return false, nil
	}
	if err := b.flush(ctx); err != nil {
		return false, err
	}
	b.req = &knowledgev1.SendRowsRequest{CollectionId: b.collectionID, Sequence: b.seq + 1}
	b.size = requestBaseSize(b.collectionID, b.req.GetSequence()) + cost
	return true, nil
}

// requestBaseSize is the encoded size of a SendRowsRequest holding
// collectionID and sequence seq and no row.
func requestBaseSize(collectionID string, seq uint32) int {
	n := 0
	if collectionID != "" {
		n += protowire.SizeTag(sendRowsCollectionIDField) + protowire.SizeBytes(len(collectionID))
	}
	if seq != 0 {
		n += protowire.SizeTag(sendRowsSequenceField) + protowire.SizeVarint(uint64(seq))
	}
	return n
}

// flush sends b.req when one is being filled and it holds a row or a removal
// id.
func (b *rowBatch) flush(ctx context.Context) error {
	req := b.req
	b.req, b.size = nil, 0
	if req == nil || len(req.GetNodes())+len(req.GetEdges())+len(req.GetRemoveNodeIds()) == 0 {
		return nil
	}
	if _, err := b.client.SendRows(ctx, authed(req, b.token)); err != nil {
		return errors.New(callFailure(fmt.Sprintf("SendRows %d", req.GetSequence()), err))
	}
	b.seq = req.GetSequence()
	return nil
}

// authed is msg as a request carrying token in its Authorization header; an
// empty token sends no header.
func authed[T any](msg *T, token string) *connect.Request[T] {
	req := connect.NewRequest(msg)
	if token != "" {
		req.Header().Set("Authorization", "Bearer "+token)
	}
	return req
}
