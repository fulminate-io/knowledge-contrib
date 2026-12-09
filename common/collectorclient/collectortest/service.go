// SPDX-License-Identifier: Apache-2.0

package collectortest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	knowledgev1 "github.com/fulminate-io/knowledge-contrib/common/collectorclient/knowledge/v1"
	"github.com/fulminate-io/knowledge-contrib/common/collectorclient/knowledge/v1/knowledgev1connect"
)

// maxRequestBytes is the collector service's request bound: "Each request
// message is at most 4 MiB" (collector.proto).
const maxRequestBytes = 4 << 20

// Collection is one collection a Service was sent.
type Collection struct {
	GraphType, GraphName, CollectorVersion, Scope string
	// Nodes and Edges are every row the accepted SendRows calls carried, in
	// order.
	Nodes []*knowledgev1.CollectorNode
	Edges []*knowledgev1.CollectorEdge
	// RemoveNodeIDs is every id the accepted SendRows calls named for
	// removal, in order. The Service stores nothing, so it removes nothing.
	RemoveNodeIDs []string
	// Finished is true once a FinishCollect was accepted; Complete and
	// IncompleteReason are what it carried.
	Finished         bool
	Complete         bool
	IncompleteReason string
	// LastSequence is the sequence of the last accepted SendRows.
	LastSequence uint32
	// Requests is the number of SendRows calls accepted; LargestRequest is the
	// encoded size of the largest.
	Requests       int
	LargestRequest int
}

// Service is a CollectorService served over HTTP at URL that records what it
// is sent. It requires the header "Authorization: Bearer <Token>" on
// BeginCollect, SendRows and FinishCollect, SendRows numbered from 1 one more
// each call, and a FinishCollect whose last_sequence is the last accepted
// SendRows; it reads no request over the service's 4 MiB bound. BeginCollect
// answers, from Context, the families its graph type's last Register declared,
// as answerContext shapes them, and the context report answerReport words for
// them.
type Service struct {
	URL   string
	Token string
	// Context is every family's graphs the service holds, the store a
	// BeginCollect's context answer is drawn from. Set it before the program
	// runs.
	Context map[string]*knowledgev1.CollectorContextFamily
	// FinishSummary, when not empty, is the summary every FinishCollect
	// answers in place of the one it composes from the collection. Set it
	// before the program runs.
	FinishSummary string

	mu              sync.Mutex
	registrations   []*knowledgev1.RegisterRequest
	registerHeaders []string
	registered      map[string]bool
	// declared is the context declaration of each graph type's last accepted
	// Register.
	declared    map[string]map[string]*knowledgev1.CollectorContextRequest
	collections []*Collection
	byID        map[string]*Collection
	refusals    map[string]error
}

// NewService starts a Service on a loopback port, closed when t ends.
func NewService(t *testing.T) *Service {
	t.Helper()
	token := make([]byte, 16)
	if _, err := rand.Read(token); err != nil {
		t.Fatalf("collectortest: reading a token: %v", err)
	}
	s := &Service{
		Token:      "collectortest-" + hex.EncodeToString(token),
		registered: map[string]bool{},
		declared:   map[string]map[string]*knowledgev1.CollectorContextRequest{},
		byID:       map[string]*Collection{},
		refusals:   map[string]error{},
	}
	mux := http.NewServeMux()
	mux.Handle(knowledgev1connect.NewCollectorServiceHandler(s, connect.WithReadMaxBytes(maxRequestBytes)))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	s.URL = srv.URL
	return s
}

// Registrations is every Register request, in order.
func (s *Service) Registrations() []*knowledgev1.RegisterRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]*knowledgev1.RegisterRequest(nil), s.registrations...)
}

// RegisterHeaders is the Authorization header of each Register request, ""
// for one that carried none.
func (s *Service) RegisterHeaders() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.registerHeaders...)
}

// Collections is every collection begun, in order.
func (s *Service) Collections() []Collection {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Collection, 0, len(s.collections))
	for _, c := range s.collections {
		cp := *c
		cp.Nodes = append([]*knowledgev1.CollectorNode(nil), c.Nodes...)
		cp.Edges = append([]*knowledgev1.CollectorEdge(nil), c.Edges...)
		cp.RemoveNodeIDs = append([]string(nil), c.RemoveNodeIDs...)
		out = append(out, cp)
	}
	return out
}

// Refuse makes the next call of method (Register, BeginCollect, SendRows or
// FinishCollect) answer an error of code carrying message.
func (s *Service) Refuse(method string, code connect.Code, message string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refusals[method] = connect.NewError(code, errors.New(message))
}

// refusal is the error Refuse set for method, cleared as it is answered. s.mu
// is held.
func (s *Service) refusal(method string) error {
	err := s.refusals[method]
	delete(s.refusals, method)
	return err
}

// checkToken refuses, unauthenticated, a header not carrying s.Token. s.mu is
// held.
func (s *Service) checkToken(h http.Header) error {
	if h.Get("Authorization") != "Bearer "+s.Token {
		return connect.NewError(connect.CodeUnauthenticated, errors.New("collectortest: the call does not carry the graph's token"))
	}
	return nil
}

// collection is the collection id names, refused not_found when there is none.
// s.mu is held.
func (s *Service) collection(id string) (*Collection, error) {
	c := s.byID[id]
	if c == nil {
		return nil, connect.NewError(connect.CodeNotFound, fmt.Errorf("collectortest: no collection %q", id))
	}
	return c, nil
}

