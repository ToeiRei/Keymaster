// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package server

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"connectrpc.com/connect"
	"github.com/toeirei/keymaster/v2/api"
	"github.com/toeirei/keymaster/v2/api/rpc"
	pb "github.com/toeirei/keymaster/v2/api/rpc/gen/keymaster/v1"
	"github.com/toeirei/keymaster/v2/connector"
	"google.golang.org/protobuf/proto"
)

// operation is a running operation: its stream carries what happens, and
// what it needs from the caller comes back through Answer.
type operation struct {
	id       uint64
	ctx      context.Context
	cancel   context.CancelFunc
	stream   *connect.ServerStream[pb.Event]
	response *http.ResponseController

	// sending lets one event through at a time.
	sending sync.Mutex
	broken  bool

	mu        sync.Mutex
	next      uint32
	questions map[uint32]chan *pb.AnswerRequest
}

type events = connect.ServerStream[pb.Event]

// operate runs fn as an operation of the calling session. Its error is part
// of the result, so what it returns with an error is not lost.
func operate(ctx context.Context, stream *events, fn func(ctx context.Context, o *operation) (*pb.Result, error)) error {
	sess := sessionOf(ctx)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	response, _ := ctx.Value(responseKey{}).(*http.ResponseController)
	o := &operation{cancel: cancel, stream: stream, response: response, questions: map[uint32]chan *pb.AnswerRequest{}}
	// the system key may be refused: then it is the caller's agent that helps
	ctx = connector.WithAgent(ctx, agent{o})
	o.ctx = ctx
	sess.mu.Lock()
	sess.next++
	o.id = sess.next
	sess.operations[o.id] = o
	sess.mu.Unlock()
	defer func() {
		sess.mu.Lock()
		defer sess.mu.Unlock()
		delete(sess.operations, o.id)
	}()

	if response != nil {
		// the request is through, and the operation may take long
		_ = response.SetReadDeadline(time.Time{})
	}
	// Nginx would hold events back
	stream.ResponseHeader().Set("X-Accel-Buffering", "no")
	o.send(&pb.Event{Kind: &pb.Event_Started{Started: &pb.Started{Operation: o.id}}})
	beating := make(chan struct{})
	quiet := make(chan struct{})
	go func() {
		defer close(quiet)
		ticker := time.NewTicker(heartbeat)
		defer ticker.Stop()
		for {
			select {
			case <-beating:
				return
			case <-ticker.C:
				o.send(&pb.Event{})
			}
		}
	}()
	defer func() {
		close(beating)
		<-quiet
	}()

	result, err := fn(ctx, o)
	if result == nil {
		result = &pb.Result{}
	}
	result.Error = rpc.FromError(err)
	o.send(&pb.Event{Kind: &pb.Event_Result{Result: result}})
	if in := result.GetInspection(); in != nil && o.lost() {
		// nobody knows of the open host
		sess.server.service.CancelOnboarding(ctx, api.OnboardingId(in.GetId()))
		sess.dropOnboarding(api.OnboardingId(in.GetId()))
	}
	return nil
}

// send sends e; a caller that is gone cancels the operation.
func (o *operation) send(e *pb.Event) {
	o.sending.Lock()
	defer o.sending.Unlock()
	if o.broken {
		return
	}
	if o.response != nil {
		// not every server can; then the session's end has to do
		_ = o.response.SetWriteDeadline(time.Now().Add(writeTimeout))
		defer func() { _ = o.response.SetWriteDeadline(time.Time{}) }()
	}
	if err := o.stream.Send(e); err != nil {
		o.broken = true
		o.cancel()
	}
}

func (o *operation) lost() bool {
	o.sending.Lock()
	defer o.sending.Unlock()
	return o.broken
}

// ask sends e and waits for its answer. It fails if the caller could not do
// what e asks for, was cancelled, or did not answer in time.
func (o *operation) ask(e *pb.Event) (*pb.AnswerRequest, error) {
	answer := make(chan *pb.AnswerRequest, 1)
	o.mu.Lock()
	o.next++
	e.Question = o.next
	o.questions[e.Question] = answer
	o.mu.Unlock()
	defer func() {
		o.mu.Lock()
		defer o.mu.Unlock()
		delete(o.questions, e.Question)
	}()

	o.send(e)
	timeout := time.NewTimer(answerTimeout)
	defer timeout.Stop()
	select {
	case a := <-answer:
		if a.GetError() != nil {
			return nil, rpc.Returned(rpc.ToError(a.GetError()), a.GetOrigin())
		}
		return a, nil
	case <-o.ctx.Done():
		return nil, o.ctx.Err()
	case <-timeout.C:
		return nil, context.DeadlineExceeded
	}
}

// answer hands a to the question it is for; one that waits no longer, or got
// its answer already, takes none.
func (o *operation) answer(a *pb.AnswerRequest) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if waiting := o.questions[a.GetQuestion()]; waiting != nil {
		waiting <- a
		delete(o.questions, a.GetQuestion())
	}
}

