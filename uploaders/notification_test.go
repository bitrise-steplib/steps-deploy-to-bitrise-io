package uploaders

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"

	androidparser "github.com/bitrise-io/go-android/v2/metaparser"
	"github.com/bitrise-steplib/steps-deploy-to-bitrise-io/deployment"
	"github.com/stretchr/testify/require"
)

// Test_upload_sendsNotificationSettings checks that the notification and public install page settings
// reach the finish request of both upload flows. The e2e tests can't observe notification emails,
// so this is where the form fields the server acts on are verified.
func Test_upload_sendsNotificationSettings(t *testing.T) {
	const publicInstallPageURL = "https://example.com/public-install-page"

	tests := []struct {
		name                 string
		meta                 *AppDeploymentMetaData
		wantFields           map[string]string
		wantMissingFields    []string
		wantPublicInstallURL string
	}{
		{
			name: "public install page enabled, all recipients set",
			meta: &AppDeploymentMetaData{
				AndroidArtifactInfo:    &androidparser.ArtifactMetadata{},
				NotifyUserGroups:       "testers, developers",
				AlwaysNotifyUserGroups: "admins",
				NotifyEmails:           "qa@example.com",
				IsEnablePublicPage:     true,
			},
			wantFields: map[string]string{
				"notify_user_groups":        "testers, developers",
				"always_notify_user_groups": "admins",
				"notify_emails":             "qa@example.com",
				"is_enable_public_page":     "yes",
			},
			wantPublicInstallURL: publicInstallPageURL,
		},
		{
			name: "public install page disabled",
			meta: &AppDeploymentMetaData{
				AndroidArtifactInfo: &androidparser.ArtifactMetadata{},
				NotifyUserGroups:    "testers",
				NotifyEmails:        "qa@example.com",
				IsEnablePublicPage:  false,
			},
			wantFields: map[string]string{
				"notify_user_groups": "testers",
				"notify_emails":      "qa@example.com",
			},
			wantMissingFields: []string{"is_enable_public_page", "always_notify_user_groups"},
		},
		{
			name: "no recipients",
			meta: &AppDeploymentMetaData{
				AndroidArtifactInfo: &androidparser.ArtifactMetadata{},
				NotifyUserGroups:    "none",
			},
			wantFields:        map[string]string{"notify_user_groups": "none"},
			wantMissingFields: []string{"notify_emails", "always_notify_user_groups", "is_enable_public_page"},
		},
	}

	for _, useMultipart := range []bool{false, true} {
		for _, tt := range tests {
			name := tt.name + " (single upload)"
			if useMultipart {
				name = tt.name + " (multipart upload)"
			}

			t.Run(name, func(t *testing.T) {
				content := []byte("test content")
				filePath := writeTempFile(t, content)

				var mu sync.Mutex
				var finishForm url.Values

				storageServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("ETag", `"test-etag"`)
					w.WriteHeader(http.StatusOK)
				}))
				defer storageServer.Close()

				apiServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					switch r.URL.Path {
					case "/artifacts.json":
						json.NewEncoder(w).Encode([]UploadTask{{URL: storageServer.URL, ID: 1}}) //nolint:errcheck
					case "/artifacts/create_multipart_upload.json":
						json.NewEncoder(w).Encode([]MultipartUploadTask{{ //nolint:errcheck
							PartURLs: []string{storageServer.URL},
							ID:       1,
							PartSize: int64(len(content)),
						}})
					case "/artifacts/1/finish_upload.json", "/artifacts/1/finish_multipart_upload.json":
						if err := r.ParseForm(); err != nil {
							t.Errorf("failed to parse finish request form: %s", err)
						}
						mu.Lock()
						finishForm = r.PostForm
						mu.Unlock()

						response := map[string]string{"permanent_download_url": "https://example.com/download"}
						if r.PostForm.Get("is_enable_public_page") == "yes" {
							response["public_install_page_url"] = publicInstallPageURL
						}
						json.NewEncoder(w).Encode(response) //nolint:errcheck
					default:
						t.Errorf("unexpected request: %s", r.URL.Path)
					}
				}))
				defer apiServer.Close()

				item := &deployment.DeployableItem{Path: filePath, ArchiveAsArtifact: true}
				artifact := ArtifactArgs{Path: filePath, FileSize: int64(len(content))}

				urls, err := newTestUploader(t, useMultipart).upload(apiServer.URL, "token", artifact, "android-apk", "", item, tt.meta)
				require.NoError(t, err)
				require.Len(t, urls, 1)
				require.Equal(t, tt.wantPublicInstallURL, urls[0].PublicInstallPageURL)

				mu.Lock()
				defer mu.Unlock()
				require.NotNil(t, finishForm, "finish request was not sent")
				require.NotEmpty(t, finishForm.Get("artifact_info"))
				for key, want := range tt.wantFields {
					require.Equal(t, want, finishForm.Get(key), "form field %s", key)
				}
				for _, key := range tt.wantMissingFields {
					_, found := finishForm[key]
					require.False(t, found, "form field %s should not be sent", key)
				}
			})
		}
	}
}
