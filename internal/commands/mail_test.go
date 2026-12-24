package commands

import "testing"

func TestSearchParameters(t *testing.T) {
	for query, want := range map[string]string{
		"":                               "",
		"$orderBy=receivedDateTime desc": "?$orderBy=receivedDateTime desc",
		"budget":                         `?$search="budget"`,
		`subject:"q3 plan"`:              `?$search="subject:\"q3 plan\""`,
		"$500 invoice":                   `?$search="$500 invoice"`,
		"R&D 50%":                        `?$search="R%26D 50%25"`,
		"?$filter=isRead eq false":       "?$filter=isRead eq false",
		"$filter=isRead eq false&$top=5": "?$filter=isRead eq false&$top=5",
	} {
		if got := searchParameters(query); got != want {
			t.Errorf("searchParameters(%q) = %s, want %s", query, got, want)
		}
	}
}

func TestTopParameter(t *testing.T) {
	for query, want := range map[string]bool{
		"?$top=5":                         true,
		"$top=5":                          true,
		"?$filter=isRead eq false&$Top=5": true,
		"documentation for $top= queries": false,
		"what does ?$top=5 do":            false,
		"a&$top=5":                        false,
	} {
		if got := topParameter.MatchString(searchParameters(query)); got != want {
			t.Errorf("%q: has a $top parameter = %v, want %v", query, got, want)
		}
	}
}
