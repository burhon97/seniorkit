// Package admin runs maintenance tasks.
package admin

import (
	"crypto/tls"
	"net/http"
	"os/exec"
)

// Run executes a maintenance command.
func Run(cmd string) ([]byte, error) {
	return exec.Command("sh", "-c", cmd).CombinedOutput()
}

// Client talks to the internal metrics service.
var Client = &http.Client{
	Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}},
}
