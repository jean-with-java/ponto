package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
)

//go:embed locales/pt-BR.json
var localeData []byte

var messages = loadMessages(localeData)

func loadMessages(data []byte) map[string]string {
	var m map[string]string
	if err := json.Unmarshal(data, &m); err != nil {
		panic("invalid locale file: " + err.Error()) // embedded at build time, covered by tests
	}
	return m
}

// tr returns the interface text for key, formatted with args.
// An unknown key is returned as is.
func tr(key string, args ...any) string {
	msg, ok := messages[key]
	if !ok {
		return key
	}
	if len(args) == 0 {
		return msg
	}
	return fmt.Sprintf(msg, args...)
}
