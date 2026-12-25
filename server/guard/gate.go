package guard

import (
	"regexp"
	"strings"

	"pokerdrone/model"
)

// Decision is the result of gating a proposed tool action.
type Decision struct {
	Allowed       bool   // may execute immediately
	NeedsApproval bool   // blocked pending human approval
	Reason        string // why approval/denial is required
}

// destructivePatterns are commands that must never run unattended. On match the
// action is routed to approval. These default ON, mirroring ScopeWeaver.
var destructivePatterns = []*regexp.Regexp{
	regexp.MustCompile(`\brm\s+-[a-z]*r[a-z]*f`),   // rm -rf and variants
	regexp.MustCompile(`\brm\s+-[a-z]*f[a-z]*r`),   // rm -fr
	regexp.MustCompile(`\bmkfs(\.\w+)?\b`),         // format filesystem
	regexp.MustCompile(`\bdd\s+if=`),               // raw disk write
	regexp.MustCompile(`>\s*/dev/(sd|nvme|hd|vd)`), // overwrite a block device
	regexp.MustCompile(`\b(shutdown|reboot|halt|poweroff)\b`),
	regexp.MustCompile(`\binit\s+0\b`),
	regexp.MustCompile(`:\(\)\s*\{.*\};:`),         // fork bomb
	regexp.MustCompile(`\bchmod\s+-R\s+0?777\s+/`), // recursive world-writable from root
	regexp.MustCompile(`\biptables\s+-F\b`),        // flush firewall
	regexp.MustCompile(`\bufw\s+disable\b`),
	regexp.MustCompile(`\bsystemctl\s+(stop|disable|mask)\b`),
	regexp.MustCompile(`\b(docker|kubectl)\s+.*\b(rm|delete|prune)\b`),
	regexp.MustCompile(`\bgit\s+push\b`),                                 // no outbound VCS pushes unattended
	regexp.MustCompile(`\b(curl|wget)\b[^|]*\|\s*(sudo\s+)?(sh|bash)\b`), // pipe-to-shell
}

// IsDestructive reports whether a command matches a destructive pattern.
func IsDestructive(command string) (bool, string) {
	c := strings.ToLower(command)
	for _, re := range destructivePatterns {
		if re.MatchString(c) {
			return true, "matches destructive-command rule: " + re.String()
		}
	}
	return false, ""
}

// Evaluate gates a proposed action. Destructive commands and out-of-scope targets
// require approval; everything else is allowed. targets may be empty for actions
// with no network target (still subject to the destructive check).
func Evaluate(rules []model.ScopeRule, tool, command string, targets []string) Decision {
	if bad, reason := IsDestructive(command); bad {
		return Decision{NeedsApproval: true, Reason: reason}
	}
	for _, t := range targets {
		if strings.TrimSpace(t) == "" {
			continue
		}
		if !InScope(rules, t) {
			return Decision{NeedsApproval: true, Reason: "target out of scope: " + t}
		}
	}
	return Decision{Allowed: true}
}
