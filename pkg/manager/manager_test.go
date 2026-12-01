package manager

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	imagev1 "github.com/openshift/api/image/v1"
	imageclientset "github.com/openshift/client-go/image/clientset/versioned"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/rest"
)

func TestDefaultMceUserConfigDuration(t *testing.T) {
	config := defaultMceUserConfig()

	if config.MaxClusters != 1 {
		t.Errorf("MaxClusters = %d, want 1", config.MaxClusters)
	}
	if config.MaxClusterAge != int(MaxMCEDuration/time.Hour) {
		t.Errorf("MaxClusterAge = %d, want %d hours", config.MaxClusterAge, int(MaxMCEDuration/time.Hour))
	}
	if got := defaultMceDuration(config.MaxClusterAge); got != MaxMCEDuration {
		t.Errorf("defaultMceDuration() = %s, want %s", got, MaxMCEDuration)
	}
}

func Test_platformProfileSets(t *testing.T) {
	tests := []struct {
		name     string
		platform string
		want     string
	}{
		{name: "aws maps to its profile set", platform: "aws", want: "openshift-org-aws"},
		{name: "azure maps to its profile set", platform: "azure", want: "openshift-org-azure"},
		{name: "gcp maps to its profile set", platform: "gcp", want: "openshift-org-gcp"},
		{name: "unknown platform has no profile set", platform: "metal", want: ""},
		{name: "empty platform has no profile set", platform: "", want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := platformProfileSets[tt.platform]; got != tt.want {
				t.Errorf("platformProfileSets[%q] = %q, want %q", tt.platform, got, tt.want)
			}
		})
	}
}