// Register records the request and its Authorization header.
func (s *Service) Register(_ context.Context, req *connect.Request[knowledgev1.RegisterRequest]) (*connect.Response[knowledgev1.RegisterResponse], error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.registrations = append(s.registrations, proto.CloneOf(req.Msg))
	s.registerHeaders = append(s.registerHeaders, req.Header().Get("Authorization"))
	if err := s.refusal("Register"); err != nil {
		return nil, err
	}
	created := !s.registered[req.Msg.GetGraphType()]
	s.registered[req.Msg.GetGraphType()] = true
	s.declared[req.Msg.GetGraphType()] = req.Msg.GetSettings().GetContext()
	return connect.NewResponse(&knowledgev1.RegisterResponse{Created: created, TokenProvided: true}), nil
}

// BeginCollect opens a collection and answers the context its graph type's
// registration declared, drawn from s.Context, with its context report.
func (s *Service) BeginCollect(_ context.Context, req *connect.Request[knowledgev1.BeginCollectRequest]) (*connect.Response[knowledgev1.BeginCollectResponse], error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refusal("BeginCollect"); err != nil {
		return nil, err
	}
	if err := s.checkToken(req.Header()); err != nil {
		return nil, err
	}
	m := req.Msg
	c := &Collection{GraphType: m.GetGraphType(), GraphName: m.GetGraphName(), CollectorVersion: m.GetCollectorVersion(), Scope: m.GetScope()}
	id := fmt.Sprintf("collection-%d", len(s.collections)+1)
	s.collections = append(s.collections, c)
	s.byID[id] = c
	decl := s.declared[m.GetGraphType()]
	return connect.NewResponse(&knowledgev1.BeginCollectResponse{
		CollectionId:  id,
		Context:       answerContext(s.Context, decl),
		ContextReport: answerReport(s.Context, decl),
	}), nil
}

// SendRows appends the request's rows and removal ids to its collection.
func (s *Service) SendRows(_ context.Context, req *connect.Request[knowledgev1.SendRowsRequest]) (*connect.Response[knowledgev1.SendRowsResponse], error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refusal("SendRows"); err != nil {
		return nil, err
	}
	if err := s.checkToken(req.Header()); err != nil {
		return nil, err
	}
	m := req.Msg
	c, err := s.collection(m.GetCollectionId())
	if err != nil {
		return nil, err
	}
	if m.GetSequence() != c.LastSequence+1 {
		return nil, connect.NewError(connect.CodeInvalidArgument, fmt.Errorf(
			"collectortest: SendRows has sequence %d and the next one expected is %d", m.GetSequence(), c.LastSequence+1))
	}
	c.Nodes = append(c.Nodes, m.GetNodes()...)
	c.Edges = append(c.Edges, m.GetEdges()...)
	c.RemoveNodeIDs = append(c.RemoveNodeIDs, m.GetRemoveNodeIds()...)
	c.LastSequence = m.GetSequence()
	c.Requests++
	c.LargestRequest = max(c.LargestRequest, proto.Size(m))
	return connect.NewResponse(&knowledgev1.SendRowsResponse{
		NodesReceived:    uint64(len(c.Nodes)),
		EdgesReceived:    uint64(len(c.Edges)),
		RemovalsReceived: uint64(len(c.RemoveNodeIDs)),
	}), nil
}

// FinishCollect finishes the collection. It answers every id the collection
// named for removal as a removed node, and removed_nothing for an incomplete
// collection that named none.
func (s *Service) FinishCollect(_ context.Context, req *connect.Request[knowledgev1.FinishCollectRequest]) (*connect.Response[knowledgev1.FinishCollectResponse], error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refusal("FinishCollect"); err != nil {
		return nil, err
	}
	if err := s.checkToken(req.Header()); err != nil {
		return nil, err
	}
	m := req.Msg
	c, err := s.collection(m.GetCollectionId())
	if err != nil {
		return nil, err
	}
	switch {
	case m.GetLastSequence() != c.LastSequence:
		return nil, connect.NewError(connect.CodeInvalidArgument, fmt.Errorf(
			"collectortest: FinishCollect says the last SendRows was %d and the last accepted was %d", m.GetLastSequence(), c.LastSequence))
	case m.GetComplete() && m.GetIncompleteReason() != "":
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("collectortest: FinishCollect with complete true carries an incomplete_reason"))
	case !m.GetComplete() && m.GetIncompleteReason() == "":
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("collectortest: FinishCollect with complete false has no incomplete_reason"))
	}
	c.Finished, c.Complete, c.IncompleteReason = true, m.GetComplete(), m.GetIncompleteReason()
	summary := s.FinishSummary
	if summary == "" {
		summary = fmt.Sprintf("Collected %s %s: %d nodes, %d edges.", c.GraphType, c.GraphName, len(c.Nodes), len(c.Edges))
	}
	return connect.NewResponse(&knowledgev1.FinishCollectResponse{
		GraphType:      c.GraphType,
		GraphName:      c.GraphName,
		Nodes:          uint64(len(c.Nodes)),
		Edges:          uint64(len(c.Edges)),
		RemovedNothing: !c.Complete && len(c.RemoveNodeIDs) == 0,
		Summary:        summary,
		NodesRemoved:   uint64(len(c.RemoveNodeIDs)),
	}), nil
}
