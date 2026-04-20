<script setup lang="ts">
defineProps({
  message: { type: String, required: true },
  visible: { type: Boolean, required: true },
})
const emit = defineEmits(['confirm', 'cancel'])
</script>

<template>
  <Teleport to="body">
    <div v-if="visible" class="modal-overlay" @click.self="emit('cancel')">
      <div class="modal-box stack" role="dialog" aria-modal="true" aria-labelledby="confirm-modal-title">
        <div class="eyebrow">SYSTEM CONFIRMATION</div>
        <h3 id="confirm-modal-title">{{ message }}</h3>
        <p class="small muted">请确认后继续，此操作无法撤销。</p>
        <div class="row">
          <button class="danger" type="button" @click="emit('confirm')">确认</button>
          <button class="ghost" type="button" @click="emit('cancel')">取消</button>
        </div>
      </div>
    </div>
  </Teleport>
</template>
