package testutil

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"govard/internal/deploy"
)

// FakeSandboxRuntime is a docker CLI stand-in that records every invocation and
// answers from substring tables.
//
// A streamed invocation is a different shape from a buffered one: `Run` feeds
// the command's Stdout from a byte slice in one Write and consumes its
// StdinReader without holding it. Neither path allocates the payload again,
// which is what lets the seeding tests speak about memory at all. That is also
// why the lock covers only the bookkeeping: holding it across the pipe I/O would
// serialize the two halves of one pipe and deadlock.
type FakeSandboxRuntime struct {
	Mu      sync.Mutex
	Calls   [][]string
	Envs    [][]string
	Answers map[string]string
	Fail    map[string]string
	Streams []string
	// Labels answers container label queries by label name.
	Labels map[string]string
	// Bodies answer a matching command with bytes the fake writes without
	// copying them, for a payload too large to be a test literal.
	Bodies map[string][]byte
	// Partial delivers a matching command's body and then fails, which is what a
	// dump that dies midway looks like to the importer.
	Partial map[string]string
	// Stdin records, per command line, what a streamed command read.
	Stdin map[string]FakeStdin
	// Marker is what a recorded stdin stream is scanned for.
	Marker string
}

// FakeStdin is what a streamed command read, summarised rather than kept: a
// test about memory must not have the fake hold the stream either.
type FakeStdin struct {
	Bytes int64
	Found bool
}

// NewFakeSandboxRuntime creates an empty fake sandbox runtime.
func NewFakeSandboxRuntime() *FakeSandboxRuntime {
	return &FakeSandboxRuntime{
		Answers: map[string]string{},
		Fail:    map[string]string{},
		Bodies:  map[string][]byte{},
		Partial: map[string]string{},
		Stdin:   map[string]FakeStdin{},
		Marker:  "DEFINER",
	}
}

// ContainerProfile makes the fake describe a container built for one profile,
// which is what the real label says. Labels are answered by name rather than
// through the substring table: the generic `inspect --format {{index .Config.Labels`
// entry answers every label query, so a test that needs one label answered
// precisely cannot express that with a longer marker.
func (f *FakeSandboxRuntime) ContainerProfile(profile string) *FakeSandboxRuntime {
	if f.Labels == nil {
		f.Labels = map[string]string{}
	}
	f.Labels["govard.sandbox.profile"] = profile + "\n"
	return f
}

// ContainerPHP makes the fake answer the container's PHP series label, which
// is what `up` labels the container it creates with. An empty series means a
// container built without one, so the synthetic resolution declares none.
func (f *FakeSandboxRuntime) ContainerPHP(series string) *FakeSandboxRuntime {
	if f.Labels == nil {
		f.Labels = map[string]string{}
	}
	f.Labels["govard.sandbox.php"] = series + "\n"
	return f
}

// labelQuery is the label name in an `inspect --format {{index .Config.Labels "x"}}`
// invocation, empty for any other command.
func labelQuery(key string) string {
	const marker = "{{index .Config.Labels \""
	start := strings.Index(key, marker)
	if start < 0 {
		return ""
	}
	rest := key[start+len(marker):]
	end := strings.Index(rest, "\"")
	if end < 0 {
		return ""
	}
	return rest[:end]
}

// Run executes one fake docker command.
func (f *FakeSandboxRuntime) Run(ctx context.Context, request deploy.SandboxCommand) (string, error) {
	key := strings.Join(request.Args, " ")

	f.Mu.Lock()
	f.Calls = append(f.Calls, request.Args)
	f.Envs = append(f.Envs, request.Env)

	var (
		body       []byte
		streamed   bool
		answer     string
		answered   bool
		label      string
		labelled   bool
		failure    string
		incomplete string
	)
	for marker, candidate := range f.Bodies {
		if strings.Contains(key, marker) {
			body, streamed = candidate, true
			break
		}
	}
	for marker, message := range f.Partial {
		if strings.Contains(key, marker) {
			incomplete = message
			break
		}
	}
	if incomplete == "" {
		for marker, message := range f.Fail {
			if strings.Contains(key, marker) {
				failure = message
				break
			}
		}
	}
	if incomplete == "" && failure == "" {
		if name := labelQuery(key); name != "" {
			label, labelled = f.Labels[name]
		}
		if !labelled {
			for marker, candidate := range f.Answers {
				if strings.Contains(key, marker) {
					answer, answered = candidate, true
					break
				}
			}
		}
	}
	out := request.Out
	marker := f.Marker
	f.Mu.Unlock()

	if streamed {
		if request.Stdout == nil {
			return "", fmt.Errorf("the fake streams %q but the call has no Stdout writer", key)
		}
		// One Write of an existing slice: the fake must not allocate the payload
		// again, or a memory assertion would measure the fake, not the seed.
		if _, err := request.Stdout.Write(body); err != nil {
			return "", err
		}
		if incomplete != "" {
			return "", &deploy.CommandError{Command: "docker " + key, ExitCode: 1, Stderr: incomplete}
		}
		return "", nil
	}

	if incomplete != "" {
		return "", &deploy.CommandError{Command: "docker " + key, ExitCode: 1, Stderr: incomplete}
	}
	if failure != "" {
		return "", &deploy.CommandError{Command: "docker " + key, ExitCode: 1, Stderr: failure}
	}
	if request.StdinReader != nil {
		read, found, err := scanStream(request.StdinReader, marker)
		f.Mu.Lock()
		f.Stdin[key] = FakeStdin{Bytes: read, Found: found}
		f.Mu.Unlock()
		return "", err
	}
	if labelled {
		if out != nil {
			fmt.Fprint(out, label)
		}
		return label, nil
	}
	if answered {
		if request.Stdout != nil {
			if _, err := io.WriteString(request.Stdout, answer); err != nil {
				return "", err
			}
		}
		if out != nil {
			fmt.Fprint(out, answer)
		}
		return answer, nil
	}
	if out != nil {
		fmt.Fprint(out, key+"\n")
		f.Mu.Lock()
		f.Streams = append(f.Streams, key)
		f.Mu.Unlock()
	}
	_ = ctx
	return "", nil
}

