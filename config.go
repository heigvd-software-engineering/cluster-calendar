package main

import (
	"errors"
	"os"
	"strings"
)

type Config struct {
	Servers []string
	Users   []string
	Images  []string
}

// readConfig reads the settings from the environment.
func readConfig() (Config, error) {
	config := Config{
		Servers: readList("SERVERS"),
		Users:   readList("USERS"),
		Images:  readList("IMAGES"),
	}
	if config.Servers == nil || config.Users == nil || config.Images == nil {
		return Config{}, errors.New("set SERVERS, USERS and IMAGES")
	}
	return config, nil
}

// readList reads a comma-separated variable, nil if it is empty.
func readList(name string) []string {
	var items []string
	for item := range strings.SplitSeq(os.Getenv(name), ",") {
		if item = strings.TrimSpace(item); item != "" {
			items = append(items, item)
		}
	}
	return items
}
