<script setup>
import {onMounted,onBeforeUnmount,ref} from 'vue'
const props=defineProps({title:String,busy:Boolean})
const emit=defineEmits(['close'])
const dialog=ref(null)
onMounted(()=>dialog.value.showModal())
onBeforeUnmount(()=>dialog.value.close())
</script>
<template>
 <dialog class="drawer" ref="dialog" :aria-label="title" @cancel.prevent="!busy&&emit('close')">
  <div class="row panelhead"><h2>{{title}}</h2><button class="bare" type="button" aria-label="关闭" :disabled="busy" @click="emit('close')"><Icon name="x" :size="22"/></button></div>
  <div class="panelbody"><slot/></div>
  <div v-if="$slots.footer" class="panelbuttons"><slot name="footer"/></div>
 </dialog>
</template>
<style scoped>
.drawer{position:fixed;inset:0 0 0 auto;margin:0;border:0;padding:0;width:min(540px,95vw);height:100dvh;max-height:100dvh;color:var(--text);box-shadow:-6px 0 28px #1f41261f}
.drawer[open]{display:flex;flex-direction:column}
.drawer::backdrop{background:#10292049}
</style>
