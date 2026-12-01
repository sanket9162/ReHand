package handler

import (
	"errors"
	"fmt"
	"strings"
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

var AllowedExtensions = map[string]bool{
	"jpg":  true,
	"png":  true,
	"webp": true,
}

func mintUploadKey(userID uuid.UUID, ext string) string {
	return fmt.Sprintf("%s/%s/%s.%s", uploadPrefix, userID, uuid.New(), ext)
}

func mintFinalObjectKey(listingID uuid.UUID, uploadID uuid.UUID, ext string) string {
	return fmt.Sprintf("%s/%s/%s.%s", listingPrefix, listingID, uploadID, ext)
}

func parseUploadKeys(key string, userID uuid.UUID) (uuid.UUID, string, error) {
	rest, ok := strings.CutPrefix(key, fmt.Sprintf("%s/%s/", uploadPrefix, userID))
	if !ok {
		return uuid.Nil, "", errors.New("object_key does not belong to this user")
	}

	if strings.Contains(rest, "/") {
		return uuid.Nil, "", errors.New("invalid object_key")
	}

	base, ext, ok := strings.Cut(rest, ".")
	if !ok {
		return uuid.Nil, "", errors.New("invalid object_key")
	}

	id, err := uuid.Parse(base)
	if err != nil {
		return uuid.Nil, "", errors.New("invalid object_key")
	}

	if !AllowedExtensions[ext] {
		return uuid.Nil, "", errors.New("invalid image extension")
	}

	return id, ext, nil
}
