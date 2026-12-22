package ai

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"
)

// scriptedCredentialStore wraps the in-memory store so a test decides what Modify and Delete do and sees what they were given.
type scriptedCredentialStore struct {
	*InMemoryCredentialStore
	modify func(ctx context.Context, providerID string, fn func(*Credential) (*Credential, error)) (*Credential, error)
	remove func(ctx context.Context, providerID string) error
}

func (s *scriptedCredentialStore) Modify(ctx context.Context, providerID string, fn func(*Credential) (*Credential, error)) (*Credential, error) {
	if s.modify != nil {
		return s.modify(ctx, providerID, fn)
	}
	return s.InMemoryCredentialStore.Modify(ctx, providerID, fn)
}

func (s *scriptedCredentialStore) Delete(ctx context.Context, providerID string) error {
	if s.remove != nil {
		return s.remove(ctx, providerID)
	}
	return s.InMemoryCredentialStore.Delete(ctx, providerID)
}

// apiKeyModels is a Models whose provider "p" uses an API-key method, over a scripted credential store.
func apiKeyModels() (*Models, *scriptedCredentialStore, *ModelsProvider) {
	store := &scriptedCredentialStore{InMemoryCredentialStore: NewInMemoryCredentialStore()}
	models := CreateModels(CreateModelsOptions{Credentials: store})
	provider := modelsRuntimeProvider(modelsRuntimeProviderInput{id: "p", auth: &ProviderAuth{APIKey: &APIKeyAuth{Name: "P", Resolve: func(context.Context, APIKeyAuthInput) (*AuthResult, error) { return nil, nil }}}})
	models.SetProvider(provider)
	return models, store, provider
}

func apiKeyCredential() Credential {
	return Credential{Type: CredentialAPIKey, Key: "key"}
}

// models.ts login (:803-812) takes `signal.throwIfAborted()` before the provider lookup and before the flow, with the signal's own reason.

// models.ts login (:810-816): `signal.throwIfAborted()` precedes the `does not support <type> login` check, so an aborted login of a provider that has no such
// login settles with the signal's reason. LoginProvider is that body for a provider the caller composed itself, without the lookup.

// models.ts :812: an unknown provider is `Unknown provider: <id>`.

// models.ts :817-818 races the flow with the signal (raceWithAbortSignal): an abort settles the login with its reason while the flow is still running, and the credential
// is not stored. A flow that returns after the abort does not turn it into a success (the race already lost).

// A flow that finishes in the same instant as the abort never wins over it: whichever the race sees first, the login settles with the reason (raceWithAbortSignal).

// models.ts :849-860: a store failure is `Credential store modify failed for <id>` with the failure as its cause, unless the signal aborted, which wins.

// models.ts :838-839: an abort before the store's modify started rejects at once, without waiting for the store.

// models.ts logout (:866-875): `signal.throwIfAborted()` first, the signal reaches the store, a failure is `Credential store delete failed for <id>` with the failure as
// its cause, and an abort wins over that wrap.
func TestModelsLogoutAbortStoreSignalAndFailureWrap(t *testing.T) {
	reason := errors.New("operator interrupt")
	diskFull := errors.New("disk full")
	t.Run("aborted first", func(t *testing.T) {
		ctx, cancel := context.WithCancelCause(t.Context())
		cancel(reason)
		models, store, _ := apiKeyModels()
		store.remove = func(context.Context, string) error { t.Error("the store was asked after the abort"); return nil }
		if err := models.Logout(ctx, "p"); !errors.Is(err, reason) {
			t.Fatalf("Logout = %v, want the signal's reason", err)
		}
	})
	t.Run("the store receives the signal", func(t *testing.T) {
		ctx, cancel := context.WithCancelCause(t.Context())
		models, store, _ := apiKeyModels()
		var given context.Context
		store.remove = func(ctx context.Context, _ string) error { given = ctx; return nil }
		if err := models.Logout(ctx, "p"); err != nil {
			t.Fatal(err)
		}
		cancel(reason)
		if given == nil || given.Err() == nil {
			t.Fatal("the store was not handed the caller's signal")
		}
	})
	t.Run("wrapped", func(t *testing.T) {
		models, store, _ := apiKeyModels()
		store.remove = func(context.Context, string) error { return diskFull }
		err := models.Logout(t.Context(), "p")
		var modelsErr *ModelsError
		if !errors.As(err, &modelsErr) || modelsErr.Code != ModelsErrorAuth || !errors.Is(err, diskFull) || modelsErr.Message != "Credential store delete failed for p: disk full" {
			t.Fatalf("error = %v, want an auth ModelsError %q caused by the store failure", err, "Credential store delete failed for p: disk full")
		}
	})
	t.Run("abort wins over the wrap", func(t *testing.T) {
		ctx, cancel := context.WithCancelCause(t.Context())
		models, store, _ := apiKeyModels()
		store.remove = func(context.Context, string) error { cancel(reason); return diskFull }
		if err := models.Logout(ctx, "p"); !errors.Is(err, reason) || errors.Is(err, diskFull) {
			t.Fatalf("Logout = %v, want the signal's reason, not the store failure", err)
		}
	})
}

