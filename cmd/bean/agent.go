package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/Conscious-Repository/bean/core"
)

// cmdAgent is bean agent init and bean agent pair.
func cmdAgent(s *core.Store, args []string) {
	if len(args) == 0 {
		usage()
	}
	fs := flag.NewFlagSet("agent", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	label := fs.String("label", "", "name for the agent, for example server")
	identity := fs.String("identity", "", "identity id, when the folder holds more than one genesis")
	pos, err := parseInterspersed(fs, args[1:])
	if err != nil {
		usage()
	}
	given := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { given[f.Name] = true })
	rejectEmpty(fs, map[string]string{
		"label":    "-label names the agent",
		"identity": "-identity names the identity id",
	})
	switch args[0] {
	case "init":
		if len(pos) != 0 {
			usage()
		}
		pub, pairID, err := s.AgentInit(*identity, *label)
		if err != nil {
			fail(err)
		}
		fmt.Println("agent", pub)
		fmt.Println("npub", core.Npub(pub))
		if pairID != "" {
			fmt.Println("paired", pairID)
		} else if *label != "" {
			fmt.Fprintf(os.Stderr, "Not paired: this copy has no personal key. On your own machine, run:\n  bean agent pair %s -label %q\n", core.Npub(pub), *label)
		} else {
			fmt.Fprintf(os.Stderr, "Not paired: this copy has no personal key. On your own machine, run:\n  bean agent pair %s\n", core.Npub(pub))
		}
	case "pair":
		if given["identity"] {
			badArg(errors.New("-identity goes with agent init, not agent pair"))
		}
		if len(pos) != 1 {
			usage()
		}
		key, err := core.KeyFromNpub(pos[0])
		if err != nil {
			fail(err)
		}
		id, err := s.Pair(key, *label)
		if err != nil {
			fail(err)
		}
		fmt.Println("paired", id)
	default:
		usage()
	}
}
