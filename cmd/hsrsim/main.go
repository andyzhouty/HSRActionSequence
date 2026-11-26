package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"time"

	"hsractionsequence/internal/backend"
)

func run(args []string, in io.Reader, out, diagnostics io.Writer) error {
	flags := flag.NewFlagSet("hsrsim", flag.ContinueOnError)
	flags.SetOutput(diagnostics)
	listen := flags.String("listen", "", "serve the JSON API on this address, for example 127.0.0.1:8321")
	metadata := flags.String("metadata", "", "override bundled versioned damage metadata")
	input := flags.String("input", "-", "path to the JSON request, or - for stdin")
	freeSR := flags.String("freesr", "", "path to a FreeSR export for a supported team")
	affixes := flags.String("affixes", "", "override bundled relic affix coefficients")
	axis := flags.Bool("axis", false, "read a manual action-sequence save and generate its axis")
	bot := flags.Bool("bot", false, "read a bot-lite JSON request and generate its axis")
	axisDamage := flags.Bool("axis-damage", false, "replay Go damage from a saved Phainon axis and its panels")
	axisExpected := flags.Bool("axis-expected", false, "allow expected damage when replaying a saved axis")
	axisLimit := flags.Float64("axis-limit", 0, "override the action-value limit of a manual save")
	characters := flags.String("characters", "", "override bundled character catalog for scheduling")
	mechanics := flags.String("mechanics", "", "override bundled character action rules for scheduling")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected arguments: %v", flags.Args())
	}
	if *axis && *axisDamage || *bot && (*axis || *axisDamage || *axisLimit != 0) || *axisExpected && !*axisDamage {
		return fmt.Errorf("choose -axis, -axis-damage or -bot, with -axis-expected only for damage replay")
	}
	service := backend.New(backend.DataPaths{Metadata: *metadata, Affixes: *affixes, Characters: *characters, Mechanics: *mechanics})
	if *listen != "" {
		if *input != "-" || *freeSR != "" || *axis || *axisDamage || *bot || *axisLimit != 0 {
			return fmt.Errorf("-listen receives input and axis options via HTTP")
		}
		return serve(*listen, service, diagnostics)
	}
	if *input != "-" {
		file, err := os.Open(*input)
		if err != nil {
			return err
		}
		defer file.Close()
		in = file
	}
	if *axis || *axisDamage || *bot {
		if *freeSR != "" {
			return fmt.Errorf("-freesr is for team damage requests")
		}
		if *axis {
			return service.Axis(in, out, *axisLimit)
		}
		if *bot {
			err := service.BotAxis(in, out)
			if err != nil {
				_ = json.NewEncoder(out).Encode(map[string]string{"error": err.Error()})
			}
			return err
		}
		return service.AxisDamage(in, out, *axisLimit, *axisExpected)
	}
	var equipment io.Reader
	if *freeSR != "" {
		file, err := os.Open(*freeSR)
		if err != nil {
			return err
		}
		defer file.Close()
		equipment = file
	}
	return service.Simulate(in, equipment, out)
}

func serve(address string, service *backend.Service, diagnostics io.Writer) error {
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return err
	}
	defer listener.Close()
	fmt.Fprintf(diagnostics, "hsrsim listening on http://%s\n", listener.Addr())
	server := &http.Server{Handler: service.Handler(), ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second}
	return server.Serve(listener)
}

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return
		}
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
