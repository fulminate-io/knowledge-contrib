// SPDX-License-Identifier: Apache-2.0

package collectorclient

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/url"
	"strings"
	"unicode/utf8"
)

// The two environment variables a collector program reads for itself.
const (
	envClientURL = "KNOWLEDGE_CLIENT_URL"
	envToken     = "KNOWLEDGE_COLLECTOR_TOKEN"
)

// The queries a run answers without collecting.
const (
	queryVersion       = "version"
	querySummary       = "describe-summary"
	queryHelp          = "help"
	queryPrintSettings = "print-settings"
)

// config is one run's settings, as the flags and the environment gave them.
type config struct {
	clientURL string
	// clientAddr is clientURL's scheme, host and port, the form a message
	// prints.
	clientAddr string
	token      string
	graphType  string
	graphName  string
	params     []byte
	embeddable bool
	// hasSettingsFile is true when --settings-file was given; settings is its
	// content.
	hasSettingsFile bool
	settings        []byte
	// query is the query this run answers instead of collecting, "" for none.
	query string
}

// usageError lists every setting a run is missing or was given malformed.
type usageError struct{ problems []string }

func (e *usageError) Error() string {
	return "cannot run:\n  - " + strings.Join(e.problems, "\n  - ") + "\nRun with --help for the flags and variables."
}

// parseConfig reads the flags in args, the two variables through env and the
// files the flags name through readFile. A --version, --describe-summary or
// --help query is returned without checking anything else; --print-settings
// is checked for what printing the settings needs. Any other run needs the
// client's address and the graph name. Every missing or malformed setting is
// listed in one *usageError.
func parseConfig(args []string, env func(string) (string, bool), readFile func(string) ([]byte, error), spec Spec) (config, error) {
	f, err := parseFlags(args, spec)
	if err != nil {
		return config{}, &usageError{problems: []string{err.Error()}}
	}
	switch {
	case f.version:
		return config{query: queryVersion}, nil
	case f.summary:
		return config{query: querySummary}, nil
	case f.help:
		return config{query: queryHelp}, nil
	}
	c := &configCheck{readFile: readFile}
	if len(f.args) > 0 {
		c.addf("%d argument(s) after the flags are not flags; this program takes flags only", len(f.args))
	}
	cfg := config{embeddable: f.embeddable, graphType: strings.TrimSpace(f.graphType), graphName: strings.TrimSpace(f.graphName)}
	if f.printSettings {
		cfg.query = queryPrintSettings
	}
	if f.given["settings-file"] {
		if cfg.embeddable {
			c.addf("--settings-file and --embeddable were both given; the settings file holds behavior.embeddable itself")
		}
		cfg.hasSettingsFile = true
		if raw, ok := c.read("settings-file", f.settingsFile); ok {
			cfg.settings = raw
		}
	}
	if cfg.query != queryPrintSettings {
		c.checkCollect(&cfg, f, env, spec)
	}
	if len(c.problems) > 0 {
		return config{}, &usageError{problems: c.problems}
	}
	return cfg, nil
}

// flagValues is the flags of one run, the names of those given, and the
// arguments left after them.
type flagValues struct {
	clientURL, token, tokenFile, graphType, graphName string
	params, paramsFile, settingsFile                  string
	embeddable, printSettings, version, summary, help bool
	given                                             map[string]bool
	args                                              []string
}

// parseFlags parses args with the standard library's flag package. -h is the
// same query as --help. A flag-syntax error and an unknown flag are returned as
// fixed sentences carrying no argument's text; any other parse error is
// returned as the flag package gives it.
func parseFlags(args []string, spec Spec) (flagValues, error) {
	var f flagValues
	fs := flag.NewFlagSet(spec.Name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&f.clientURL, "client-url", "", "")
	fs.StringVar(&f.token, "token", "", "")
	fs.StringVar(&f.tokenFile, "token-file", "", "")
	fs.StringVar(&f.graphType, "graph-type", spec.Name, "")
	fs.StringVar(&f.graphName, "graph-name", "", "")
	fs.StringVar(&f.params, "params", "", "")
	fs.StringVar(&f.paramsFile, "params-file", "", "")
	fs.BoolVar(&f.embeddable, "embeddable", false, "")
	fs.StringVar(&f.settingsFile, "settings-file", "", "")
	fs.BoolVar(&f.printSettings, queryPrintSettings, false, "")
	fs.BoolVar(&f.version, queryVersion, false, "")
	fs.BoolVar(&f.summary, querySummary, false, "")
	fs.BoolVar(&f.help, queryHelp, false, "")
	fs.BoolVar(&f.help, "h", false, "")
	if err := fs.Parse(args); err != nil {
		switch {
		case strings.HasPrefix(err.Error(), "bad flag syntax: "):
			return flagValues{}, errors.New("an argument is not a well-formed flag (bad flag syntax)")
		case strings.HasPrefix(err.Error(), "flag provided but not defined: "):
			return flagValues{}, errors.New("an argument is a flag this program does not take")
		}
		return flagValues{}, err
	}
	f.given = map[string]bool{}
	fs.Visit(func(fl *flag.Flag) { f.given[fl.Name] = true })
	f.args = fs.Args()
	return f, nil
}

// configCheck collects the problems of one run's settings, reading the files
// the flags name through readFile.
type configCheck struct {
	readFile func(string) ([]byte, error)
	problems []string
}

func (c *configCheck) addf(format string, a ...any) {
	c.problems = append(c.problems, fmt.Sprintf(format, a...))
}

