package coding

import (
	"context"
	"testing"
	"testing/synctest"

	"github.com/Pi-in-Go/PiG/ai"
)


func TestNativeRefreshCancellationRejectsLatePublication(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Services created in the bubble own the registration refresh admitted there.
		services, _ := nativeCompatServices(t, "", nil)
		started, release, settled := make(chan struct{}), make(chan struct{}), make(chan struct{})
		provider := nativeCompatProvider(nativeCompatModel("base", "native-cancel", "https://fixture.invalid"))
		mutated := false
		provider.RefreshModels = func(refresh ai.RefreshModelsContext) error {
			close(started)
			<-release
			defer close(settled)
			_, err := refresh.Publish(ai.ModelsPublication{Update: func() { mutated = true }})
			return err
		}
		if err := services.ModelRuntime().RegisterNativeProvider(provider); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		result := make(chan ai.ModelsRefreshResult, 1)
		go func() {
			result <- services.ModelRuntime().Refresh(ctx, ai.ModelsRefreshOptions{AllowNetwork: new(false)})
		}()
		<-started
		cancel()
		if got := <-result; !got.Aborted {
			t.Fatalf("refresh=%+v", got)
		}
		close(release)
		<-settled
		synctest.Wait()
		if mutated {
			t.Fatal("cancelled publication mutated catalog")
		}
	})
}

func BenchmarkNativeModelLookup(b *testing.B) {
	services, err := CreateAgentSessionServices(CreateAgentSessionServicesOptions{CWD: b.TempDir(), AgentDir: b.TempDir()})
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(services.Close)
	model := nativeCompatModel("native", "benchmark-native", "https://fixture.invalid")
	if err := services.ModelRuntime().RegisterNativeProvider(nativeCompatProvider(model)); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if services.ModelRuntime().GetModel("benchmark-native", "native") == nil {
			b.Fatal("model missing")
		}
	}
}
