package cmd

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"syscall"

	"govard/internal/engine"
	"govard/internal/engine/remote"

	"github.com/pterm/pterm"
	"github.com/spf13/cobra"
)

func runDBQuery(cmd *cobra.Command, config engine.Config, options dbCommandOptions, extraArgs []string) error {
	query, stream, err := resolveDBQueryInput(extraArgs, cmd.InOrStdin())
	if err != nil {
		return err
	}
	return runDBHooks(config, engine.HookPreDBConnect, engine.HookPostDBConnect, cmd, func() error {
		if options.Environment == "local" {
			containerName := dbContainerName(config)
			if err := ensureLocalDBRunning(containerName); err != nil {
				return err
			}

			credentials := resolveLocalDBCredentials(config, containerName)
			if options.Root {
				credentials = rootDBCredentials(credentials)
			}
			// stderr, not stdout: a notice on stdout would be ingested as data by
			// `govard db query ... | while read` loops.
			fmt.Fprintf(os.Stderr, "Executing query on %s...\n", containerName)

			queryCmd := buildLocalDBQueryCommand(containerName, credentials, query)
			queryCmd.Stdout = cmd.OutOrStdout()
			var clientErrors bytes.Buffer
			queryCmd.Stderr = cmd.ErrOrStderr()
			if options.Root {
				queryCmd.Stderr = io.MultiWriter(cmd.ErrOrStderr(), &clientErrors)
			}
			err := runDBClient(queryCmd, stream)
			if err != nil && strings.Contains(clientErrors.String(), "Access denied for user 'root'") {
				fmt.Fprintln(cmd.ErrOrStderr(), "The database refused the default root password. Its volume may have been created with another root password.")
			}
			return err
		}

		// The operator's SQL is interpolated verbatim into `mysql -e '<SQL>'`
		// ON THE REMOTE, so this is a write against the target whatever the
		// statement happens to be. forWrite=true is what refuses it against a
		// protected remote; the escape stays `protected: false` in that
		// remote's config, exactly as for db import.
		remoteCfg, err := resolveDBRemote(config, options.Environment, true)
		if err != nil {
			return err
		}
		credentials, probeErr := resolveRemoteDBCredentials(config, options.Environment, remoteCfg)
		if probeErr != nil {
			pterm.Warning.Println(formatRemoteDBProbeWarning(options.Environment, probeErr))
		}

		queryCmd := remote.BuildSSHExecCommand(options.Environment, remoteCfg, false, buildRemoteMySQLQueryCommandString(credentials, query))
		queryCmd.Stdout = cmd.OutOrStdout()
		queryCmd.Stderr = cmd.ErrOrStderr()
		return runDBClient(queryCmd, stream)
	})
}

// runDBClient feeds stdin to a client that may exit before stdin ends, for
// example after a failed statement. With client.Stdin set, Run would wait until
// the writer closes it.
func runDBClient(client *exec.Cmd, stdin io.Reader) error {
	if stdin == nil {
		return client.Run()
	}
	pipe, err := client.StdinPipe()
	if err != nil {
		return err
	}
	if err := client.Start(); err != nil {
		return err
	}
	readErr := make(chan error, 1)
	go func() {
		if _, err := io.Copy(pipe, stdin); err != nil && !errors.Is(err, syscall.EPIPE) && !errors.Is(err, os.ErrClosed) {
			readErr <- err
		}
		_ = pipe.Close()
	}()
	if err := client.Wait(); err != nil {
		return err
	}
	select {
	case err := <-readErr:
		return fmt.Errorf("read SQL from stdin: %w", err)
	default:
		return nil
	}
}

// resolveDBQueryInput returns the SQL argument, or else stdin when it is a pipe
// or file with something in it. Exactly one of query and stream is set. SQL from
// stdin is streamed because one argument is limited to 128 KiB on Linux.
func resolveDBQueryInput(args []string, stdin io.Reader) (query string, stream io.Reader, err error) {
	missing := errors.New("query subcommand requires a SQL query argument")
	if len(args) > 0 {
		if query = strings.Join(args, " "); query == "" {
			return "", nil, missing
		}
		return query, nil, nil
	}
	if stdinIsTerminalFn() {
		return "", nil, missing
	}
	buffered := bufio.NewReader(stdin)
	if _, err := buffered.Peek(1); errors.Is(err, io.EOF) {
		return "", nil, missing
	} else if err != nil {
		return "", nil, fmt.Errorf("read SQL from stdin: %w", err)
	}
	return "", buffered, nil
}
