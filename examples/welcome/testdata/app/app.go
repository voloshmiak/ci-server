package app

import (
	"example/api"
	"example/core"
	"example/web"
)

func Banner() string {
	return api.Message() + " " + web.Message() + " " + core.Greeting("app")
}
