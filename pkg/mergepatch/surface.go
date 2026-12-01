// SPDX-FileCopyrightText: 2026 Damián Búho <damian.buho@proton.me>
//
// SPDX-License-Identifier: MIT

// Package mergepatch is the public façade over internal/mergepatch, the RFC 7386 merge of one document value over another.
package mergepatch

import internal "kiota.ch/projectfile/core/v2/internal/mergepatch"

// Apply merges patch over target per RFC 7386 without mutating either.
var Apply = internal.Apply
