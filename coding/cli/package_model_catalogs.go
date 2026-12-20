package cli

// Ports packages/coding-agent/src/package-manager-cli.ts:583-615.

import (
	"context"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Pi-in-Go/PiG/ai"
	"github.com/Pi-in-Go/PiG/coding"
)

type packageModelRuntime interface {
	Refresh(context.Context, ...ai.ModelsRefreshOptions) ai.ModelsRefreshResult
}

var createPackageModelRuntime = func(ctx context.Context, options coding.CreateModelRuntimeOptions) (packageModelRuntime, error) {
	return coding.CreateModelRuntime(ctx, options)
}

func refreshModelCatalogs(agentDir string) error {
	// upstream: packages/coding-agent/src/package-manager-cli.ts:refreshModelCatalogs
	ctx, cancel := context.WithTimeout(context.Background(), 15000*time.Millisecond)
	defer cancel()
	modelsPath := filepath.Join(agentDir, "models.json")
	runtime, err := createPackageModelRuntime(ctx, coding.CreateModelRuntimeOptions{
		AuthPath: filepath.Join(agentDir, "auth.json"), ModelsPath: new(&modelsPath), AllowModelNetwork: false,
	})
	if err != nil {
		return err
	}
	result := runtime.Refresh(ctx, ai.ModelsRefreshOptions{AllowNetwork: new(true), Force: new(true)})
	if result.Aborted {
		return fmt.Errorf("Model catalog refresh timed out.")
	}
	order := slices.Clone(result.ErrorOrder)
	for _, id := range slices.Sorted(maps.Keys(result.Errors)) {
		if !slices.Contains(order, id) {
			order = append(order, id)
		}
	}
	var failures []string
	for _, id := range order {
		err := result.Errors[id]
		failures = append(failures, id+": "+err.Error())
	}
	if len(failures) > 0 {
		return fmt.Errorf("Could not refresh model catalogs: %s", strings.Join(failures, "; "))
	}
	fmt.Println(chalkGreen("Model catalogs refreshed"))
	return nil
}
