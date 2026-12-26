// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package remote

import (
	"context"
	"errors"
	"io"
	"maps"
	"sync"
	"time"

	"connectrpc.com/connect"
	"github.com/toeirei/keymaster/v2/api/rpc"
	pb "github.com/toeirei/keymaster/v2/api/rpc/gen/keymaster/v1"
	"github.com/toeirei/keymaster/v2/client"
	"github.com/toeirei/keymaster/v2/connector"
	"github.com/toeirei/keymaster/v2/i18n"
)

const (
	// silence is how long a stream may say nothing, not even a heartbeat,
	// before the connection counts as lost.
	silence = 60 * time.Second
	// maxInput is the largest part of an import; proxies often refuse
	// requests over 1 MB.
	maxInput = 512 << 10
	// cancelTimeout bounds asking the server to stop an operation.
	cancelTimeout = 10 * time.Second
)

// side is this side of an operation: who answers its questions and where its
// progress and output go. What an operation does not use is nil.
type side struct {
	requester client.UserRequester
	progress  chan<- client.ProgressAccount
	accounts  chan<- client.ProgressAccounts
	in        io.Reader
	out       io.Writer
	// agent finds the SSH agent, once it is needed.
	agent func() connector.Agent
}

// run is a running operation.
type run struct {
	side
	c         *Client
	ctx       context.Context // of the stream and all calls about it
	operation uint64
	hangUp    context.CancelFunc
	// asked are the questions being answered.
	asked sync.WaitGroup
	// sent is the progress of all accounts; the server sends changes only.
	sent map[client.AccountId]*client.ProgressAccountWithError
	// outErr is why the output could not be written.
	outErr error

	mu   sync.Mutex
	errs []error // sent to the server, numbered from 1
}

// operate runs an operation until its result is there. Cancelling ctx asks
// the server to stop, which may first have to put a host in order; until then
// progress goes on.
func operate[Req any](ctx context.Context, c *Client, method func(context.Context, *Req) (*connect.ServerStreamForClient[pb.Event], error), r *Req, s side) (*pb.Result, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if s.agent == nil {
		s.agent = sync.OnceValue(c.options.Agent)
	}
	var result *pb.Result
	var err error
	unknown := c.inSession(ctx, func(session context.Context) error {
		streamCtx, hangUp := context.WithCancel(context.WithoutCancel(session))
		defer hangUp()
		o := &run{side: s, c: c, ctx: streamCtx, hangUp: hangUp, sent: map[client.AccountId]*client.ProgressAccountWithError{}}
		result, err = follow(ctx, o, func() (*connect.ServerStreamForClient[pb.Event], error) { return method(streamCtx, r) })
		if errors.Is(err, rpc.ErrSessionUnknown) && o.operation == 0 {
			return err
		}
		return nil
	})
	if unknown != nil {
		return nil, unknown
	}
	return result, err
}

func follow(ctx context.Context, o *run, start func() (*connect.ServerStreamForClient[pb.Event], error)) (*pb.Result, error) {
	watchdog := time.AfterFunc(silence, o.hangUp)
	defer watchdog.Stop()
	defer o.asked.Wait()
	stream, err := start()
	if err != nil {
		return nil, failure(ctx, err)
	}
	defer func() { _ = stream.Close() }()

	cancelled := func() bool { return true }
	defer func() { cancelled() }()
	for stream.Receive() {
		watchdog.Reset(silence)
		e := stream.Msg()
		switch kind := e.GetKind().(type) {
		case *pb.Event_Started:
			o.operation = kind.Started.GetOperation()
			cancelled = context.AfterFunc(ctx, o.cancel)
		case *pb.Event_Progress:
			if o.progress != nil {
				o.progress <- rpc.ToProgress(kind.Progress)
			}
		case *pb.Event_AccountsProgress:
			maps.Copy(o.sent, rpc.ToAccountsProgress(kind.AccountsProgress).Accounts)
			if o.accounts != nil {
				o.accounts <- client.ProgressAccounts{Accounts: o.sent}.Clone()
			}
		case *pb.Event_Output:
			if e.GetQuestion() != 0 {
				o.answer(e)
			} else {
				o.write(kind.Output.GetData())
			}
		case *pb.Event_Result:
			if o.outErr != nil {
				return nil, o.outErr
			}
			return kind.Result, rpc.ToErrorFrom(kind.Result.GetError(), o.own)
		case nil: // a heartbeat
		default:
			o.answer(e)
		}
	}
	if o.outErr != nil {
		return nil, o.outErr
	}
	if o.operation == 0 {
		return nil, failure(ctx, orEnded(stream.Err()))
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return nil, i18n.WrapError(failure(ctx, orEnded(stream.Err())), "errors.client.connection_lost")
}

// orEnded is err, or that the stream ended without one.
func orEnded(err error) error {
	if err == nil {
		return io.ErrUnexpectedEOF
	}
	return err
}

// cancel asks the server to stop; if it does not hear, the closed stream has
// to tell it.
func (o *run) cancel() {
	ctx, done := context.WithTimeout(o.ctx, cancelTimeout)
	defer done()
	if _, err := o.c.rpc.Cancel(ctx, &pb.CancelRequest{Operation: o.operation}); err != nil {
		o.hangUp()
	}
}

func (o *run) write(data []byte) {
	if o.outErr != nil {
		return
	}
	if _, err := o.out.Write(data); err != nil {
		o.outErr = err
		// the rest has nowhere to go
		go o.cancel()
	}
}

// own finds an error this side sent.
func (o *run) own(origin uint32) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if origin == 0 || int(origin) > len(o.errs) {
		return nil
	}
	return o.errs[origin-1]
}

