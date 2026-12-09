// Copyright (c) 2016-2026 AtomAI, All rights reserved.
//
// See the COPYRIGHT file in the top-level directory of this distribution and at
// https://github.com/go-vgo/robotgo/blob/master/LICENSE
//
// Licensed under the Apache License, Version 2.0 <LICENSE-APACHE or
// https://www.apache.org/licenses/LICENSE-2.0>
// This file may not be copied, modified, or distributed
// except according to those terms.

// Package egowebmail embeds the m3x8 webmail template, so robotgo-mcp webmail
// fills and submits it without reading the file at run time. webmail.mjs
// stays the only copy; the Node tests and mutate.mjs use it as before.
package egowebmail

import _ "embed"

// Template is webmail.mjs, byte for byte.
//
//go:embed webmail.mjs
var Template string
