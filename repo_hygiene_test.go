package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/sozercan/a365cli/internal/config"
)

var (
	emailRe = regexp.MustCompile(`[A-Za-z0-9._%+-]+@([A-Za-z0-9-]+\.)+[A-Za-z]{2,}`)
	guidRe  = regexp.MustCompile(`(?i)\b[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b`)
	jwtRe   = regexp.MustCompile(`eyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\.`)

	placeholderEmailDomains = []string{"contoso.com", "fabrikam.com", "example.com", "example.org", "example.net", "thread.tacv"} // thread.tacv: Teams thread ID suffix (19:...@thread.tacv2)

	// Public, non-identifying GUIDs that may appear verbatim.
	publicGUIDs = map[string]string{
		config.DefaultAudience:                 "agent365 resource ID",
		config.DefaultClientID:                 "public first-party client ID",
		config.DefaultWorkIQClientID:           "public Work IQ CLI client ID",
		config.WorkIQResourceID:                "public Work IQ resource ID",
		"550e8400-e29b-41d4-a716-446655440000": "RFC 4122 example UUID",
		"c42b9cae-ea4f-4ab7-9717-81576235ccac": "public Microsoft 365 license SKU ID",
		"05e9a617-0261-4cee-bb44-138d3ef5d965": "public Microsoft 365 license SKU ID",
	}
)

// TestNoRealIdentifiersInRepo scans tracked text for real-looking emails,
// GUIDs, and JWTs. Use placeholders such as alice@contoso.com and
// 00000000-0000-0000-0000-000000000000.
func TestNoRealIdentifiersInRepo(t *testing.T) {
	var problems []string
	err := filepath.WalkDir(".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if path != "." && strings.HasPrefix(entry.Name(), ".") && entry.Name() != ".github" {
				return filepath.SkipDir
			}
			return nil
		}
		switch filepath.Ext(path) {
		case ".go", ".md", ".yml", ".yaml", ".json", ".txt", ".sh":
		default:
			if entry.Name() != "Makefile" {
				return nil
			}
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		content := string(raw)
		for _, email := range emailRe.FindAllString(content, -1) {
			if !hasPlaceholderDomain(email) {
				problems = append(problems, path+": email "+email)
			}
		}
		for _, guid := range guidRe.FindAllString(content, -1) {
			if _, ok := publicGUIDs[strings.ToLower(guid)]; !ok && !isPlaceholderGUID(guid) {
				problems = append(problems, path+": GUID "+guid)
			}
		}
		if jwtRe.MatchString(content) {
			problems = append(problems, path+": JWT-like token")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) > 0 {
		t.Fatalf("possible real identifiers (use placeholders, or add a public value to publicGUIDs with a reason):\n%s", strings.Join(problems, "\n"))
	}
}

func hasPlaceholderDomain(email string) bool {
	domain := strings.ToLower(email[strings.LastIndex(email, "@")+1:])
	for _, allowed := range placeholderEmailDomains {
		if domain == allowed || strings.HasSuffix(domain, "."+allowed) {
			return true
		}
	}
	return false
}

// isPlaceholderGUID accepts obviously synthetic GUIDs such as all-zero or
// repeated-digit values (at most two distinct hex digits).
func isPlaceholderGUID(guid string) bool {
	seen := map[rune]bool{}
	for _, r := range strings.ToLower(strings.ReplaceAll(guid, "-", "")) {
		seen[r] = true
	}
	return len(seen) <= 2
}