// answer replies to e while the stream goes on.
func (o *run) answer(e *pb.Event) {
	o.asked.Go(func() {
		a, err := o.reply(e)
		if err != nil {
			o.mu.Lock()
			o.errs = append(o.errs, err)
			a = &pb.AnswerRequest{Error: rpc.FromError(err), Origin: uint32(len(o.errs))}
			o.mu.Unlock()
		}
		a.Operation, a.Question = o.operation, e.GetQuestion()
		// the operation waits for it, and takes each answer once only
		for range 3 {
			if _, err = o.c.rpc.Answer(o.ctx, a); err == nil || o.ctx.Err() != nil {
				return
			}
			select {
			case <-o.ctx.Done():
				return
			case <-time.After(time.Second):
			}
		}
		o.hangUp()
	})
}

var errNotExpected = errors.New("the server asked for something this operation does not need")

func (o *run) reply(e *pb.Event) (*pb.AnswerRequest, error) {
	switch kind := e.GetKind().(type) {
	case *pb.Event_TextQuestion:
		if o.requester != nil {
			return &pb.AnswerRequest{Value: &pb.AnswerRequest_Text{Text: o.requester.RequestText(rpc.ToText(kind.TextQuestion.GetPrompt()))}}, nil
		}
	case *pb.Event_ChoiceQuestion:
		if o.requester != nil {
			choice := o.requester.RequestChoice(rpc.ToText(kind.ChoiceQuestion.GetQuestion()), rpc.Each(kind.ChoiceQuestion.GetChoices(), rpc.ToText))
			return &pb.AnswerRequest{Value: &pb.AnswerRequest_Choice{Choice: int32(choice)}}, nil
		}
	case *pb.Event_Output:
		if o.out != nil {
			if _, err := o.out.Write(kind.Output.GetData()); err != nil {
				return nil, err
			}
			return &pb.AnswerRequest{}, nil
		}
	case *pb.Event_InputRequest:
		if o.in != nil {
			part := make([]byte, maxInput)
			n, err := io.ReadFull(o.in, part)
			end := errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)
			if err != nil && !end {
				return nil, err
			}
			return &pb.AnswerRequest{Value: &pb.AnswerRequest_Input{Input: &pb.Input{Data: part[:n], End: end}}}, nil
		}
	case *pb.Event_AgentKeysRequest:
		var keys [][]byte
		if a := o.agent(); a != nil {
			var err error
			if keys, err = a.Keys(); err != nil {
				return nil, err
			}
		}
		return &pb.AnswerRequest{Value: &pb.AnswerRequest_AgentKeys{AgentKeys: &pb.AgentKeys{Keys: keys}}}, nil
	case *pb.Event_AgentSignRequest:
		if a := o.agent(); a != nil {
			signature, err := a.Sign(kind.AgentSignRequest.GetKey(), kind.AgentSignRequest.GetData(), kind.AgentSignRequest.GetAlgorithm())
			if err != nil {
				return nil, err
			}
			return &pb.AnswerRequest{Value: &pb.AnswerRequest_Signature{Signature: signature}}, nil
		}
	}
	return nil, errNotExpected
}
