// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package rpc

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/toeirei/keymaster/v2/api"
	pb "github.com/toeirei/keymaster/v2/api/rpc/gen/keymaster/v1"
	"github.com/toeirei/keymaster/v2/i18n"
	"github.com/toeirei/keymaster/v2/internal/errcat"
	"google.golang.org/protobuf/proto"
)

// overWire sends m through its encoding.
func overWire[T proto.Message](t *testing.T, m T) T {
	t.Helper()
	b, err := proto.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	got := m.ProtoReflect().New().Interface()
	if err := proto.Unmarshal(b, got); err != nil {
		t.Fatal(err)
	}
	return got.(T)
}

// fill sets every field of v to a value of its own, counting with n.
func fill(v reflect.Value, n *int) {
	*n++
	switch v.Interface().(type) {
	case time.Time:
		v.Set(reflect.ValueOf(time.Unix(int64(*n), 0).UTC()))
		return
	case error:
		v.Set(reflect.ValueOf(api.ErrBusy))
		return
	}
	switch v.Kind() {
	case reflect.Struct:
		for i := range v.NumField() {
			fill(v.Field(i), n)
		}
	case reflect.Slice:
		v.Set(reflect.MakeSlice(v.Type(), 2, 2))
		fill(v.Index(0), n)
		fill(v.Index(1), n)
	case reflect.Map:
		v.Set(reflect.MakeMap(v.Type()))
		key, value := reflect.New(v.Type().Key()).Elem(), reflect.New(v.Type().Elem()).Elem()
		fill(key, n)
		fill(value, n)
		v.SetMapIndex(key, value)
	case reflect.Pointer:
		v.Set(reflect.New(v.Type().Elem()))
		fill(v.Elem(), n)
	case reflect.String:
		v.SetString(fmt.Sprint("s", *n))
	case reflect.Bool:
		v.SetBool(true)
	case reflect.Float64:
		v.SetFloat(float64(*n))
	case reflect.Int:
		v.SetInt(int64(*n))
	case reflect.Interface:
		if v.Type() == reflect.TypeFor[error]() {
			v.Set(reflect.ValueOf(api.ErrBusy))
			return
		}
		v.Set(reflect.ValueOf(i18n.RawText(fmt.Sprint("t", *n))))
	default:
		panic("fill: " + v.Type().String())
	}
}

func roundTrip[A any, B proto.Message](t *testing.T, from func(A) B, to func(B) A) {
	t.Helper()
	var want, zero A
	n := 0
	fill(reflect.ValueOf(&want).Elem(), &n)
	if got := to(overWire(t, from(want))); !reflect.DeepEqual(got, want) {
		t.Errorf("%T:\n got %+v\nwant %+v", want, got, want)
	}
	// must not panic
	to(overWire(t, from(zero)))
}

// Each field of a record has to arrive, also one added later.
func TestRecordsArriveWhole(t *testing.T) {
	roundTrip(t, FromPublicKey, ToPublicKey)
	roundTrip(t, FromAccount, ToAccount)
	roundTrip(t, FromAccountData, ToAccountData)
	roundTrip(t, FromAccess, ToAccess)
	roundTrip(t, FromDifference, ToDifference)
	roundTrip(t, FromHostInfo, ToHostInfo)
	roundTrip(t, FromServer, ToServer)
	roundTrip(t, FromAccountHealth, ToAccountHealth)
	roundTrip(t, FromTag, ToTag)
	roundTrip(t, FromRule, ToRule)
	roundTrip(t, FromAuditLog, ToAuditLog)
	roundTrip(t, FromHostInspection, ToHostInspection)
	roundTrip(t, FromOnboardingProbe, ToOnboardingProbe)
	roundTrip(t, FromProgress, ToProgress)
	roundTrip(t, FromAccountsProgress, ToAccountsProgress)
	roundTrip(t, FromRecord, ToRecord)
}

