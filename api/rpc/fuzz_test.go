// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

package rpc_test

import (
	"testing"

	"github.com/toeirei/keymaster/v2/api/rpc"
	pb "github.com/toeirei/keymaster/v2/api/rpc/gen/keymaster/v1"
	"github.com/toeirei/keymaster/v2/i18n"
	"google.golang.org/protobuf/proto"
)

// round reads raw as an M and converts it back and forth: whatever the other
// side sends breaks nothing, and what was understood once is sent the same.
func round[M any, P interface {
	*M
	proto.Message
}, T any](t *testing.T, raw []byte, to func(P) T, from func(T) P) {
	t.Helper()
	m := P(new(M))
	if proto.Unmarshal(raw, m) != nil {
		return
	}
	first := from(to(m))
	if second := from(to(first)); !proto.Equal(first, second) {
		t.Fatalf("%T is not stable:\n%v\n%v", m, first, second)
	}
}

func FuzzWire(f *testing.F) {
	add := func(m proto.Message) {
		raw, err := proto.Marshal(m)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(raw)
	}
	add(rpc.FromError(i18n.WrapError(i18n.NewError("errors.client.port_invalid", 7), "errors.client.backup_invalid")))
	add(rpc.FromText(i18n.Join(", ", i18n.RawText("a"), i18n.Text("errors.client.port_invalid", 7))))
	add(&pb.Error{Text: "x", Code: "network", WrapsLast: true, Message: &pb.Message{Id: "errors.client.port_invalid", Args: []*pb.Value{{}, nil}}})
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, raw []byte) {
		round(t, raw, rpc.ToAccount, rpc.FromAccount)
		round(t, raw, rpc.ToAccountData, rpc.FromAccountData)
		round(t, raw, rpc.ToPublicKey, rpc.FromPublicKey)
		round(t, raw, rpc.ToRule, rpc.FromRule)
		round(t, raw, rpc.ToTag, rpc.FromTag)
		round(t, raw, rpc.ToAccess, rpc.FromAccess)
		round(t, raw, rpc.ToAuditLog, rpc.FromAuditLog)
		round(t, raw, rpc.ToAccountHealth, rpc.FromAccountHealth)
		round(t, raw, rpc.ToDevice, rpc.FromDevice)
		round(t, raw, rpc.ToRollback, rpc.FromRollback)
		round(t, raw, rpc.ToHostInspection, rpc.FromHostInspection)
		round(t, raw, rpc.ToOnboardingProbe, rpc.FromOnboardingProbe)
		round(t, raw, rpc.ToProgress, rpc.FromProgress)
		round(t, raw, rpc.ToAccountsProgress, rpc.FromAccountsProgress)
		round(t, raw, rpc.ToRecord, rpc.FromRecord)
		var e pb.Error
		if proto.Unmarshal(raw, &e) == nil {
			if err := rpc.ToError(&e); err != nil {
				_ = err.Error()
				_ = rpc.FromError(err)
			}
		}
		var text pb.Text
		if proto.Unmarshal(raw, &text) == nil {
			if s := rpc.ToText(&text); s != nil {
				_ = s.String()
			}
		}
	})
}
