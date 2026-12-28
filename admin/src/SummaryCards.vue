<script setup>
defineProps({items:{type:Array,required:true}})
const colors=['green','blue','amber','red']
</script>
<template>
 <div class="counts card">
  <div class="count" v-for="([name,value,icon],i) in items" :key="name">
   <span class="chip" :class="colors[i]"><Icon :name="icon" :size="22"/></span>
   <div>{{name}}<b>{{value.toLocaleString('zh-CN')}}</b></div>
  </div>
 </div>
</template>
<style scoped>
.count b{overflow-wrap:anywhere}
@media(max-width:1130px){.counts .count{padding:0 6%;gap:9px}.count .chip{width:35px;height:35px}}
@media(max-width:900px){.counts{grid-template-columns:1fr 1fr;row-gap:20px}.count:nth-child(2){border-right:none}}
</style>
