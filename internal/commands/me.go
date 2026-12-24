package commands

// MeCmd groups user/profile subcommands.
type MeCmd struct {
	Whoami Tool[struct{}] `cmd:"" help:"Get your own profile details" tool:"GetMyDetails" summary:"get my details"`
	Get    Tool[struct {
		User string `arg:"" help:"User UPN (email) or ID" json:"userIdentifier"`
	}] `cmd:"" help:"Get a user's details by UPN or ID" tool:"GetUserDetails" summary:"get user"`
	Search Tool[struct {
		Query []string `arg:"" help:"Search values (names, emails, or IDs)" json:"searchValues"`
	}] `cmd:"" help:"Search for multiple users" tool:"GetMultipleUsersDetails" summary:"search users" table:"users"`
	Manager Tool[optionalUser] `cmd:"" help:"Get a user's manager" tool:"GetManagerDetails" summary:"get manager"`
	Reports Tool[optionalUser] `cmd:"" help:"Get a user's direct reports" tool:"GetDirectReportsDetails" summary:"get reports" table:"direct-reports"`
}

type optionalUser struct {
	User NonEmpty `arg:"" optional:"" help:"User UPN (email) or ID (default: you)" json:"userId,omitempty"`
}
