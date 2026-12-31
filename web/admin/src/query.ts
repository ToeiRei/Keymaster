// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// What a page looks for is in its address, for links and going back.

import { ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'

export function useQuery() {
  const route = useRoute()
  const router = useRouter()
  const path = route.path
  const from = () => (typeof route.query.q === 'string' ? route.query.q : '')
  const query = ref(from())
  watch(query, (q) => {
    if (route.path === path && q !== from()) void router.replace({ query: { ...route.query, q: q || undefined } })
  })
  watch(from, (q) => {
    if (route.path === path) query.value = q
  })
  return query
}
