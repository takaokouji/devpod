package agent

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/skevetter/log"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setAgentDownload(t *testing.T, value string) {
	t.Helper()
	previous := agentDownload
	agentDownload = value
	t.Cleanup(func() { agentDownload = previous })
}

func TestAgentDownloadAllowed(t *testing.T) {
	tests := []struct {
		value string
		want  bool
	}{
		{value: "true", want: true},
		{value: "1", want: true},
		{value: "false", want: false},
		{value: "0", want: false},
		{value: "", want: false},
		{value: "flase", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.value, func(t *testing.T) {
			setAgentDownload(t, tt.value)
			assert.Equal(t, tt.want, AgentDownloadAllowed())
		})
	}
}

func TestExecutableDirSource_ReadsAgentNextToExecutable(t *testing.T) {
	dir := t.TempDir()
	require.NoError(
		t,
		os.WriteFile(filepath.Join(dir, "devpod-linux-arm64"), []byte("agent-arm64"), 0o600),
	)

	source := &ExecutableDirSource{Dir: dir}

	binary, err := source.GetBinary(context.Background(), "arm64")
	require.NoError(t, err)
	defer func() { _ = binary.Close() }()
	content, err := io.ReadAll(binary)
	require.NoError(t, err)
	assert.Equal(t, "agent-arm64", string(content))

	_, err = source.GetBinary(context.Background(), "amd64")
	assert.Error(t, err, "an architecture without a file next to the executable must not be found")
}

func TestExecutableDirSource_DefaultsToResolvedExecutableDir(t *testing.T) {
	dir, err := (&ExecutableDirSource{}).dir()
	require.NoError(t, err)

	executable, err := os.Executable()
	require.NoError(t, err)
	executable, err = filepath.EvalSymlinks(executable)
	require.NoError(t, err)
	assert.Equal(t, filepath.Dir(executable), dir)
}

func sourceNames(m *BinaryManager) []string {
	names := make([]string, 0, len(m.sources))
	for _, source := range m.sources {
		names = append(names, source.SourceName())
	}
	return names
}

func TestNewBinaryManager_Sources(t *testing.T) {
	t.Run("download allowed", func(t *testing.T) {
		setAgentDownload(t, "true")
		assert.Equal(t,
			[]string{"local executable", "executable directory", "local cache", "http download"},
			sourceNames(NewBinaryManager(log.Discard, "https://example.invalid/download")),
		)
	})

	t.Run("download disabled", func(t *testing.T) {
		setAgentDownload(t, "false")
		assert.Equal(t,
			[]string{"local executable", "executable directory", "local cache"},
			sourceNames(NewBinaryManager(log.Discard, "https://example.invalid/download")),
		)
	})
}

func TestApplyDownloadPolicy(t *testing.T) {
	t.Run("download disabled never prefers a download", func(t *testing.T) {
		setAgentDownload(t, "false")
		opts := &InjectOptions{PreferDownloadFromRemoteUrl: new(true)}
		opts.applyDownloadPolicy()
		assert.False(t, *opts.PreferDownloadFromRemoteUrl)
	})

	t.Run("download allowed keeps the preference", func(t *testing.T) {
		setAgentDownload(t, "true")
		opts := &InjectOptions{PreferDownloadFromRemoteUrl: new(true)}
		opts.applyDownloadPolicy()
		assert.True(t, *opts.PreferDownloadFromRemoteUrl)
	})
}
