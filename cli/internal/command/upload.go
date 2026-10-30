package command

import (
	"bufio"
	"crypto/rand"
	"fmt"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/burhon97/senior-kit/cli/internal/audit"
	"github.com/burhon97/senior-kit/cli/internal/buildinfo"
	"github.com/burhon97/senior-kit/cli/internal/state"
	"github.com/burhon97/senior-kit/cli/internal/upload"
)

type uploadFlags struct {
	upload, yes, printPayload, redactPaths bool
	projectName                            string
}

// projectIdentity returns the project id from the state file (a new one
// if absent; the caller saves it after a successful upload) and the name.
func projectIdentity(dir string, f uploadFlags) (*state.State, string, string, error) {
	root, err := filepath.Abs(dir)
	if err != nil {
		return nil, "", "", err
	}
	st, err := state.Load(root)
	if err != nil {
		return nil, "", "", err
	}
	id := st.ProjectID
	if id == "" {
		if id, err = newUUID(); err != nil {
			return nil, "", "", err
		}
	}
	name := f.projectName
	if name == "" {
		name = filepath.Base(root)
	}
	if len(name) > 100 {
		name = name[:100]
	}
	return st, id, name, nil
}

func newUUID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = b[6]&0x0f | 0x40 // version 4
	b[8] = b[8]&0x3f | 0x80 // RFC 4122 variant
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:]), nil
}

func printPayload(cmd *cobra.Command, dir string, rep *audit.Report, f uploadFlags) error {
	_, id, name, err := projectIdentity(dir, f)
	if err != nil {
		return &ExitError{Code: ExitFailure, Err: err}
	}
	_, data, err := upload.Build(id, name, rep, upload.Options{RedactPaths: f.redactPaths})
	if err != nil {
		return &ExitError{Code: ExitFailure, Err: err}
	}
	_, err = fmt.Fprintln(cmd.OutOrStdout(), string(data))
	return err
}

// runUpload shows what will be sent, gets consent, and sends. Messages go
// to stderr when stdout carries the JSON report.
func runUpload(cmd *cobra.Command, dir string, rep *audit.Report, f uploadFlags, jsonOut bool) error {
	msg := cmd.OutOrStdout()
	if jsonOut {
		msg = cmd.ErrOrStderr()
	}
	store, err := credentialStore()
	if err != nil {
		return &ExitError{Code: ExitFailure, Err: err}
	}
	url, key, err := store.Load()
	if err != nil {
		return &ExitError{Code: ExitFailure, Err: err}
	}
	st, id, name, err := projectIdentity(dir, f)
	if err != nil {
		return &ExitError{Code: ExitFailure, Err: err}
	}
	p, body, err := upload.Build(id, name, rep, upload.Options{RedactPaths: f.redactPaths})
	if err != nil {
		return &ExitError{Code: ExitFailure, Err: err}
	}

	fmt.Fprintln(msg)
	fmt.Fprint(msg, upload.Preview(url, p))
	if !f.yes {
		if !isInteractive(cmd.InOrStdin(), cmd.OutOrStdout()) {
			fmt.Fprintln(msg, "Not uploaded: no terminal to confirm. Re-run with --yes to upload.")
			return &ExitError{Code: ExitPending}
		}
		if !confirm(bufio.NewReader(cmd.InOrStdin()), msg, "Upload this report?") {
			fmt.Fprintln(msg, "Not uploaded.")
			return nil
		}
	}
	res, err := upload.Send(cmd.Context(), nil, url, key, body, "seniorkit/"+buildinfo.Version)
	if err != nil {
		return &ExitError{Code: ExitFailure, Err: err}
	}
	if st.ProjectID == "" {
		root, _ := filepath.Abs(dir)
		st.ProjectID = id
		if err := st.Save(root); err != nil {
			return &ExitError{Code: ExitFailure, Err: fmt.Errorf("uploaded, but could not save the project id: %w", err)}
		}
	}
	fmt.Fprintf(msg, "Uploaded report %s (score %d).\n", res.ID, res.Score)
	return nil
}
