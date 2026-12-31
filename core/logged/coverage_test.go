// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package logged

import (
	"go/ast"
	"go/parser"
	"go/token"
	"reflect"
	"testing"

	"github.com/toeirei/keymaster/v2/api"
)

// passThrough are the methods Service leaves unlogged: they neither change
// data nor touch a host.
var passThrough = map[string]bool{
	"Close":                 true,
	"GetPublicKey":          true,
	"GetPublicKeys":         true,
	"ListPublicKeys":        true,
	"ListAccountKeys":       true,
	"GetAccount":            true,
	"GetAccounts":           true,
	"ListAccounts":          true,
	"ListAccountsDirty":     true,
	"ListKeyAccounts":       true,
	"ListAccountAccess":     true,
	"AccountHostInfo":       true,
	"ListServers":           true,
	"ListAccountHealth":     true,
	"IsAccountDirty":        true,
	"ListTags":              true,
	"ListRules":             true,
	"ListAuditLogs":         true,
	"ListConnectorKeys":     true,
	"ConnectorSecretFields": true,
	"ServerFingerprint":     true,
	"ListDevices":           true,
	"ListDeviceAuditLogs":   true,
	"DeviceActivity":        true,
	"PreviewRollback":       true,
	// they change no data; an editor would log all the time
	"LeaseRecord":  true,
	"RenewLease":   true,
	"ReleaseLease": true,
	// stores nothing and touches no host; InspectHost, which uses it, is logged
	"NewBootstrapKey": true,
}

// TestEveryMethodIsDecided makes adding a method to api.Service a choice:
// the embedding would pass it through unlogged without a word.
func TestEveryMethodIsDecided(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "logged.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	wrapped := map[string]bool{}
	for _, decl := range file.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv != nil {
			wrapped[fn.Name.Name] = true
		}
	}
	iface := reflect.TypeFor[api.Service]()
	for name := range passThrough {
		if _, ok := iface.MethodByName(name); !ok {
			t.Errorf("pass-through %s is not a api.Service method", name)
		}
	}
	for i := range iface.NumMethod() {
		name := iface.Method(i).Name
		switch {
		case wrapped[name] && passThrough[name]:
			t.Errorf("%s is wrapped and listed as pass-through", name)
		case !wrapped[name] && !passThrough[name]:
			t.Errorf("%s is neither wrapped nor listed as pass-through: log it if it changes data or touches a host", name)
		}
	}
}