// read is the content of the file at path, named by the flag flagName; a file
// that cannot be read is a problem and answers false. The problem names the
// path unless flagName is token-file, where it gives the cause alone.
func (c *configCheck) read(flagName, path string) ([]byte, bool) {
	raw, err := c.readFile(path)
	if err != nil {
		if flagName != "token-file" {
			c.addf("--%s %s cannot be read: %v", flagName, path, err)
			return nil, false
		}
		if pathErr, ok := errors.AsType[*fs.PathError](err); ok {
			err = pathErr.Err
		}
		c.addf("the file --token-file names cannot be read: %v", err)
		return nil, false
	}
	return raw, true
}

// checkCollect fills cfg's client address, params and token from f and env,
// and records what a collecting run is missing or was given malformed.
func (c *configCheck) checkCollect(cfg *config, f flagValues, env func(string) (string, bool), spec Spec) {
	cfg.clientURL = strings.TrimSpace(f.clientURL)
	source := "--client-url"
	if !f.given["client-url"] {
		v, _ := env(envClientURL)
		cfg.clientURL = strings.TrimSpace(v)
		source = envClientURL
	}
	if addr, ok := c.clientAddr(cfg.clientURL, source); ok {
		cfg.clientAddr = addr
	}
	if cfg.graphName == "" {
		c.addf("the graph name is not set: pass --graph-name naming the graph this collection is of (an account, a board)")
	}
	if cfg.graphType == "" {
		c.addf("--graph-type is empty; it names the graph type to register and collect into (default %s)", spec.Name)
	}
	switch {
	case f.given["params"] && f.given["params-file"]:
		c.addf("--params and --params-file were both given; give the params one way")
	case f.given["params-file"]:
		if raw, ok := c.read("params-file", f.paramsFile); ok {
			cfg.params = raw
		}
	case f.given["params"]:
		cfg.params = []byte(f.params)
	default:
		cfg.params = []byte("{}")
	}
	cfg.token = c.token(f, env)
}

// clientAddr is the scheme and host of raw, the client's address given by
// source, and true; it records the problem and answers false when raw is
// empty, is not an http or https URL with a host, carries a user or password,
// or names a host that is not a loopback address or localhost.
func (c *configCheck) clientAddr(raw, source string) (string, bool) {
	if raw == "" {
		c.addf("the client's address is not set: pass --client-url or set %s (for example http://127.0.0.1:15023)", envClientURL)
		return "", false
	}
	u, ok := httpURL(raw)
	switch {
	case !ok:
		c.addf("the client's address in %s is not an http or https URL with a host", source)
	case u.User != nil:
		c.addf("the client's address in %s carries a user or password, which the knowledge client does not take", source)
	case !isLoopbackHost(u.Hostname()):
		c.addf("the client's address in %s names the host %q, which is not a loopback address (127.0.0.0/8, ::1) or localhost; "+
			"a collector sends its collection only to the knowledge client on this machine", source, u.Hostname())
	default:
		return u.Scheme + "://" + u.Host, true
	}
	return "", false
}

// token is the graph's token from --token, --token-file or the variable, ""
// when none is given; a source that cannot be read or disagrees is a problem.
func (c *configCheck) token(f flagValues, env func(string) (string, bool)) string {
	var sources []tokenSource
	if f.given["token"] {
		sources = append(sources, tokenSource{"--token", f.token})
	}
	if f.given["token-file"] {
		if raw, ok := c.read("token-file", f.tokenFile); ok {
			sources = append(sources, tokenSource{"--token-file", string(raw)})
		}
	}
	if v, ok := env(envToken); ok {
		sources = append(sources, tokenSource{envToken, v})
	}
	tok, problems := tokenOf(sources)
	c.problems = append(c.problems, problems...)
	return tok
}

// httpURL is s parsed, when s is an absolute http or https URL with a host.
func httpURL(s string) (*url.URL, bool) {
	u, err := url.Parse(s)
	if err != nil {
		return nil, false
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, false
	}
	return u, true
}

// isLoopbackHost reports whether host is the name localhost or a loopback IP
// address (127.0.0.0/8, ::1).
func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// tokenSource is one place a token was given: its label and its raw value.
type tokenSource struct {
	label string
	value string
}

// tokenOf is the token the sources give, read in their order, each trimmed of
// surrounding whitespace, "" when none is given. A source holding only
// whitespace, and a source whose token differs from the first one's, is a
// problem naming the sources and never a token.
func tokenOf(sources []tokenSource) (string, []string) {
	var problems []string
	for _, s := range sources {
		if strings.TrimSpace(s.value) == "" {
			problems = append(problems, fmt.Sprintf("the token from %s is empty", s.label))
		}
	}
	if len(problems) > 0 || len(sources) == 0 {
		return "", problems
	}
	first := sources[0]
	for _, s := range sources[1:] {
		if strings.TrimSpace(s.value) != strings.TrimSpace(first.value) {
			return "", []string{fmt.Sprintf("the token from %s and the token from %s differ; give the graph's token one way", first.label, s.label)}
		}
	}
	return strings.TrimSpace(first.value), nil
}

// decodeParams decodes raw, one JSON object, into P, refusing raw that is not
// valid UTF-8, a key P does not take and anything after the object, and
// answers the decoded value's JSON encoding, which is the collection's scope.
func decodeParams[P any](raw []byte) (P, string, error) {
	var p P
	if !utf8.Valid(raw) {
		return p, "", errors.New("the params are not valid UTF-8, and JSON text is UTF-8")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		return p, "", fmt.Errorf("the params do not decode: %w", err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return p, "", errors.New("the params carry data after the JSON object; give one object")
	}
	canonical, err := json.Marshal(p)
	if err != nil {
		return p, "", fmt.Errorf("the decoded params do not encode: %w", err)
	}
	return p, string(canonical), nil
}
