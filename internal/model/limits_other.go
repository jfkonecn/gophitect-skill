//go:build !linux

package model

import "fmt"

func limitWorker() error {
	return fmt.Errorf("bounded Lua workers currently require Linux; execution disabled on this platform")
}
