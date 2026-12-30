// Copyright (c) 2027 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// The same cases as TestTheBrowserFormatsLikeGo in package web.

import { expect, test } from 'vitest'
import cases from '../testdata/format.json'
import { format } from './format'

test.each(cases)('$text', ({ text, args, want }) => {
  expect(format(text, args)).toBe(want)
})
