package command

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/burhon97/seniorkit/cli/internal/fetch"
)

func newFetchCmd() *cobra.Command {
	var (
		repo, local, asJSON bool
		ref, method, body   string
		headers             []string
		timeout             time.Duration
	)
	cmd := &cobra.Command{
		Use:   "fetch URL",
		Short: "Download a repository or a file for review, or send a request to a local server",
		Long: `Downloads what an AI command needs to read, into a new folder in the system's temporary
folder, never into the project. The plugin commands pre-approve seniorkit fetch instead of git
clone and curl, whose other options can run commands or send files out.

  seniorkit fetch --repo https://github.com/owner/repo [--ref main]
      clones one commit (git clone --depth 1) into <temporary folder>/src and prints the folder
      and the commit. It runs no hooks or templates, makes no symlinks, and fetches no
      submodules or LFS files. Needs git 2.37 or later; a repository that redirects (a
      renamed one) is refused, so use its new URL.
  seniorkit fetch https://raw.githubusercontent.com/owner/repo/main/SKILL.md
      downloads one file (at most 20 MB) and prints its path.

Both take public https URLs only: no user name or password in the URL, no loopback or private
address, also after a redirect or when a host name resolves to one.

  seniorkit fetch --local http://localhost:3000/api/health [-X POST] [-H "Name: value"] [-d BODY]
      sends one request to a server on this computer and prints the status, headers, and
      body (at most 1 MB). It only connects to a loopback address, and the body is sent as
      written: there is no @file form. QA agents use it to test the running app.

Exit codes: 0 downloaded or answered (any HTTP status for --local), 1 error.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			out := cmd.OutOrStdout()
			ctx := cmd.Context()
			if ctx == nil {
				ctx = context.Background()
			}
			fail := func(err error) error { return &ExitError{Code: ExitFailure, Err: err} }
			localOnly := slices.ContainsFunc([]string{"request", "header", "data", "timeout"}, func(f string) bool { return cmd.Flags().Changed(f) })
			switch {
			case repo && local:
				return fail(errors.New("--repo and --local cannot be combined"))
			case localOnly && !local:
				return fail(errors.New("-X, -H, -d, and --timeout are for --local only"))
			case ref != "" && !repo:
				return fail(errors.New("--ref is for --repo only"))
			}

			if local {
				resp, err := fetch.Local(ctx, fetch.LocalRequest{Method: method, URL: args[0], Headers: headers, Body: body, Timeout: timeout})
				if err != nil {
					return fail(err)
				}
				if asJSON {
					return json.NewEncoder(out).Encode(resp)
				}
				fmt.Fprintf(out, "HTTP %d\n", resp.Status)
				for _, k := range slices.Sorted(maps.Keys(resp.Headers)) {
					fmt.Fprintf(out, "%s: %s\n", k, resp.Headers[k])
				}
				fmt.Fprintf(out, "\n%s", resp.Body)
				if resp.Truncated {
					fmt.Fprintf(out, "\n[body cut at %d bytes]", fetch.MaxLocalBody)
				}
				if !strings.HasSuffix(resp.Body, "\n") {
					fmt.Fprintln(out)
				}
				return nil
			}

			var (
				res fetch.Result
				err error
			)
			if repo {
				res, err = fetch.Repo(ctx, args[0], ref)
			} else {
				res, err = fetch.File(ctx, fetch.RemoteClient(), args[0])
			}
			if err != nil {
				return fail(err)
			}
			if asJSON {
				return json.NewEncoder(out).Encode(res)
			}
			fmt.Fprintf(out, "Downloaded to %s\n", res.Path)
			if res.Commit != "" {
				fmt.Fprintf(out, "Commit: %s\n", res.Commit)
			}
			return nil
		},
	}
	f := cmd.Flags()
	// Options go before the URL only, so a command line approved by its
	// start (seniorkit fetch https:…) cannot add --local or -d after it.
	f.SetInterspersed(false)
	f.BoolVar(&repo, "repo", false, "clone the git repository at URL (one commit)")
	f.StringVar(&ref, "ref", "", "with --repo: the branch or tag to clone instead of the default branch")
	f.BoolVar(&local, "local", false, "send one request to a server on this computer and print the answer")
	f.StringVarP(&method, "request", "X", "GET", "with --local: the HTTP method")
	f.StringArrayVarP(&headers, "header", "H", nil, `with --local: a request header, "Name: value" (repeatable)`)
	f.StringVarP(&body, "data", "d", "", "with --local: the request body, sent as written")
	f.DurationVar(&timeout, "timeout", 30*time.Second, "with --local: how long to wait for the answer")
	f.BoolVar(&asJSON, "json", false, "print the result as JSON")
	return cmd
}
