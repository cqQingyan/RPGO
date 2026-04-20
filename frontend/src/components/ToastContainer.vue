<script setup lang="ts">
import { toasts } from '@/lib/toast'
</script>

<template>
  <div class="toast-wrap" role="status" aria-live="polite" aria-atomic="true" aria-relevant="additions text">
    <div
      v-for="t in toasts"
      :key="t.id"
      class="toast"
      :class="t.type"
    >{{ t.message }}</div>
  </div>
</template>
