// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2024-2026 Neo Mambi, LLC

// Package assets embeds the project's static resources in the binary, so it
// is self-contained and needs no files at runtime.
package assets

import _ "embed"

//go:embed logo.png
var Logo []byte

//go:embed logo_white.png
var LogoWhite []byte
