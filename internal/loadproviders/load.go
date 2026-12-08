// Package loadproviders registers built-in streaming providers via init side effects.
package loadproviders

import (
	_ "github.com/v4vytsc-bit/kaidy/internal/providers/allanime"
	_ "github.com/v4vytsc-bit/kaidy/internal/providers/anikoto"
	_ "github.com/v4vytsc-bit/kaidy/internal/providers/anilight"
	_ "github.com/v4vytsc-bit/kaidy/internal/providers/animepahe"
	_ "github.com/v4vytsc-bit/kaidy/internal/providers/animex"
	_ "github.com/v4vytsc-bit/kaidy/internal/providers/anineko"
	_ "github.com/v4vytsc-bit/kaidy/internal/providers/anipm"
	_ "github.com/v4vytsc-bit/kaidy/internal/providers/anipub"
	_ "github.com/v4vytsc-bit/kaidy/internal/providers/aniwaves"
	_ "github.com/v4vytsc-bit/kaidy/internal/providers/senshi"
)