// scanStream reads a stream without holding it: it counts the bytes and reports
// whether marker appeared, carrying a window so a marker split across two reads
// is still seen. It allocates one buffer for the whole stream.
func scanStream(source io.Reader, marker string) (int64, bool, error) {
	needle := []byte(marker)
	window := len(needle) - 1
	if window < 0 {
		window = 0
	}
	buffer := make([]byte, 32<<10+window)
	var total int64
	found := false
	carry := 0
	for {
		read, err := source.Read(buffer[carry:])
		if read > 0 {
			total += int64(read)
			end := carry + read
			if !found && bytes.Contains(buffer[:end], needle) {
				found = true
			}
			if window > 0 && end > window {
				copy(buffer, buffer[end-window:end])
				carry = window
			} else {
				carry = end
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return total, found, nil
			}
			return total, found, err
		}
	}
}

// EnvOf returns the environment of the first call whose line contains fragment.
func (f *FakeSandboxRuntime) EnvOf(fragment string) []string {
	for index, call := range f.Calls {
		if strings.Contains(strings.Join(call, " "), fragment) {
			if index < len(f.Envs) {
				return f.Envs[index]
			}
		}
	}
	return nil
}

// HasEnvValue reports whether any call carried one exact environment entry.
func (f *FakeSandboxRuntime) HasEnvValue(entry string) bool {
	for _, env := range f.Envs {
		for _, candidate := range env {
			if candidate == entry {
				return true
			}
		}
	}
	return false
}

// StdinOf reports what a streamed command read, by substring.
func (f *FakeSandboxRuntime) StdinOf(fragment string) (FakeStdin, bool) {
	for key, record := range f.Stdin {
		if strings.Contains(key, fragment) {
			return record, true
		}
	}
	return FakeStdin{}, false
}

// Has reports whether any recorded call contains fragment.
func (f *FakeSandboxRuntime) Has(fragment string) bool {
	for _, call := range f.Calls {
		if strings.Contains(strings.Join(call, " "), fragment) {
			return true
		}
	}
	return false
}

// HasArg reports whether any recorded call has flag followed directly by value.
func (f *FakeSandboxRuntime) HasArg(flag, value string) bool {
	for _, call := range f.Calls {
		for i, arg := range call {
			if arg == flag && i+1 < len(call) && call[i+1] == value {
				return true
			}
		}
	}
	return false
}

// Call returns the first recorded call containing fragment.
func (f *FakeSandboxRuntime) Call(fragment string) []string {
	for _, call := range f.Calls {
		if strings.Contains(strings.Join(call, " "), fragment) {
			return call
		}
	}
	return nil
}

// SandboxProject writes a minimal project that a sandbox can be attached to.
func SandboxProject(t testing.TB) string {
	t.Helper()
	root := t.TempDir()
	WriteFile(t, filepath.Join(root, ".govard.yml"), `
project_name: sample-project
framework: generic
domain: sample.test
`)
	WriteFile(t, filepath.Join(root, "app.txt"), "deployed\n")
	Run(t, root, "init", "-q", "-b", "main")
	Run(t, root, "add", ".")
	Run(t, root, "commit", "-q", "-m", "initial")
	return root
}

// SandboxFake answers the lifecycle the way a healthy container runtime would.
func SandboxFake() *FakeSandboxRuntime {
	fake := NewFakeSandboxRuntime()
	fake.Answers["version --format"] = "29.8.0\n"
	fake.Answers["port "] = "127.0.0.1:49153\n"
	fake.Answers["inspect --format {{.State.Running}}"] = "true\n"
	fake.Answers["inspect --format {{.Id}}"] = "abc123\n"
	fake.Answers["inspect --format {{.Config.Image}}"] = "govard-sandbox:sample-project-php-deadbeef\n"
	fake.Answers["inspect --format {{index .Config.Labels"] = "php\n"
	fake.Answers["--entrypoint cat"] = "rsync=3.2.7-1\n"
	return fake
}

// AbsentContainerFake makes `docker inspect` behave as it does for a name that
// does not exist, which is how the lifecycle learns whether to create or reuse.
func AbsentContainerFake() *FakeSandboxRuntime {
	fake := SandboxFake()
	fake.Fail["inspect"] = "Error: No such container"
	return fake
}
