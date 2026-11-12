// SPDX-License-Identifier: MIT
// Copyright (c) 2026 regnoz202

// Package engine is the core download engine (multi-connection HTTP Range).
//
// It is pure Go and MUST NOT import github.com/wailsapp/... or anything from
// internal/app, so it can be driven from the CLI, the GUI, or any other host.
// Progress is reported to callers via channels/callbacks defined here.
package engine
