package download

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	getter "github.com/hashicorp/go-getter"
)

const (
	linuxROCm   = "llama-b13548-bin-ubuntu-rocm-10.0-x64.tar.gz"
	windowsROCm = "llama-b13548-bin-win-rocm-10.0-x64.zip"
)

// serveSources serves a manifest for tag with its own assets for each repository.
func serveSources(t *testing.T, tag string, upstream, builder []string) {
	t.Helper()

	list := func(names []string) string {
		assets := make([]string, len(names))
		for i, name := range names {
			assets[i] = fmt.Sprintf("%q:{\"sha256\":%q}", name, aDigest)
		}
		return strings.Join(assets, ",")
	}
	body := fmt.Sprintf(`{"version":1,"tag":%q,"upstream_tag":%q,"sources":{
		"hybridgroup/llama-cpp-builder":{"tag":%q,"assets":{%s}},
		"ggml-org/llama.cpp":{"tag":%q,"assets":{%s}}}}`,
		tag, tag, tag, list(builder), tag, list(upstream))

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, "/"+tag+".json") {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		fmt.Fprint(w, body)
	}))
	t.Cleanup(server.Close)

	originalAsset, originalPages := manifestAssetURL, digestsURL
	manifestAssetURL = server.URL + "/releases/download/%[1]s/%[1]s.json"
	digestsURL = server.URL + "/digests/%s.json"
	t.Cleanup(func() { manifestAssetURL, digestsURL = originalAsset, originalPages })
}

// notFoundGets makes every download fail with a 404 and records the URLs asked for.
func notFoundGets(t *testing.T) *[]string {
	t.Helper()

	var asked []string
	original := getFunc
	getFunc = func(_ context.Context, asset Asset, _ string, _ getter.ProgressTracker) error {
		asked = append(asked, asset.URL)
		return fmt.Errorf("%w: %s", ErrFileNotFound, asset.URL)
	}
	t.Cleanup(func() { getFunc = original })

	return &asked
}

var linuxROCmTarget = Target{Arch: AMD64, OS: Linux, Processor: ROCm, Version: "b13548"}

func TestInstallReportsAnAssetTheReleaseDoesNotPublish(t *testing.T) {
	serveSources(t, "b13548", []string{windowsROCm}, []string{"llama-b13548-bin-ubuntu-cuda-x64.tar.gz"})
	notFoundGets(t)

	err := Install(context.Background(), linuxROCmTarget, t.TempDir(), nil, nil)
	if !errors.Is(err, ErrAssetUnavailable) {
		t.Fatalf("Install() = %v, want ErrAssetUnavailable", err)
	}
	if errors.Is(err, ErrFileNotFound) {
		t.Errorf("Install() = %v, want no ErrFileNotFound", err)
	}
	for _, want := range []string{"b13548", "linux amd64 rocm", linuxROCm} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("Install() = %q, want it to name %q", err, want)
		}
	}
}

func TestInstallKeepsANotFoundForAListedAsset(t *testing.T) {
	// A listed asset that answers 404 may still be uploading.
	serveSources(t, "b13548", []string{linuxROCm}, nil)
	notFoundGets(t)

	err := Install(context.Background(), linuxROCmTarget, t.TempDir(), nil, nil)
	if !errors.Is(err, ErrFileNotFound) || errors.Is(err, ErrAssetUnavailable) {
		t.Errorf("Install() = %v, want only ErrFileNotFound", err)
	}
}

func TestInstallKeepsANotFoundWithNoManifest(t *testing.T) {
	notFoundGets(t)

	err := Install(context.Background(), linuxROCmTarget, t.TempDir(), nil, nil)
	if !errors.Is(err, ErrFileNotFound) || errors.Is(err, ErrAssetUnavailable) {
		t.Errorf("Install() = %v, want only ErrFileNotFound", err)
	}
}

func TestInstallDoesNotTakeThePreviousReleaseForAnUnavailableAsset(t *testing.T) {
	serveVersionFile(t, `{"tag_name":"b13548"}`, `{"tag_name":"b13372"}`)
	serveSources(t, "b13548", []string{windowsROCm}, nil)
	asked := notFoundGets(t)

	originalDefault := DefaultVersion
	DefaultVersion = ""
	defer func() { DefaultVersion = originalDefault }()

	target := linuxROCmTarget
	target.Version = ""
	err := Install(context.Background(), target, t.TempDir(), nil, nil)
	if !errors.Is(err, ErrAssetUnavailable) {
		t.Fatalf("Install() = %v, want ErrAssetUnavailable", err)
	}
	for _, url := range *asked {
		if strings.Contains(url, "b13372") {
			t.Errorf("Install() tried the previous release: %s", url)
		}
	}
}

func TestInstallTakesABuilderCopyOfAnUnpublishedAsset(t *testing.T) {
	serveSources(t, "b13548", []string{windowsROCm}, []string{linuxROCm})
	got := recordAssets(t)

	if err := Install(context.Background(), linuxROCmTarget, t.TempDir(), nil, nil); err != nil {
		t.Fatalf("Install() failed: %v", err)
	}

	want := "https://github.com/hybridgroup/llama-cpp-builder/releases/download/b13548/" + linuxROCm
	if len(*got) != 1 || (*got)[0].URL != want || (*got)[0].SHA256 != aDigest {
		t.Errorf("got %v, want %s with its digest", *got, want)
	}
}

func TestInstallPrefersThePublishedAsset(t *testing.T) {
	serveSources(t, "b13548", []string{windowsROCm}, []string{windowsROCm})
	got := recordAssets(t)

	target := linuxROCmTarget
	target.OS = Windows
	if err := Install(context.Background(), target, t.TempDir(), nil, nil); err != nil {
		t.Fatalf("Install() failed: %v", err)
	}

	want := "https://github.com/ggml-org/llama.cpp/releases/download/b13548/" + windowsROCm
	if len(*got) != 1 || (*got)[0].URL != want {
		t.Errorf("got %v, want %s", *got, want)
	}
}
