<!--
  Copyright (c) 2026 Keymaster Team
  Keymaster - SSH key management system
  This source code is licensed under the MIT license found in the LICENSE file.
-->
<script setup lang="ts">
// Why something did not work; nothing if it did.
defineProps<{ text: string }>()
</script>

<template>
  <p v-if="text" class="error" role="alert">{{ text }}</p>
</template>