// *[operation] implements [api.UserRequester]
var _ api.UserRequester = (*operation)(nil)

// RequestText implements [api.UserRequester].
func (o *operation) RequestText(prompt fmt.Stringer) string {
	a, err := o.ask(&pb.Event{Kind: &pb.Event_TextQuestion{TextQuestion: &pb.TextQuestion{Prompt: rpc.FromText(prompt)}}})
	if err != nil {
		return ""
	}
	return a.GetText()
}

// RequestChoice implements [api.UserRequester].
func (o *operation) RequestChoice(question fmt.Stringer, choices []fmt.Stringer) int {
	a, err := o.ask(&pb.Event{Kind: &pb.Event_ChoiceQuestion{ChoiceQuestion: &pb.ChoiceQuestion{
		Question: rpc.FromText(question), Choices: rpc.Each(choices, rpc.FromText),
	}}})
	if err != nil {
		return -1
	}
	if _, ok := a.GetValue().(*pb.AnswerRequest_Choice); !ok || int(a.GetChoice()) >= len(choices) || a.GetChoice() < 0 {
		return -1
	}
	return int(a.GetChoice())
}

// progress forwards what fn reports about one account.
func (o *operation) progress(fn func(chan<- api.ProgressAccount) error) error {
	return forward(func(p api.ProgressAccount) {
		o.send(&pb.Event{Kind: &pb.Event_Progress{Progress: rpc.FromProgress(p)}})
	}, fn)
}

// accountsProgress forwards what fn reports about several accounts, each time
// only those that changed: with many accounts it is most of the traffic.
func (o *operation) accountsProgress(fn func(chan<- api.ProgressAccounts) error) error {
	sent := map[int64]*pb.AccountsProgress_Account{}
	return forward(func(p api.ProgressAccounts) {
		changed := rpc.FromAccountsProgress(p)
		for id, a := range changed.Accounts {
			if before, ok := sent[id]; ok && proto.Equal(before, a) {
				delete(changed.Accounts, id)
			} else {
				sent[id] = a
			}
		}
		o.send(&pb.Event{Kind: &pb.Event_AccountsProgress{AccountsProgress: changed}})
	}, fn)
}

func forward[P any](send func(P), fn func(chan<- P) error) error {
	progress := make(chan P)
	forwarded := make(chan struct{})
	go func() {
		defer close(forwarded)
		for p := range progress {
			send(p)
		}
	}()
	defer func() {
		close(progress)
		<-forwarded
	}()
	return fn(progress)
}

// handover is a writer whose Write returns once the caller's writer took p.
type handover struct{ o *operation }

func (w handover) Write(p []byte) (int, error) {
	if _, err := w.o.ask(&pb.Event{Kind: &pb.Event_Output{Output: &pb.Output{Data: p}}}); err != nil {
		return 0, err
	}
	return len(p), nil
}

// output is a writer that does not wait for the caller's; use it buffered.
type output struct{ o *operation }

func (w output) Write(p []byte) (int, error) {
	if err := w.o.ctx.Err(); err != nil {
		return 0, err
	}
	w.o.send(&pb.Event{Kind: &pb.Event_Output{Output: &pb.Output{Data: p}}})
	return len(p), nil
}

// writeAll runs fn with a buffered [output].
func (o *operation) writeAll(fn func(io.Writer) error) error {
	w := bufio.NewWriterSize(output{o}, 256<<10)
	if err := fn(w); err != nil {
		return err
	}
	return w.Flush()
}

// input reads from the caller's reader, part by part.
type input struct {
	o    *operation
	left []byte
	end  bool
}

func (r *input) Read(p []byte) (int, error) {
	for len(r.left) == 0 {
		if r.end {
			return 0, io.EOF
		}
		a, err := r.o.ask(&pb.Event{Kind: &pb.Event_InputRequest{InputRequest: &pb.InputRequest{}}})
		if err != nil {
			return 0, err
		}
		if a.GetInput() == nil {
			return 0, errors.New("the answer holds no input")
		}
		r.left, r.end = a.GetInput().GetData(), a.GetInput().GetEnd()
	}
	n := copy(p, r.left)
	r.left = r.left[n:]
	return n, nil
}

// agent is the caller's SSH agent; it has no keys if there is none.
type agent struct{ o *operation }

func (g agent) Keys() ([][]byte, error) {
	a, err := g.o.ask(&pb.Event{Kind: &pb.Event_AgentKeysRequest{AgentKeysRequest: &pb.AgentKeysRequest{}}})
	if err != nil {
		return nil, err
	}
	return a.GetAgentKeys().GetKeys(), nil
}

func (g agent) Sign(key, data []byte, algorithm string) ([]byte, error) {
	a, err := g.o.ask(&pb.Event{Kind: &pb.Event_AgentSignRequest{AgentSignRequest: &pb.AgentSignRequest{Key: key, Data: data, Algorithm: algorithm}}})
	if err != nil {
		return nil, err
	}
	return a.GetSignature(), nil
}
