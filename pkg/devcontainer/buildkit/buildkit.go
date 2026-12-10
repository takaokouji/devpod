package buildkit

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	buildkit "github.com/moby/buildkit/client"
	"github.com/moby/buildkit/session"
	"github.com/moby/buildkit/session/auth/authprovider"
	"github.com/skevetter/devpod/pkg/devcontainer/build"
	"github.com/skevetter/devpod/pkg/docker"
	"github.com/skevetter/log"
	"github.com/tonistiigi/fsutil"
)

// Names of the local mounts that the dockerfile frontend reads the build
// context and the Dockerfile from.
const (
	localContext    = "context"
	localDockerfile = "dockerfile"
)

func Build(
	ctx context.Context,
	client *buildkit.Client,
	writer io.Writer,
	platform string,
	options *build.BuildOptions,
	log log.Logger,
) error {
	dockerConfig, err := docker.LoadDockerConfig()
	if err != nil {
		return err
	}

	// cache from
	cacheFrom, err := ParseCacheEntry(options.CacheFrom)
	if err != nil {
		return err
	}
	cacheTo, err := ParseCacheEntry(options.CacheTo)
	if err != nil {
		return err
	}

	// is context stream?
	attachable := []session.Attachable{}
	attachable = append(
		attachable,
		authprovider.NewDockerAuthProvider(
			authprovider.DockerAuthProviderConfig{
				AuthConfigProvider: authprovider.LoadAuthConfig(dockerConfig),
			},
		),
	)

	// create solve options
	solveOptions := buildkit.SolveOpt{
		Frontend: "dockerfile.v0",
		FrontendAttrs: map[string]string{
			"filename": filepath.Base(options.Dockerfile),
			"context":  options.Context,
		},
		Session:      attachable,
		CacheImports: cacheFrom,
		CacheExports: cacheTo,
	}

	// set options target
	if options.Target != "" {
		solveOptions.FrontendAttrs["target"] = options.Target
	}

	// add platforms
	if platform != "" {
		solveOptions.FrontendAttrs["platform"] = platform
	}

	// add context and dockerfile to local mounts
	localDirs := map[string]string{
		localContext:    options.Context,
		localDockerfile: filepath.Dir(options.Dockerfile),
	}

	// multi contexts
	for k, v := range options.Contexts {
		st, err := os.Stat(v)
		if err != nil {
			return fmt.Errorf("failed to get build context %v: %w", k, err)
		}
		if !st.IsDir() {
			return fmt.Errorf("build context '%s' is not a directory", v)
		}
		localName := k
		if k == localContext || k == localDockerfile {
			localName = "_" + k // underscore to avoid collisions
		}
		localDirs[localName] = v
		solveOptions.FrontendAttrs["context:"+k] = "local:" + localName
	}

	solveOptions.LocalMounts, err = localMounts(localDirs)
	if err != nil {
		return err
	}

	// load?
	if options.Load {
		solveOptions.Exports = append(solveOptions.Exports, buildkit.ExportEntry{
			Type: "moby",
			Attrs: map[string]string{
				"name": strings.Join(options.Images, ","),
			},
		})
	} else if options.Push {
		solveOptions.Exports = append(solveOptions.Exports, buildkit.ExportEntry{
			Type: "image",
			Attrs: map[string]string{
				"name":           strings.Join(options.Images, ","),
				"name-canonical": "",
				"push":           "true",
			},
		})
	}

	// add labels
	for k, v := range options.Labels {
		solveOptions.FrontendAttrs["label:"+k] = v
	}

	// add build args
	for key, value := range options.BuildArgs {
		solveOptions.FrontendAttrs["build-arg:"+key] = value
	}

	// add additional build cli options
	// TODO: convert options.CliOpts into a solveOptions.FrontendAttr

	pw, err := NewPrinter(ctx, writer)
	if err != nil {
		return err
	}

	// build
	_, err = client.Solve(ctx, nil, solveOptions, pw.Status())
	if err != nil {
		return err
	}

	return nil
}

// localMounts turns local directories into the file systems buildkit reads
// them from. It replaces SolveOpt.LocalDirs, which buildkit removed.
func localMounts(dirs map[string]string) (map[string]fsutil.FS, error) {
	mounts := make(map[string]fsutil.FS, len(dirs))
	for name, dir := range dirs {
		fs, err := fsutil.NewFS(dir)
		if err != nil {
			return nil, fmt.Errorf("failed to open build context %s (%s): %w", name, dir, err)
		}
		mounts[name] = fs
	}
	return mounts, nil
}
