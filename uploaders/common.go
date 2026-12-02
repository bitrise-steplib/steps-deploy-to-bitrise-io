package uploaders

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	androidparser "github.com/bitrise-io/go-android/v2/metaparser"
	iosparser "github.com/bitrise-io/go-xcode/v2/metaparser"
)

type ArtifactURLs struct {
	PublicInstallPageURL string
	PermanentDownloadURL string
	DetailsPageURL       string
}

type AppDeploymentMetaData struct {
	AndroidArtifactInfo    *androidparser.ArtifactMetadata
	IOSArtifactInfo        *iosparser.ArtifactMetadata
	NotifyUserGroups       string
	AlwaysNotifyUserGroups string
	NotifyEmails           string
	IsEnablePublicPage     bool
}

// addAppDeploymentMetaData adds the installable artifact's metadata and notification settings
// to the form data of the finish (multipart) upload request.
func addAppDeploymentMetaData(data url.Values, appDeploymentMeta *AppDeploymentMetaData) error {
	if appDeploymentMeta == nil {
		return nil
	}

	var artifactInfoBytes []byte
	var err error
	if appDeploymentMeta.IOSArtifactInfo != nil {
		artifactInfoBytes, err = json.Marshal(appDeploymentMeta.IOSArtifactInfo)
	} else if appDeploymentMeta.AndroidArtifactInfo != nil {
		artifactInfoBytes, err = json.Marshal(appDeploymentMeta.AndroidArtifactInfo)
	} else {
		err = fmt.Errorf("artifact metadata is missing")
	}
	if err != nil {
		return fmt.Errorf("failed to marshal app deployment meta: %s", err)
	}

	if artifactInfo := string(artifactInfoBytes); artifactInfo != "" {
		data["artifact_info"] = []string{artifactInfo}
	}
	if appDeploymentMeta.NotifyUserGroups != "" {
		data["notify_user_groups"] = []string{appDeploymentMeta.NotifyUserGroups}
	}
	if appDeploymentMeta.AlwaysNotifyUserGroups != "" {
		data["always_notify_user_groups"] = []string{appDeploymentMeta.AlwaysNotifyUserGroups}
	}
	if appDeploymentMeta.NotifyEmails != "" {
		data["notify_emails"] = []string{appDeploymentMeta.NotifyEmails}
	}
	if appDeploymentMeta.IsEnablePublicPage {
		data["is_enable_public_page"] = []string{"yes"}
	}

	return nil
}

type ArtifactArgs struct {
	Path     string
	FileSize int64 // bytes
}

type TransferDetails struct {
	Size      int64
	Duration  time.Duration
	Hostname  string
	Multipart *MultipartTransferDetails
}

type MultipartTransferDetails struct {
	PartCount   int
	PartSize    int64
	Concurrency int
}

func printableAppInfo(appInfo interface{}) string {
	bytes, err := json.Marshal(appInfo)
	if err != nil {
		return fmt.Sprintf("failed to marshal app info: %+v, error: %s", appInfo, err)
	}

	return string(bytes)
}

func extractHost(downloadURL string) string {
	u, err := url.Parse(downloadURL)
	if err != nil {
		return "unknown"
	}

	return strings.TrimPrefix(u.Hostname(), "www.")
}
