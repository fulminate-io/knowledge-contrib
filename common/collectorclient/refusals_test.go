// SPDX-License-Identifier: Apache-2.0

package collectorclient

import (
	"net"
	"os"
	"strings"
	"testing"

	"github.com/fulminate-io/knowledge-contrib/common/collectorclient/collectortest"
)

// TestRun_RefusesAClientURLThatIsNotLoopback: a client URL whose host is a
// loopback IPv4 or IPv6 address or localhost is accepted; one naming another
// host, an empty host or no host, or one carrying a user or password, exits 2
// naming the flag or variable (and the host, when it is not loopback) and
// makes no request, though the address it names reaches a listening service.
// stderr carries neither the address nor the user it carries.
func TestRun_RefusesAClientURLThatIsNotLoopback(t *testing.T) {
	const typedInURL = "SECRET-TYPED-VALUE"
	for _, u := range []string{"http://127.0.0.1:15023", "http://127.1.2.3:15023", "http://[::1]:15023", "http://localhost:15023", "https://LOCALHOST"} {
		args := []string{"--graph-name", "board", "--client-url", u}
		if _, err := parseConfig(args, func(string) (string, bool) { return "tok", true }, os.ReadFile, stubSpec); err != nil {
			t.Errorf("--client-url %s was refused: %v", u, err)
		}
	}

	svc := collectortest.NewService(t)
	_, port, err := net.SplitHostPort(strings.TrimPrefix(svc.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range []struct {
		name string
		url  string
		flag bool
		want []string
	}{
		{name: "unspecified_address_reaching_the_service", url: "http://0.0.0.0:" + port, flag: true, want: []string{"--client-url", `"0.0.0.0"`, "not a loopback address"}},
		{name: "unspecified_address_in_the_variable", url: "http://0.0.0.0:" + port, want: []string{envClientURL, `"0.0.0.0"`, "not a loopback address"}},
		{name: "another_host", url: "http://collector-host.example:" + port, flag: true, want: []string{"--client-url", `"collector-host.example"`}},
		{name: "empty_host", url: "http://:" + port, flag: true, want: []string{"--client-url", `host ""`}},
		{name: "no_host", url: "http://", flag: true, want: []string{"--client-url", "with a host"}},
		{name: "user_and_password_in_the_flag", url: "http://user:" + typedInURL + "@127.0.0.1:" + port, flag: true, want: []string{"--client-url", "user or password"}},
		{name: "user_and_password_in_the_variable", url: "http://user:" + typedInURL + "@127.0.0.1:" + port, want: []string{envClientURL, "user or password"}},
		{name: "user_alone", url: "http://" + typedInURL + "@localhost:" + port, flag: true, want: []string{"--client-url", "user or password"}},
	} {
		t.Run(r.name, func(t *testing.T) {
			env := serviceEnv(svc)
			args := []string{"--graph-name", "board"}
			if r.flag {
				args = append(args, "--client-url", r.url)
			} else {
				env[envClientURL] = r.url
			}
			got := runWith(t.Context(), returning(boardResult()), env, args...)
			if got.code != exitUsage || len(svc.Registrations()) != 0 || len(svc.Collections()) != 0 {
				t.Fatalf("exit %d with %d Register calls, want 2 and none; stderr: %s", got.code, len(svc.Registrations()), got.stderr)
			}
			for _, w := range r.want {
				if !strings.Contains(got.stderr, w) {
					t.Errorf("stderr does not carry %q: %s", w, got.stderr)
				}
			}
			if strings.Contains(got.stderr, svc.Token) {
				t.Errorf("stderr prints the token: %s", got.stderr)
			}
			if strings.Contains(got.stderr, r.url) || strings.Contains(got.stderr, typedInURL) {
				t.Errorf("stderr prints the address or the user it carries: %s", got.stderr)
			}
		})
	}
}

// TestRun_NeverPrintsWhatWasTypedWhereATokenCouldBe: text typed where a token
// could land by mistake (an argument after the flags, --=value, a flag name
// the program does not take, the --token-file path, the client's address, a
// path in the client's address when no client answers there) is refused
// without being printed, and no collection is made.
func TestRun_NeverPrintsWhatWasTypedWhereATokenCouldBe(t *testing.T) {
	const typed = "SECRET-TYPED-VALUE"
	closed, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	deadURL := "http://" + closed.Addr().String()
	if err := closed.Close(); err != nil {
		t.Fatal(err)
	}
	for _, r := range []struct {
		name string
		env  func(*collectortest.Service) map[string]string
		args []string
		// exit is the status the run answers, exitUsage when zero.
		exit int
	}{
		{name: "argument_after_the_flags", env: serviceEnv, args: []string{"--graph-name", "board", typed}},
		{name: "argument_after_an_empty_token_flag", env: urlOnly, args: []string{"--graph-name", "board", "--token=", typed}},
		{name: "flag_with_no_name", env: serviceEnv, args: []string{"--graph-name", "board", "--=" + typed}},
		{name: "flag_the_program_does_not_take", env: serviceEnv, args: []string{"--graph-name", "board", "--" + typed}},
		{name: "token_file_path", env: urlOnly, args: []string{"--graph-name", "board", "--token-file", typed}},
		{name: "client_url_flag", env: serviceEnv, args: []string{"--graph-name", "board", "--client-url", typed}},
		{name: "client_url_variable", env: func(svc *collectortest.Service) map[string]string {
			return map[string]string{envClientURL: typed, envToken: svc.Token}
		}, args: []string{"--graph-name", "board"}},
		{name: "client_url_path_with_no_client_answering", env: func(svc *collectortest.Service) map[string]string {
			return map[string]string{envClientURL: deadURL + "/" + typed, envToken: svc.Token}
		}, args: []string{"--graph-name", "board"}, exit: exitRefused},
	} {
		t.Run(r.name, func(t *testing.T) {
			svc := collectortest.NewService(t)
			got := runWith(t.Context(), returning(boardResult()), r.env(svc), r.args...)
			want := exitUsage
			if r.exit != 0 {
				want = r.exit
			}
			if got.code != want || len(svc.Registrations()) != 0 {
				t.Fatalf("exit %d with %d Register calls, want %d and none; stderr: %s", got.code, len(svc.Registrations()), want, got.stderr)
			}
			if strings.Contains(got.stderr, typed) {
				t.Errorf("stderr prints the typed text: %s", got.stderr)
			}
		})
	}
}
