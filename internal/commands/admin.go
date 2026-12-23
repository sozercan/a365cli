package commands

import "errors"

// AdminCmd groups M365 admin subcommands.
type AdminCmd struct {
	SearchUsers  Tool[userSearch]    `cmd:"" name:"search-users" help:"Search for users in the tenant" tool:"mcp_Admin365_SearchUserTools" summary:"search users"`
	ListLicenses Tool[struct{}]      `cmd:"" name:"list-licenses" help:"List available licenses" tool:"mcp_Admin365_ListLicenseTools" summary:"list licenses"`
	SetLicense   Tool[licenseChange] `cmd:"" name:"set-license" help:"Add or remove licenses for a user" tool:"mcp_Admin365_LicenseMgmtTools" summary:"add {addLicenses:len} and remove {removeLicenses:len} license(s) for user {userId}" done:"Licenses updated"`
}

type userSearch struct {
	Query string `arg:"" help:"Search term (name, email, etc.)" json:"searchTerm"`
}

func (*userSearch) prepare(op *Operation) error {
	op.Args["ConsistencyLevel"] = "eventual" // the only value; the server requires it anyway
	return nil
}

type licenseChange struct {
	UserID string   `arg:"" help:"User UPN (email)" json:"userId" preview:"userId"`
	Add    []string `help:"License SKU IDs to add" json:"-" preview:"addLicenseCount,len"`
	Remove []string `help:"License SKU IDs to remove" json:"removeLicenses" preview:"removeLicenseCount,len"`
}

func (l *licenseChange) prepare(op *Operation) error {
	if len(l.Add) == 0 && len(l.Remove) == 0 {
		return errors.New("nothing to update; pass --add or --remove")
	}
	add := []any{}
	for _, sku := range l.Add {
		add = append(add, object{"skuId": sku})
	}
	op.Args["addLicenses"] = add
	return nil
}

// Admin365Cmd groups all Admin365 subcommands.
type Admin365Cmd struct {
	BulkAdd Tool[struct {
		FileContent string `arg:"" help:"CSV or JSON content with users to add" json:"fileContent" preview:"contentBytes,len" lines:"lineCount"`
	}] `cmd:"" name:"bulk-add" help:"Bulk add users to tenant" tool:"BulkAddUsers" summary:"bulk add users to tenant" done:"Users added"`
	AgentAccess   Tool[struct{}]       `cmd:"" name:"agent-access" help:"Get agent access settings" tool:"GetWhoCanAccessAgentsSettings" summary:"get agent access settings"`
	AgentSharing  Tool[struct{}]       `cmd:"" name:"agent-sharing" help:"Get agent sharing settings" tool:"GetWhoCanShareAgentsOrgWideSettings" summary:"get agent sharing settings"`
	MsApps        Tool[struct{}]       `cmd:"" name:"ms-apps" help:"Get Microsoft apps install settings" tool:"GetCanInstallMicrosoftAppsAndAgentsSettings" summary:"get Microsoft apps settings"`
	ThirdParty    Tool[struct{}]       `cmd:"" name:"third-party" help:"Get third-party apps settings" tool:"GetCanInstallThirdPartyAppsAndAgentsSettings" summary:"get third-party apps settings"`
	LobApps       Tool[struct{}]       `cmd:"" name:"lob-apps" help:"Get LOB apps settings" tool:"GetCanInstallLOBAppsAndAgentsSettings" summary:"get LOB apps settings"`
	SetAccess     Tool[accessSetting]  `cmd:"" name:"set-access" help:"Update agent access settings" tool:"UpdateWhoCanAccessAgentsSettings" summary:"update agent access to {accessLevel:q}" done:"Agent access updated"`
	SetSharing    Tool[accessSetting]  `cmd:"" name:"set-sharing" help:"Update agent sharing settings" tool:"UpdateWhoCanShareAgentsOrgWideSettings" summary:"update agent sharing to {accessLevel:q}" done:"Agent sharing updated"`
	SetMsApps     Tool[installSetting] `cmd:"" name:"set-ms-apps" help:"Update Microsoft apps settings" tool:"UpdateCanInstallMicrosoftAppsAndAgentsSettings" summary:"update Microsoft apps install to {allowed}" done:"Microsoft apps settings updated"`
	SetThirdParty Tool[installSetting] `cmd:"" name:"set-third-party" help:"Update third-party apps settings" tool:"UpdateCanInstallThirdPartyAppsAndAgentsSettings" summary:"update third-party apps install to {allowed}" done:"Third-party apps settings updated"`
	SetLobApps    Tool[installSetting] `cmd:"" name:"set-lob-apps" help:"Update LOB apps settings" tool:"UpdateCanInstallLOBAppsAndAgentsSettings" summary:"update LOB apps install to {allowed}" done:"LOB apps settings updated"`
	Readiness     Tool[struct{}]       `cmd:"" name:"copilot-readiness" help:"Check Copilot readiness" tool:"GetCopilotReadiness" summary:"get Copilot readiness"`
	CopilotStatus Tool[struct{}]       `cmd:"" name:"copilot-status" help:"Get Copilot admin settings" tool:"GetCopilotAdminSettings" summary:"get Copilot admin settings"`
	SetCopilot    Tool[struct {
		IsEnabled string `arg:"" help:"Whether Copilot is enabled (true/false)" json:"isEnabled" preview:"isEnabled"`
	}] `cmd:"" name:"set-copilot" help:"Enable/disable Copilot for admins" tool:"UpdateCopilotAdminSettings" summary:"update Copilot admin setting to isEnabled={isEnabled}" done:"Copilot admin settings updated"`
}

type accessSetting struct {
	AccessLevel string `arg:"" help:"Access level to set" json:"accessLevel" preview:"accessLevel"`
}

type installSetting struct {
	Allowed string `arg:"" help:"Whether to allow (true/false)" json:"allowed" preview:"allowed"`
}
