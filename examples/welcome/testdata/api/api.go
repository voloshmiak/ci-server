package api

import "example/core"

func Message() string {
	return core.Greeting("api")
}
