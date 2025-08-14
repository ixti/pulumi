// Copyright 2016-2024, Pulumi Corporation.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package stack

import (
	"context"
	"fmt"
	"io"
	"os"
	"regexp"

	"github.com/spf13/cobra"

	"github.com/pulumi/pulumi/pkg/v3/backend"
	"github.com/pulumi/pulumi/pkg/v3/backend/display"
	cmdBackend "github.com/pulumi/pulumi/pkg/v3/cmd/pulumi/backend"
	"github.com/pulumi/pulumi/pkg/v3/resource/deploy"
	"github.com/pulumi/pulumi/pkg/v3/resource/stack"
	pkgWorkspace "github.com/pulumi/pulumi/pkg/v3/workspace"
	"github.com/pulumi/pulumi/sdk/v3/go/common/diag"
	"github.com/pulumi/pulumi/sdk/v3/go/common/util/cmdutil"
)

var stackReadmeOutputPlaceholderPattern = regexp.MustCompile(`\${outputs\.([^{}]+)}`)

func newStackReadmeCmd() *cobra.Command {
	var socmd stackReadmeCmd

	cmd := &cobra.Command{
		Use:   "readme",
		Args:  cmdutil.NoArgs,
		Short: "Show a stack's readme",
		Long:  "Show a stack's readme.",
		RunE: func(cmd *cobra.Command, args []string) error {
			return socmd.Run(cmd.Context(), args)
		},
	}

	cmd.PersistentFlags().StringVarP(
		&socmd.stackName, "stack", "s", "", "The name of the stack to operate on. Defaults to the current stack")

	return cmd
}

type stackReadmeCmd struct {
	stackName string

	ws pkgWorkspace.Context
	OS string // defaults to runtime.GOOS

	// requireStack is a reference to the top-level requireStack function.
	// This is a field on stackOutputCmd so that we can replace it
	// from tests.
	requireStack func(
		ctx context.Context, sink diag.Sink, ws pkgWorkspace.Context, lm cmdBackend.LoginManager,
		name string, lopt LoadOption, opts display.Options,
	) (backend.Stack, error)

	Stdout io.Writer // defaults to os.Stdout
}

func (cmd *stackReadmeCmd) Run(ctx context.Context, args []string) error {
	opts := display.Options{
		Color: cmdutil.GetGlobalColorization(),
	}

	requireStack := RequireStack
	if cmd.requireStack != nil {
		requireStack = cmd.requireStack
	}

	if cmd.ws == nil {
		cmd.ws = pkgWorkspace.Instance
	}

	// Fetch the current stack and its output properties.
	s, err := requireStack(
		ctx,
		cmdutil.Diag(),
		cmd.ws,
		cmdBackend.DefaultLoginManager,
		cmd.stackName,
		LoadOnly,
		opts,
	)
	if err != nil {
		return err
	}

	snap, err := s.Snapshot(ctx, stack.DefaultSecretsProvider)
	if err != nil {
		return err
	}

	readme, err := getStackReadme(snap)
	if err != nil {
		return err
	}

	stdout := io.Writer(os.Stdout)
	if cmd.Stdout != nil {
		stdout = cmd.Stdout
	}

	stdout.Write([]byte(readme))

	return nil
}

func getStackReadme(snap *deploy.Snapshot) (string, error) {
	outputs, err := getStackOutputs(snap, false)
	if err != nil {
		return "", fmt.Errorf("getting outputs: %w", err)
	}

	if outputs == nil {
		return "", fmt.Errorf("stack does not have any outputs")
	}

	readme, has := outputs["readme"]

	if !has {
		return "", fmt.Errorf("stack does not have a readme output property")
	}

	readmeStr, ok := readme.(string)
	if !ok {
		return "", fmt.Errorf("stack readme output property is not a string")
	}

	interpolatedReadme := stackReadmeOutputPlaceholderPattern.
		ReplaceAllStringFunc(readmeStr, func(match string) string {
			outputName := stackReadmeOutputPlaceholderPattern.FindStringSubmatch(match)[1]

			outputValue, has := outputs[outputName]

			if !has {
				return match
			}

			return fmt.Sprintf("%v", outputValue)
		})

	return interpolatedReadme, nil
}