func TestTextsFollowTheLanguageOfTheReceiver(t *testing.T) {
	t.Cleanup(func() { i18n.SetLang("en") })
	texts := []fmt.Stringer{
		i18n.Text("all"),
		i18n.Text("dashboard.need_deploy", 7),
		i18n.Text("errors.client.transfer_ttl_invalid", 90*time.Minute),
		i18n.Text("errors.client.account_not_found", api.AccountId(3)),
		i18n.Join(", ", i18n.Text("all"), i18n.RawText("50% \u00e4")),
		api.Record{Kind: api.TagRecord, Name: "web"}.Label(),
	}
	for _, text := range texts {
		got := ToText(overWire(t, FromText(text)))
		for _, lang := range []string{"en", "de"} {
			i18n.SetLang(lang)
			if got.String() != text.String() {
				t.Errorf("%s: %q, want %q", lang, got, text)
			}
		}
	}
	if got := ToText(overWire(t, FromText(i18n.RawText("caf\xe9")))); got.String() != "caf\uFFFD" {
		t.Errorf("invalid text arrived as %q", got)
	}
}

func TestErrorsKeepTheirIdentity(t *testing.T) {
	t.Cleanup(func() { i18n.SetLang("en") })
	refused := &net.OpError{Op: "dial", Err: errors.New("refused")}
	for _, c := range []struct {
		err      error
		is       error
		category string
	}{
		{context.Canceled, context.Canceled, "canceled"},
		{fmt.Errorf("read: %w", context.DeadlineExceeded), context.DeadlineExceeded, "timeout"},
		{i18n.WrapError(api.ErrBusy, "errors.client.record_busy", "x", "anna"), api.ErrBusy, "other"},
		{i18n.WrapError(fmt.Errorf("dial: %w", refused), "errors.client.rotate_store"), nil, "network"},
		{&fs.PathError{Op: "open", Path: "x", Err: syscall.ENOENT}, fs.ErrNotExist, "not_found"},
		{errors.Join(errors.New("a"), i18n.WrapError(os.ErrPermission, "errors.client.audit_write_failed")), fs.ErrPermission, "permission_denied"},
		{api.ErrLocked, api.ErrLocked, "other"},
		{errors.New("plain"), nil, "other"},
	} {
		got := ToError(overWire(t, FromError(c.err)))
		if got.Error() != c.err.Error() {
			t.Errorf("text %q, want %q", got, c.err)
		}
		if c.is != nil && !errors.Is(got, c.is) {
			t.Errorf("%v is no longer %v", got, c.is)
		}
		if category := errcat.Of(got); category != c.category {
			t.Errorf("%v has category %s, want %s", got, category, c.category)
		}
		if errors.Is(got, api.ErrLeaseLost) {
			t.Errorf("%v became another error", got)
		}
	}

	// rendered where it arrives
	got := ToError(overWire(t, FromError(i18n.NewError("errors.client.account_not_found", 3))))
	i18n.SetLang("de")
	if want := i18n.T("errors.client.account_not_found", 3); got.Error() != want {
		t.Errorf("%q, want %q", got, want)
	}
	// a message this side does not know
	if got := ToError(&pb.Error{Text: "from later", Message: &pb.Message{Id: "errors.of.the.future"}}); got.Error() != "from later" {
		t.Errorf("unknown message became %q", got)
	}
	if ToError(FromError(nil)) != nil {
		t.Error("no error became one")
	}
}

func TestAnErrorReturnsToItsSender(t *testing.T) {
	mine := errors.New("disk full")
	there := ToError(overWire(t, FromError(mine)))
	back := overWire(t, FromError(i18n.WrapError(fmt.Errorf("write: %w", Returned(there, 4)), "errors.client.rotate_store")))
	got := ToErrorFrom(back, func(origin uint32) error {
		if origin == 4 {
			return mine
		}
		return nil
	})
	if !errors.Is(got, mine) || !strings.Contains(got.Error(), "write: disk full") {
		t.Errorf("%v is not the error sent", got)
	}
}