func Test_containsValidVersion(t *testing.T) {
	type args struct {
		listOfImageOrVersionOrPRs []string
	}
	tests := []struct {
		name string
		args args
		want bool
	}{
		{
			name: "Empty arguments: 'launch'",
			args: args{
				listOfImageOrVersionOrPRs: []string{""},
			},
			want: false,
		},
		{
			name: "Valid version by itself: 'launch 4.19'",
			args: args{
				listOfImageOrVersionOrPRs: []string{"4.19"},
			},
			want: true,
		},
		{
			name: "Valid nightly version by itself: 'launch 4.19-nightly'",
			args: args{
				listOfImageOrVersionOrPRs: []string{"4.19"},
			},
			want: true,
		},
		{
			name: "Valid dot nightly version by itself: 'launch 4.19.nightly'",
			args: args{
				listOfImageOrVersionOrPRs: []string{"4.19"},
			},
			want: true,
		},
		{
			name: "Valid nightly version with 6 digit tail by itself: 'launch 4.20.0-0.nightly-2025-04-02-081925'",
			args: args{
				listOfImageOrVersionOrPRs: []string{"4.20.0-0.nightly-2025-04-02-081925"},
			},
			want: true,
		},
		{
			name: "Valid latest nightly version by itself : 'launch 4.20.0-0.nightly'",
			args: args{
				listOfImageOrVersionOrPRs: []string{"4.20.0-0.nightly"},
			},
			want: true,
		},
		{
			name: "Valid nightly version with 6 digit tail by itself: 'launch 4.20.0-0.nightly-2025-04-02-081925'",
			args: args{
				listOfImageOrVersionOrPRs: []string{"4.20.0-0.nightly-2025-04-02-081925"},
			},
			want: true,
		},

		{
			name: "Valid latest ci version by itself : 'launch 4.20.0-0.ci'",
			args: args{
				listOfImageOrVersionOrPRs: []string{"4.20.0-0.ci"},
			},
			want: true,
		},
		{
			name: "Valid ci version with 6 digit tail by itself: 'launch 4.20.ci-2025-04-02-081925'",
			args: args{
				listOfImageOrVersionOrPRs: []string{"4.20.ci-2025-04-02-081925"},
			},
			want: true,
		},
		{
			name: "Valid ci version by itself: 'launch 4.20.ci'",
			args: args{
				listOfImageOrVersionOrPRs: []string{"4.20.ci"},
			},
			want: true,
		},
		{
			name: "Valid nightly registry version by itself: 'launch registry.ci.openshift.org/ocp/release:4.20.0-0.nightly-2025-04-02-081925'",
			args: args{
				listOfImageOrVersionOrPRs: []string{"registry.ci.openshift.org/ocp/release:4.20.0-0.nightly-2025-04-02-081925"},
			},
			want: true,
		},
		{
			name: "Valid ci registry version by itself: 'launch registry.ci.openshift.org/ocp/release:4.20.0-0.ci-2025-04-02-081925'",
			args: args{
				listOfImageOrVersionOrPRs: []string{"registry.ci.openshift.org/ocp/release:4.20.0-0.ci-2025-04-02-081925"},
			},
			want: true,
		},
		{
			name: "Valid registry.ci PullSpec with tag: 'launch registry.ci.openshift.org/rhcos-devel/v4.20.0:4.20.0-ec.5'",
			args: args{
				listOfImageOrVersionOrPRs: []string{"registry.ci.openshift.org/rhcos-devel/v4.20.0:4.20.0-ec.5"},
			},
			want: true,
		},
		{
			name: "Valid registry.ci PullSpec with SHA: 'launch registry.ci.openshift.org/rhcos-devel/v4.20.0@sha256:3eb762ec9a082184f5b10adf850e897ab51556403a1f6aed70063aa0b7ad507d'",
			args: args{
				listOfImageOrVersionOrPRs: []string{"registry.ci.openshift.org/rhcos-devel/v4.20.0@sha256:3eb762ec9a082184f5b10adf850e897ab51556403a1f6aed70063aa0b7ad507d"},
			},
			want: true,
		},
		{
			name: "Valid quay.io PullSpec with SHA: 'launch quay.io/myname/v4.20.0@sha256:3eb762ec9a082184f5b10adf850e897ab51556403a1f6aed70063aa0b7ad507d'",
			args: args{
				listOfImageOrVersionOrPRs: []string{"quay.io/myname/v4.20.0@sha256:3eb762ec9a082184f5b10adf850e897ab51556403a1f6aed70063aa0b7ad507d"},
			},
			want: true,
		},
		{
			name: "Valid registry.mydomain.openshift.org PullSpec with SHA: 'launch registry.mydomain.openshift.org/some-ns/v4.20.0@sha256:3eb762ec9a082184f5b10adf850e897ab51556403a1f6aed70063aa0b7ad507d'",
			args: args{
				listOfImageOrVersionOrPRs: []string{"registry.mydomain.openshift.org/some-ns/v4.20.0@sha256:3eb762ec9a082184f5b10adf850e897ab51556403a1f6aed70063aa0b7ad507d"},
			},
			want: true,
		},
		{
			name: "Invalid registry.ci PullSpec (missing tag or SHA): 'launch registry.ci.openshift.org/rhcos-devel/v4.20.0'",
			args: args{
				listOfImageOrVersionOrPRs: []string{"registry.ci.openshift.org/rhcos-devel/v4.20.0"},
			},
			want: false,
		},
		{
			name: "Invalid registry.ci PullSpec (missing v prefix and tag): 'launch registry.ci.openshift.org/rhcos-devel/4.20.0'",
			args: args{
				listOfImageOrVersionOrPRs: []string{"registry.ci.openshift.org/rhcos-devel/4.20.0"},
			},
			want: false,
		},
		{
			name: "Invalid registry.ci PullSpec (missing tag but has v prefix): 'launch registry.ci.openshift.org/rhcos-devel/v4.20.0'",
			args: args{
				listOfImageOrVersionOrPRs: []string{"registry.ci.openshift.org/rhcos-devel/v4.20.0"},
			},
			want: false,
		},
		{
			name: "Using a pull request without version specified: 'launch openshift/installer#7160'",
			args: args{
				listOfImageOrVersionOrPRs: []string{"openshift/installer#7160"},
			},
			want: false,
		},
		{
			name: "Using a pull request with a version specified: 'launch 4.19,openshift/installer#7160'",
			args: args{
				listOfImageOrVersionOrPRs: []string{"4.19", "openshift/installer#7160"},
			},
			want: true,
		},
		{
			name: "Using a pull request with a version specified as the second parameter: 'launch openshift/installer#7160,4.19'",
			args: args{
				listOfImageOrVersionOrPRs: []string{"openshift/installer#7160", "4.19"},
			},
			want: true,
		},
		{
			name: "Using two pull requests: 'launch openshift/installer#7160,openshift/machine-config-operator#3688'",
			args: args{
				listOfImageOrVersionOrPRs: []string{"openshift/installer#7160", "openshift/machine-config-operator#3688"},
			},
			want: false,
		},
		{
			name: "Using two pull requests with version: 'launch 4.19,openshift/installer#7160,openshift/machine-config-operator#3688'",
			args: args{
				listOfImageOrVersionOrPRs: []string{"4.19", "openshift/installer#7160", "openshift/machine-config-operator#3688"},
			},
			want: true,
		},
		{
			name: "Quay with ec tag: 'launch quay.io/openshift-release-dev/ocp-release:4.19.0-ec.4-x86_64'",
			args: args{
				listOfImageOrVersionOrPRs: []string{"quay.io/openshift-release-dev/ocp-release:4.19.0-ec.4-x86_64"},
			},
			want: true,
		},
		{
			name: "Quay nightly dev release: 'launch quay.io/openshift-release-dev/dev-release:4.20.0-0.nightly-2025-04-17-181203'",
			args: args{
				listOfImageOrVersionOrPRs: []string{"quay.io/openshift-release-dev/dev-release:4.20.0-0.nightly-2025-04-17-181203"},
			},
			want: true,
		},
		{
			name: "Quay nightly-priv release: 'launch quay.io/openshift-release-dev/dev-release-priv:4.20.0-0.nightly-priv-2025-04-15-035225'",
			args: args{
				listOfImageOrVersionOrPRs: []string{"quay.io/openshift-release-dev/dev-release-priv:4.20.0-0.nightly-priv-2025-04-15-035225"},
			},
			want: true,
		},
		{
			name: "OKD SCOS EC tag: 'launch quay.io/okd/scos-release:4.19.0-okd-scos.ec.8'",
			args: args{
				listOfImageOrVersionOrPRs: []string{"quay.io/okd/scos-release:4.19.0-okd-scos.ec.8"},
			},
			want: true,
		},
		{
			name: "OKD release: 'launch quay.io/openshift/okd:4.15.0-0.okd-2024-03-10-010116'",
			args: args{
				listOfImageOrVersionOrPRs: []string{"quay.io/openshift/okd:4.15.0-0.okd-2024-03-10-010116"},
			},
			want: true,
		},
		{
			name: "OKD registry release: 'launch registry.ci.openshift.org/origin/release-scos:4.19.0-0.okd-scos-2025-04-17-091854'",
			args: args{
				listOfImageOrVersionOrPRs: []string{"registry.ci.openshift.org/origin/release-scos:4.19.0-0.okd-scos-2025-04-17-091854"},
			},
			want: true,
		},
		{
			name: "nightly-priv release: 'launch registry.ci.openshift.org/ocp-priv/release-priv:4.20.0-0.nightly-priv-2025-04-15-170718'",
			args: args{
				listOfImageOrVersionOrPRs: []string{"registry.ci.openshift.org/ocp-priv/release-priv:4.20.0-0.nightly-priv-2025-04-15-170718"},
			},
			want: true,
		},
		{
			name: "Konflux nightly release: 'launch registry.ci.openshift.org/ocp/konflux-release:4.20.0-0.konflux-nightly-2025-04-17-181101'",
			args: args{
				listOfImageOrVersionOrPRs: []string{"registry.ci.openshift.org/ocp/konflux-release:4.20.0-0.konflux-nightly-2025-04-17-181101"},
			},
			want: true,
		},
		{
			name: "Konflux nightly release image as second parameter: 'launch openshift/installer#7160,registry.ci.openshift.org/ocp/konflux-release:4.20.0-0.konflux-nightly-2025-04-17-181101'",
			args: args{
				listOfImageOrVersionOrPRs: []string{"openshift/installer#7160", "registry.ci.openshift.org/ocp/konflux-release:4.20.0-0.konflux-nightly-2025-04-17-181101"},
			},
			want: true,
		},
		{
			name: "Invalid container registry docker.io: 'launch docker.io/ocp/release:4.19.0-0.ci-2025-04-28-053740'",
			args: args{
				listOfImageOrVersionOrPRs: []string{"docker.io/ocp/release:4.19.0-0.ci-2025-04-28-053740"},
			},
			want: false,
		},
		{
			name: "Release built with the clusterbot 'build' command: 'launch registry.build06.ci.openshift.org/ci-ln-s6v83tt/release:latest'",
			args: args{
				listOfImageOrVersionOrPRs: []string{"registry.build06.ci.openshift.org/ci-ln-s6v83tt/release:latest"},
			},
			want: true,
		},
		{
			name: "Quay-proxy ci-quay release: 'launch quay-proxy.ci.openshift.org/openshift/ci:rc_payload__5.0.0-0.ci-quay-2026-05-04-204309'",
			args: args{
				listOfImageOrVersionOrPRs: []string{"quay-proxy.ci.openshift.org/openshift/ci:rc_payload__5.0.0-0.ci-quay-2026-05-04-204309"},
			},
			want: true,
		},
		{
			name: "Quay-proxy ci-quay release with PR: 'launch openshift/installer#7160,quay-proxy.ci.openshift.org/openshift/ci:rc_payload__5.0.0-0.ci-quay-2026-05-04-204309'",
			args: args{
				listOfImageOrVersionOrPRs: []string{"openshift/installer#7160", "quay-proxy.ci.openshift.org/openshift/ci:rc_payload__5.0.0-0.ci-quay-2026-05-04-204309"},
			},
			want: true,
		},
		{
			name: "Quay-proxy ci release without -quay: 'launch quay-proxy.ci.openshift.org/openshift/ci:rc_payload__5.0.0-0.ci-2026-05-04-204309'",
			args: args{
				listOfImageOrVersionOrPRs: []string{"quay-proxy.ci.openshift.org/openshift/ci:rc_payload__5.0.0-0.ci-2026-05-04-204309"},
			},
			want: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := containsValidVersion(tt.args.listOfImageOrVersionOrPRs); got != tt.want {
				t.Errorf("containsValidVersion() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestResolveToJobRejectsBuildWithBundle(t *testing.T) {
	t.Parallel()

	m := &jobManager{clusterPrefix: "bot-"}
	tests := []struct {
		name            string
		bundle          string
		wantBundleInErr bool
	}{
		{
			name:            "non-empty bundle",
			bundle:          "my-operator-bundle",
			wantBundleInErr: true,
		},
		{
			name:            "empty bundle",
			bundle:          "",
			wantBundleInErr: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			job, err := m.resolveToJob(&JobRequest{
				User:      "user",
				Type:      JobTypeBuild,
				JobParams: map[string]string{"bundle": tt.bundle},
				Inputs:    [][]string{{"openshift/installer#1"}},
			})
			if job != nil {
				t.Fatalf("expected nil job, got: %#v", job)
			}
			if err == nil {
				t.Fatal("expected error for build job with bundle parameter")
			}
			if !strings.Contains(err.Error(), "catalog build") {
				t.Fatalf("expected catalog build guidance, got: %v", err)
			}
			if tt.wantBundleInErr && !strings.Contains(err.Error(), tt.bundle) {
				t.Fatalf("expected bundle name in error, got: %v", err)
			}
		})
	}
}

func TestResolveImageOrVersionArm64Companion(t *testing.T) {
	imageStreams := map[string]*imagev1.ImageStream{
		"/apis/image.openshift.io/v1/namespaces/ocp-arm64/imagestreams/release-5-arm64": {
			TypeMeta:   metav1.TypeMeta{Kind: "ImageStream", APIVersion: "image.openshift.io/v1"},
			ObjectMeta: metav1.ObjectMeta{Name: "release-5-arm64", Namespace: "ocp-arm64"},
			Spec: imagev1.ImageStreamSpec{Tags: []imagev1.TagReference{
				{
					Name: "5.1.0-0.nightly-arm64-2026-01-01-000000",
					Annotations: map[string]string{
						"release.openshift.io/name":  "5.1.0-0.nightly-arm64",
						"release.openshift.io/phase": "Accepted",
					},
				},
				{Name: "5"},
			}},
		},
		"/apis/image.openshift.io/v1/namespaces/ocp/imagestreams/release-5": {
			TypeMeta:   metav1.TypeMeta{Kind: "ImageStream", APIVersion: "image.openshift.io/v1"},
			ObjectMeta: metav1.ObjectMeta{Name: "release-5", Namespace: "ocp"},
			Spec: imagev1.ImageStreamSpec{Tags: []imagev1.TagReference{
				{
					Name: "5.1.0-0.nightly-2026-01-01-000000",
					Annotations: map[string]string{
						"release.openshift.io/name":  "5.1.0-0.nightly",
						"release.openshift.io/phase": "Accepted",
					},
				},
				{Name: "5"},
			}},
		},
	}
	imageServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		is, ok := imageStreams[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(is)
	}))
	t.Cleanup(imageServer.Close)
	imageClient, err := imageclientset.NewForConfig(&rest.Config{Host: imageServer.URL})
	if err != nil {
		t.Fatalf("unable to create image client: %v", err)
	}
	m := &jobManager{imageClient: imageClient}

	tests := []struct {
		input           string
		expectedImage   string
		expectedVersion string
		expectedRun     string
	}{
		{
			input:           "5",
			expectedImage:   "registry.ci.openshift.org/ocp-arm64/release-5-arm64:5",
			expectedVersion: "5",
			expectedRun:     "registry.ci.openshift.org/ocp/release-5:5",
		},
		{
			input:           "5.1",
			expectedImage:   "registry.ci.openshift.org/ocp-arm64/release-5-arm64:5.1.0-0.nightly-arm64-2026-01-01-000000",
			expectedVersion: "5.1.0-0.nightly-arm64-2026-01-01-000000",
			expectedRun:     "registry.ci.openshift.org/ocp/release-5:5.1.0-0.nightly-2026-01-01-000000",
		},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			image, version, runImage, err := m.ResolveImageOrVersion(tt.input, "", "arm64")
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if image != tt.expectedImage {
				t.Errorf("image = %q, want %q", image, tt.expectedImage)
			}
			if version != tt.expectedVersion {
				t.Errorf("version = %q, want %q", version, tt.expectedVersion)
			}
			if runImage != tt.expectedRun {
				t.Errorf("runImage = %q, want %q", runImage, tt.expectedRun)
			}
		})
	}
}

