package command

import (
	"bufio"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/burhon97/senior-kit/cli/internal/credentials"
)

// credentialStore is replaced in tests.
var credentialStore = credentials.Default

func newLoginCmd() *cobra.Command {
	var apiURL string
	cmd := &cobra.Command{
		Use:   "login",
		Short: "Store a CLI API key for `audit --upload`",
		Long: `Stores an API key created in the SeniorKit dashboard, in the OS keychain when available, otherwise
in a 0600 file in your user config directory. The key is read from the terminal without echo, or
from stdin when piped: seniorkit login --api-url https://api.example.com < key.txt

The key can only upload audit reports. In CI, set SENIORKIT_API_KEY and SENIORKIT_API_URL instead.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if apiURL == "" {
				return &ExitError{Code: ExitFailure, Err: errors.New("--api-url is required: the SeniorKit API to log in to, e.g. seniorkit login --api-url https://api.example.com")}
			}
			if !allowedAPIURL(apiURL) {
				return &ExitError{Code: ExitFailure, Err: errors.New("--api-url must be an https URL (http only for localhost)")}
			}
			key, err := readKey(cmd)
			if err != nil {
				return &ExitError{Code: ExitFailure, Err: err}
			}
			store, err := credentialStore()
			if err != nil {
				return &ExitError{Code: ExitFailure, Err: err}
			}
			where, err := store.Save(apiURL, key)
			if err != nil {
				return &ExitError{Code: ExitFailure, Err: err}
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Saved the API key for %s in %s.\n", strings.TrimRight(apiURL, "/"), where)
			return nil
		},
	}
	cmd.Flags().StringVar(&apiURL, "api-url", "", "SeniorKit API base URL (required)")
	return cmd
}

// allowedAPIURL requires https, except for a local development server.
func allowedAPIURL(raw string) bool {
	u, err := url.Parse(raw)
	if raw == "" || err != nil {
		return false
	}
	local := u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1"
	return u.Scheme == "https" || (u.Scheme == "http" && local)
}

func readKey(cmd *cobra.Command) (string, error) {
	in := cmd.InOrStdin()
	var key string
	if f, ok := in.(*os.File); ok && term.IsTerminal(int(f.Fd())) {
		fmt.Fprint(cmd.ErrOrStderr(), "Paste your API key (input hidden): ")
		b, err := term.ReadPassword(int(f.Fd()))
		fmt.Fprintln(cmd.ErrOrStderr())
		if err != nil {
			return "", err
		}
		key = string(b)
	} else {
		line, err := bufio.NewReader(in).ReadString('\n')
		if err != nil && line == "" {
			return "", errors.New("no API key on stdin")
		}
		key = line
	}
	key = strings.TrimSpace(key)
	if !strings.HasPrefix(key, "sk_live_") || len(key) != 51 {
		return "", errors.New("that is not a SeniorKit API key (they start with sk_live_ and are 51 characters)")
	}
	return key, nil
}

func newLogoutCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "logout",
		Short: "Remove the stored API key",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			store, err := credentialStore()
			if err == nil {
				err = store.Delete()
			}
			if err != nil {
				return &ExitError{Code: ExitFailure, Err: err}
			}
			fmt.Fprintln(cmd.OutOrStdout(), "Logged out. Revoke the key in the dashboard if it may have leaked.")
			return nil
		},
	}
}
