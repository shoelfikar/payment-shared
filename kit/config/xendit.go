// Package config reads settings that every service must validate the same way.
package config

import (
	"errors"
	"fmt"
	"log"
	"os"
	"strings"
)

const (
	xenditKeyEnv     = "XENDIT_SECRET_KEY"
	xenditTestPrefix = "xnd_development_"
)

// XenditSecretKey returns the key only if it is a test mode key. It accepts a
// known test prefix instead of rejecting known live ones, so a new live format
// is refused too. Errors never contain the key.
func XenditSecretKey() (string, error) {
	key := os.Getenv(xenditKeyEnv)
	if key == "" {
		return "", errors.New(xenditKeyEnv + " is empty")
	}
	if !strings.HasPrefix(key, xenditTestPrefix) || key == xenditTestPrefix {
		return "", fmt.Errorf("%s is not a test mode key, want prefix %s", xenditKeyEnv, xenditTestPrefix)
	}
	return key, nil
}

// MustXenditSecretKey stops the process if the key is not a test mode key.
func MustXenditSecretKey() string {
	key, err := XenditSecretKey()
	if err != nil {
		log.Fatal(err)
	}
	return key
}