type responseTransport struct {
	statusCode int
	body       string
}

func (t responseTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return &http.Response{
		StatusCode: t.statusCode,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(t.body)),
		Request:    req,
	}, nil
}

func releaseControllerClient(response map[string][]string, statusCode int) *http.Client {
	body := ""
	if response != nil {
		b, _ := json.Marshal(response)
		body = string(b)
	}
	return &http.Client{
		Transport: responseTransport{statusCode: statusCode, body: body},
	}
}

// newImageStreamWithTags builds an ImageStream with Spec.Tags entries for each tag name.
func newImageStreamWithTags(tagNames ...string) *imagev1.ImageStream {
	is := &imagev1.ImageStream{}
	for _, tn := range tagNames {
		is.Spec.Tags = append(is.Spec.Tags, imagev1.TagReference{
			Name: tn,
		})
	}
	return is
}

func TestFindNewestImageSpecTagWithStream(t *testing.T) {
	t.Parallel()

	apiResponse := map[string][]string{
		"5.1.0-0.nightly":  {"5.1.0-0.nightly-2026-12-01-004249", "5.1.0-0.nightly-2026-11-27-061005", "5.1.0-0.nightly-2026-11-26-014155"},
		"4.22.0-0.nightly": {"4.22.0-0.nightly-2026-11-30-135038", "4.22.0-0.nightly-2026-11-29-200116", "4.22.0-0.nightly-2026-11-29-100628"},
	}
	client := releaseControllerClient(apiResponse, http.StatusOK)
	is := newImageStreamWithTags(
		"5.1.0-0.nightly-2026-12-01-004249",
		"5.1.0-0.nightly-2026-11-27-061005",
		"5.1.0-0.nightly-2026-11-26-014155",
		"4.22.0-0.nightly-2026-11-30-135038",
		"4.22.0-0.nightly-2026-11-29-200116",
		"4.22.0-0.nightly-2026-11-29-100628",
	)

	t.Run("returns newest accepted tag", func(t *testing.T) {
		t.Parallel()
		m := &jobManager{httpClient: client}

		tag := m.findNewestImageSpecTagWithStream(is, "5.1.0-0.nightly", "amd64")
		if tag == nil {
			t.Fatal("expected non-nil tag")
		}
		if tag.Name != "5.1.0-0.nightly-2026-12-01-004249" {
			t.Errorf("got tag %q, want %q", tag.Name, "5.1.0-0.nightly-2026-12-01-004249")
		}
	})

	t.Run("returns nil when stream not in API response", func(t *testing.T) {
		t.Parallel()
		m := &jobManager{httpClient: client}

		tag := m.findNewestImageSpecTagWithStream(is, "4.18.0-0.nightly", "amd64")
		if tag != nil {
			t.Fatalf("expected nil tag, got %q", tag.Name)
		}
	})

	t.Run("returns nil on API error", func(t *testing.T) {
		t.Parallel()
		m := &jobManager{httpClient: releaseControllerClient(nil, http.StatusInternalServerError)}

		tag := m.findNewestImageSpecTagWithStream(is, "5.1.0-0.nightly", "amd64")
		if tag != nil {
			t.Fatalf("expected nil tag on API error, got %q", tag.Name)
		}
	})
}

