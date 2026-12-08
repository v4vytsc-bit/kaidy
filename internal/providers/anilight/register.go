package anilight

import "github.com/v4vytsc-bit/kaidy/internal/providers"

func init() {
	providers.Register(providers.Meta{
		Name:     "anilight",
		Aliases:  []string{"ani.light", "ani-light"},
		Referrer: "https://anilight.live/",
	}, func() providers.Provider {
		return &Provider{}
	})
}
