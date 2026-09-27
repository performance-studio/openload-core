// Command checks enforces the architecture rules this repository is built on.
//
// The rules are a contract, so they exist once, in Go, rather than once per
// platform. Three small scripts - one per shell - would be three implementations
// of the same rules, and the contract check in particular is the thing that must
// never quietly disagree with itself. Go is already required to build this
// repository, so the same command runs on Linux, macOS and Windows.
//
//	go run ./tools/checks            # build, vet, test, then the three checks
//	go run ./tools/checks layering   # one check only
//	go run ./tools/checks contract
//
// scripts/verify.sh and scripts/verify.ps1 exist only to give each platform the
// same one-word entry point; both just call this program.
//
// Every failure is printed rather than the first, so one run tells you
// everything that is wrong. Exit status is 1 if anything failed, 2 if the
// command line or the checkout itself is unusable.
package main

import (
	"fmt"
	"os"
	"strings"
	"time"
)

const usage = `usage: go run ./tools/checks [verify|layering|ports|contract]

  verify     build, vet, test, then the three checks below (default)
  layering   the dependency rules between core, app, platform and adapters
  ports      no func init() outside cmd/, and no frameworks inside core
  contract   every registered route is documented, and every documented one exists
`

// finding is one thing that is wrong. section, when set, is printed once as a
// heading over a run of findings that share it.
type finding struct {
	section string
	subject string
	why     string
}

// result is what a check found. A check that cannot run at all reports that as a
// finding too, so a broken checkout fails the gate instead of passing it quietly.
type result struct {
	summary  string // counts line, printed before anything else
	findings []finding
	problem  string // e.g. "layering violation(s)", for the count line on failure
	ok       string // printed when there is nothing to report
}

// failed records that the check could not be run.
func (r result) failed(err error) result {
	r.findings = append(r.findings, finding{subject: "ERROR  " + err.Error()})
	return r
}

func main() {
	started := time.Now()

	if len(os.Args) > 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	cmd := "verify"
	if len(os.Args) == 2 {
		cmd = os.Args[1]
	}

	root, err := repoRoot()
	if err != nil {
		fmt.Fprintln(os.Stderr, "checks:", err)
		os.Exit(2)
	}

	var failed []string

	switch cmd {
	case "verify":
		// Each step runs even if an earlier one failed: the point of a single
		// command is to hear about everything at once, not to stop at the first
		// thing that is wrong.
		steps := []struct {
			name string
			run  func() error
		}{
			{"build", func() error { return runGo(root, "build", "./...") }},
			{"vet", func() error { return runGo(root, "vet", "./...") }},
			{"test", func() error { return runGo(root, "test", "./...") }},
			{"layering", func() error { return runCheck(layering(root)) }},
			{"ports", func() error { return runCheck(ports(root)) }},
			{"contract", func() error { return runCheck(contract(root)) }},
		}
		for _, step := range steps {
			fmt.Printf("\n--- %s ---\n", step.name)
			if err := step.run(); err != nil {
				failed = append(failed, step.name)
			}
		}

	case "layering", "ports", "contract":
		var res result
		switch cmd {
		case "layering":
			res = layering(root)
		case "ports":
			res = ports(root)
		default:
			res = contract(root)
		}
		if err := runCheck(res); err != nil {
			failed = append(failed, cmd)
		}

	default:
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}

	elapsed := int(time.Since(started).Seconds())
	if len(failed) > 0 {
		fmt.Printf("\nFAILED: %s  (%ds)\n", strings.Join(failed, ", "), elapsed)
		os.Exit(1)
	}
	if cmd == "verify" {
		fmt.Printf("\nall checks passed  (%ds)\n", elapsed)
	}
}

// runCheck prints a check's findings and reports whether it passed.
func runCheck(res result) error {
	if res.summary != "" {
		fmt.Println(res.summary)
	}

	section := ""
	for _, f := range res.findings {
		if f.section != "" && f.section != section {
			fmt.Printf("\n%s\n", f.section)
			section = f.section
		}
		if f.section == "" {
			fmt.Println(f.subject)
		} else {
			fmt.Printf("  %s\n", f.subject)
		}
		if f.why != "" {
			fmt.Printf("           %s\n", f.why)
		}
	}

	if len(res.findings) == 0 {
		fmt.Printf("\n%s\n", res.ok)
		return nil
	}
	fmt.Printf("\n%d %s.\n", len(res.findings), res.problem)
	return fmt.Errorf("%d %s", len(res.findings), res.problem)
}