// models.ts generateImages (:1021-1038) is one try/catch around auth and generation: the signal reaches the provider, and the failure that follows an abort is an
// `aborted` result, any other failure an `error` result carrying its message. transformHeaders (:914) is awaited with its rejection propagated the same way.
func TestModelsGenerateImagesAbortedSignalReachesTheProviderAndEndsAborted(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		model := typedImageModel("p1", "m")
		models := CreateModels()
		models.SetProvider(CreateProvider(CreateProviderOptions{ID: "p1", Models: []AnyModel{model}, Auth: typedNoAuth(), Images: ProviderImageAPIMap{"test-images": {
			GenerateImages: func(ctx context.Context, _ *ImageModel, _ ImagesContext, _ ImagesOptions) (AssistantImages, error) {
				<-ctx.Done()
				return AssistantImages{}, errors.New("the request failed")
			}}}}))
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan AssistantImages, 1)
		go func() { done <- models.GenerateImages(ctx, model, ImagesContext{}) }()
		synctest.Wait()
		cancel()
		select {
		case result := <-done:
			if result.StopReason != ImagesStopReasonAborted {
				t.Fatalf("result = %+v, want an aborted result", result)
			}
		case <-time.After(time.Minute):
			t.Fatal("the provider never saw the abort")
		}
	})
}

func TestModelsGenerateImagesTransformHeadersIsAwaitedWithTheSignalAndItsRejectionIsTheResult(t *testing.T) {
	model := typedImageModel("p1", "m")
	newModels := func() *Models {
		models := CreateModels()
		models.SetProvider(CreateProvider(CreateProviderOptions{ID: "p1", Models: []AnyModel{model}, Auth: typedNoAuth(), Images: ProviderImageAPIMap{"test-images": {
			GenerateImages: func(context.Context, *ImageModel, ImagesContext, ImagesOptions) (AssistantImages, error) {
				t.Error("the provider ran after transformHeaders rejected")
				return AssistantImages{}, nil
			}}}}))
		return models
	}
	t.Run("rejection", func(t *testing.T) {
		result := newModels().GenerateImages(t.Context(), model, ImagesContext{}, ModelsImagesOptions{TransformHeaders: func(context.Context, ProviderHeaders) (ProviderHeaders, error) {
			return nil, errors.New("transform refused")
		}})
		if result.StopReason != ImagesStopReasonError || result.ErrorMessage != "transform refused" {
			t.Fatalf("result = %+v, want an error result carrying the rejection", result)
		}
	})
	t.Run("signal", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			entered := make(chan struct{})
			done := make(chan AssistantImages, 1)
			models := newModels()
			go func() {
				done <- models.GenerateImages(ctx, model, ImagesContext{}, ModelsImagesOptions{TransformHeaders: func(ctx context.Context, _ ProviderHeaders) (ProviderHeaders, error) {
					close(entered)
					<-ctx.Done()
					return nil, ctx.Err()
				}})
			}()
			<-entered
			cancel()
			select {
			case result := <-done:
				if result.StopReason != ImagesStopReasonAborted {
					t.Fatalf("result = %+v, want an aborted result", result)
				}
			case <-time.After(time.Minute):
				t.Fatal("transformHeaders never saw the abort")
			}
		})
	})
}

// models.ts classify (:1039-1058) is the try/catch of generateImages around auth and classification: the signal reaches the provider, the failure that follows an
// abort is an `aborted` result and any other failure an `error` result, each carrying the failure's message.
func TestModelsClassifyAbortedSignalReachesTheProviderAndEndsAborted(t *testing.T) {
	model := classifierTestModel("p1", "m")
	newModels := func(classify func(context.Context) error) *Models {
		models := CreateModels()
		models.SetProvider(CreateProvider(CreateProviderOptions{ID: "p1", Models: []AnyModel{model}, Auth: typedNoAuth(), Classifiers: ProviderClassifierMap{"test-classifier": {
			Classify: func(ctx context.Context, _ *ClassifierModel, _ ClassifierContext, _ ClassifierOptions) (ClassifierResult, error) {
				return ClassifierResult{}, classify(ctx)
			}}}}))
		return models
	}
	t.Run("abort", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			models := newModels(func(ctx context.Context) error {
				<-ctx.Done()
				return errors.New("the request failed")
			})
			ctx, cancel := context.WithCancel(t.Context())
			done := make(chan ClassifierResult, 1)
			go func() { done <- models.Classify(ctx, model, classifierTestContext()) }()
			synctest.Wait()
			cancel()
			select {
			case result := <-done:
				if result.StopReason != ClassifierStopReasonAborted || result.ErrorMessage != "the request failed" {
					t.Fatalf("result = %+v, want an aborted result carrying the failure", result)
				}
			case <-time.After(time.Minute):
				t.Fatal("the provider never saw the abort")
			}
		})
	})
	t.Run("failure under a live signal", func(t *testing.T) {
		result := newModels(func(context.Context) error { return errors.New("the request failed") }).Classify(t.Context(), model, classifierTestContext())
		if result.StopReason != ClassifierStopReasonError || result.ErrorMessage != "the request failed" {
			t.Fatalf("result = %+v, want an error result carrying the failure", result)
		}
	})
}

// The login flow gets a context carrying the caller's values.
