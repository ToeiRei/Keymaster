// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// Package rpc is the wire format of the API: generated code for the calls of
// [api.Service] and the conversion of its records, texts and errors. The
// server and the client at the other end share it.
package rpc

import (
	"fmt"
	"reflect"
	"strings"
	"time"

	pb "github.com/toeirei/keymaster/v2/api/rpc/gen/keymaster/v1"
	"github.com/toeirei/keymaster/v2/i18n"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// valid makes s fit for the wire, which takes UTF-8 only; hosts send anything.
func valid(s string) string { return strings.ToValidUTF8(s, "\uFFFD") }

// FromText converts a text; one that is not translated travels as it is.
func FromText(s fmt.Stringer) *pb.Text {
	switch s := s.(type) {
	case nil:
		return nil
	case i18n.Joined:
		parts := make([]*pb.Text, 0, len(s.Parts()))
		for _, p := range s.Parts() {
			parts = append(parts, FromText(p))
		}
		return &pb.Text{Kind: &pb.Text_Joined{Joined: &pb.Joined{Separator: valid(s.Separator()), Parts: parts}}}
	case i18n.Localized:
		return &pb.Text{Kind: &pb.Text_Message{Message: fromMessage(s)}}
	}
	return &pb.Text{Kind: &pb.Text_Raw{Raw: valid(s.String())}}
}

// ToText converts a text back, rendered in the language of this side; nil
// for none.
func ToText(t *pb.Text) fmt.Stringer {
	switch t := t.GetKind().(type) {
	case *pb.Text_Joined:
		parts := make([]fmt.Stringer, len(t.Joined.GetParts()))
		for i, p := range t.Joined.GetParts() {
			if parts[i] = ToText(p); parts[i] == nil {
				parts[i] = i18n.RawText("")
			}
		}
		return i18n.Join(t.Joined.GetSeparator(), parts...)
	case *pb.Text_Message:
		return i18n.Text(t.Message.GetId(), toArgs(t.Message)...)
	case *pb.Text_Raw:
		return i18n.RawText(t.Raw)
	}
	return nil
}

func fromMessage(m i18n.Localized) *pb.Message {
	args := m.Args()
	values := make([]*pb.Value, len(args))
	for i, arg := range args {
		values[i] = fromArg(arg)
	}
	return &pb.Message{Id: m.MessageID(), Args: values}
}

func toArgs(m *pb.Message) []any {
	args := make([]any, len(m.GetArgs()))
	for i, v := range m.GetArgs() {
		args[i] = toArg(v)
	}
	return args
}

// fromArg converts a printf argument to one that prints the same.
func fromArg(arg any) *pb.Value {
	switch arg := arg.(type) {
	case nil:
		return &pb.Value{}
	case error:
		return &pb.Value{Kind: &pb.Value_Error{Error: FromError(arg)}}
	case time.Time:
		return &pb.Value{Kind: &pb.Value_Time{Time: timestamppb.New(arg)}}
	case time.Duration:
		return &pb.Value{Kind: &pb.Value_Duration{Duration: durationpb.New(arg)}}
	case fmt.Stringer:
		return &pb.Value{Kind: &pb.Value_Text{Text: FromText(arg)}}
	}
	switch v := reflect.ValueOf(arg); {
	case v.Kind() == reflect.String:
		return &pb.Value{Kind: &pb.Value_String_{String_: valid(v.String())}}
	case v.CanInt():
		return &pb.Value{Kind: &pb.Value_Int{Int: v.Int()}}
	case v.CanUint():
		return &pb.Value{Kind: &pb.Value_Int{Int: int64(v.Uint())}}
	case v.CanFloat():
		return &pb.Value{Kind: &pb.Value_Double{Double: v.Float()}}
	case v.Kind() == reflect.Bool:
		return &pb.Value{Kind: &pb.Value_Bool{Bool: v.Bool()}}
	}
	return &pb.Value{Kind: &pb.Value_String_{String_: valid(fmt.Sprint(arg))}}
}

func toArg(v *pb.Value) any {
	switch v := v.GetKind().(type) {
	case *pb.Value_String_:
		return v.String_
	case *pb.Value_Int:
		return v.Int
	case *pb.Value_Double:
		return v.Double
	case *pb.Value_Bool:
		return v.Bool
	case *pb.Value_Time:
		return v.Time.AsTime()
	case *pb.Value_Duration:
		return v.Duration.AsDuration()
	case *pb.Value_Text:
		return ToText(v.Text)
	case *pb.Value_Error:
		return ToError(v.Error)
	}
	return nil
}
