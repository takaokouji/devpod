package inject

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func generateTestScript(t *testing.T, disableDownload bool) string {
	t.Helper()
	script, err := GenerateScript(Script, &Params{
		Command:              "echo hello",
		AgentRemotePath:      "/usr/local/bin/devpod",
		DownloadURLs:         NewDownloadURLs("https://example.invalid/download"),
		DisableAgentDownload: disableDownload,
	})
	require.NoError(t, err)
	return script
}

func TestGenerateScript_DisableDownload(t *testing.T) {
	assert.Contains(t, generateTestScript(t, true), `DISABLE_DOWNLOAD="true"`)
	assert.Contains(t, generateTestScript(t, false), `DISABLE_DOWNLOAD="false"`)
}

func TestGenerateScript_DownloadChecksDisableFlag(t *testing.T) {
	script := generateTestScript(t, true)
	assert.Contains(t, script, `if [ "$DISABLE_DOWNLOAD" = "true" ]; then`)
}
