// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.
package server

// critical tells for each call whether a stolen device could do harm with it
// that cannot be taken back: it gives access or hands out secrets. What only
// takes access away, or can be undone, is free.
var critical = map[string]bool{
	"CreatePublicKey": true, "AddPublicKey": true,
	// they may extend an expiry, or change tags, which rules hang on
	"UpdatePublicKey": true, "EditPublicKey": true, "SetPublicKeyTags": true, "ChangeKeyTags": true,
	"SetAccountTags": true, "ChangeAccountTags": true,
	"EditTag": true, "RenameTag": true, "MergeTags": true,
	"CreateRule": true, "UpdateRule": true, "ChangeRules": true,
	// they may point an account at another host
	"UpdateAccount": true, "EditAccount": true,
	"DeleteAccounts": true, "DecommissionAccount": true,
	"CreateAccountTransfer": true, "ExportData": true, "ImportData": true, "MaintainDatabase": true,
	"AddDevice": true, "LockDevice": true, "UnlockDevice": true, "RemoveDevice": true, "RollbackDevice": true, "SetServerPassword": true, "CreateAdminLink": true,

	"OpenSession": false, "KeepAlive": false, "CloseSession": false, "StartLogin": false, "Login": false, "Unlock": false,
	"Answer": false, "Cancel": false,
	"GetPublicKey": false, "GetPublicKeys": false, "ListPublicKeys": false, "ListAccountKeys": false,
	"GetAccount": false, "GetAccounts": false, "ListAccounts": false, "ListAccountsDirty": false, "ListKeyAccounts": false,
	"ListAccountAccess": false, "AccountHostInfo": false, "ListServers": false, "ListAccountHealth": false, "IsAccountDirty": false,
	"ServerFingerprint": false, "ListDevices": false, "ListDeviceAuditLogs": false, "DeviceActivity": false, "PreviewRollback": false,
	"ListTags": false, "ListRules": false, "ListAuditLogs": false, "ListConnectorKeys": false, "ConnectorSecretFields": false,
	"LeaseRecord": false, "RenewLease": false, "ReleaseLease": false,
	"DeletePublicKeys": false, "DeleteRule": false, "DeleteRules": false, "UpdateTag": false, "DeleteTags": false,
	"CreateAccount": false, "AddAccount": false, "SetAccountActive": false, "SetAccountsActive": false,
	"NewBootstrapKey": false, "InspectHost": false, "ProbeOnboarding": false, "OnboardAccount": false, "CancelOnboarding": false,
	"DeployAccount": false, "DeployAccounts": false, "VerifyAccount": false, "VerifyAccounts": false,
	"RotateAccountKey": false, "RotateAccountKeys": false, "ProbeAccount": false,
}

// serverOnly are calls no paired device may make, with or without the
// password: they hand out every secret, or replace everything at once.
var serverOnly = map[string]bool{"ExportData": true, "ImportData": true}

// rotateAll is another one, except for the devices in [Remote.RotateAll].
const rotateAll = "RotateAccountKeys"

// setPassword needs the password itself, not only a device that gave it: whoever
// has a stolen one could shut the others out.
const setPassword = "SetServerPassword"

// Critical tells whether a call needs more than a paired device; one that
// nobody decided about does.
func Critical(call string) bool {
	needs, decided := critical[call]
	return needs || !decided
}