func TestFindNewestStableImageSpecTagBySemanticMajor(t *testing.T) {
	t.Parallel()

	apiResponse := map[string][]string{
		"4-stable":       {"4.22.24", "4.22.23", "4.22.22", "4.21.12", "4.20.15", "4.19.8"},
		"4-stable-arm64": {"4.22.24", "4.22.23"},
		"5-stable":       {"5.0.3", "5.0.2", "5.0.1"},
		"5-stable-multi": {"5.0.3", "5.0.2"},
	}
	client := releaseControllerClient(apiResponse, http.StatusOK)
	is := newImageStreamWithTags("4.19.8", "4.20.15", "4.21.12", "4.22.22", "4.22.23", "4.22.24", "5.0.1", "5.0.2", "5.0.3")

	t.Run("picks highest semver matching major.minor", func(t *testing.T) {
		t.Parallel()
		m := &jobManager{httpClient: client}

		tag := m.findNewestStableImageSpecTagBySemanticMajor(is, "5.0", "amd64")
		if tag == nil {
			t.Fatal("expected non-nil tag")
		}
		if tag.Name != "5.0.3" {
			t.Errorf("got tag %q, want %q", tag.Name, "5.0.3")
		}
	})

	t.Run("returns nil when no tags match major.minor", func(t *testing.T) {
		t.Parallel()
		m := &jobManager{httpClient: client}

		tag := m.findNewestStableImageSpecTagBySemanticMajor(is, "4.11", "amd64")
		if tag != nil {
			t.Fatalf("expected nil tag, got %q", tag.Name)
		}
	})

	t.Run("returns nil on API error", func(t *testing.T) {
		t.Parallel()
		m := &jobManager{httpClient: releaseControllerClient(nil, http.StatusInternalServerError)}

		tag := m.findNewestStableImageSpecTagBySemanticMajor(is, "4.22", "amd64")
		if tag != nil {
			t.Fatalf("expected nil tag on API error, got %q", tag.Name)
		}
	})

	t.Run("uses correct stream name for arm64", func(t *testing.T) {
		t.Parallel()
		m := &jobManager{httpClient: client}

		tag := m.findNewestStableImageSpecTagBySemanticMajor(is, "4.22", "arm64")
		if tag == nil {
			t.Fatal("expected non-nil tag for arm64")
		}
		if tag.Name != "4.22.24" {
			t.Errorf("got tag %q, want %q", tag.Name, "4.22.24")
		}
	})

	t.Run("uses correct stream name for multi", func(t *testing.T) {
		t.Parallel()
		m := &jobManager{httpClient: client}

		tag := m.findNewestStableImageSpecTagBySemanticMajor(is, "5.0", "multi")
		if tag == nil {
			t.Fatal("expected non-nil tag for multi")
		}
		if tag.Name != "5.0.3" {
			t.Errorf("got tag %q, want %q", tag.Name, "5.0.3")
		}
	})

	t.Run("returns nil for invalid major.minor", func(t *testing.T) {
		t.Parallel()
		m := &jobManager{httpClient: client}

		tag := m.findNewestStableImageSpecTagBySemanticMajor(is, "not-a-version", "amd64")
		if tag != nil {
			t.Fatalf("expected nil tag for invalid version, got %q", tag.Name)
		}
	})
}
