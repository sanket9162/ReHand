package handler

import (
	"fmt"
	"time"

	"github.com/google/uuid"
)

const (
	minImagePerListing = 1
	maxImageBytes      = 5 * 1024 * 1024 // 5mb
	maxImagePerListing = 10
	uploadPrefix       = "uploads"
	listingPrefix      = "listings"
	presignTTL         = 5 * time.Minute
	imageExt           = "jpg"
)

var AllowedContentTypes = map[string]string{
	"image/jpeg": "jpg",
	"image/png":  "png",
	"image/webp": "webp",
}

func mintUploadKey(userID uuid.UUID, ext string) string {
	return fmt.Sprintf("%s/%s/%s.%s", uploadPrefix, userID, uuid.New(), ext)
}
