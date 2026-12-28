<script setup>
import {computed,nextTick,onMounted,onBeforeUnmount,ref} from 'vue'
import {post} from './roster.js'
import leaf from './assets/leaf.jpg'
import book from './assets/book.jpg'
import lake from './assets/lake.jpg'
import hall from './assets/hall.jpg'
import sun from './assets/sun.jpg'
import square from './assets/square.jpg'

const props=defineProps({session:{type:Object,required:true},busy:Boolean})
const emit=defineEmits(['saved','change-password','expired','logout'])
const pictures={leaf,book,sun,lake,hall,square}
const labels={leaf:'树叶',book:'书本',lake:'湖畔',hall:'教学楼',sun:'阳光',square:'广场'}
const photo=value=>value?.startsWith('data:image/jpeg;base64,')?value:pictures[value]||leaf
const profile=computed(()=>props.session.adminProfile||{nickname:props.session.loginName,avatar:'leaf'})
const container=ref(),trigger=ref(),dialog=ref(),picker=ref()
const expanded=ref(false),editing=ref(''),draft=ref(''),error=ref(''),saving=ref(false),reading=ref(false)
const locked=computed(()=>saving.value||reading.value)
const length=computed(()=>Array.from(draft.value.trim()).length)
const valid=computed(()=>!locked.value && props.session.adminProfile && draft.value.trim()!==profile.value[editing.value] &&
 (editing.value==='avatar'||(length.value>0 && length.value<=24)))

function dismiss(){
 expanded.value=false
 trigger.value?.focus()
}
function outside(event){
 if(!container.value?.contains(event.target))expanded.value=false
}
onMounted(()=>document.addEventListener('pointerdown',outside))
onBeforeUnmount(()=>document.removeEventListener('pointerdown',outside))
async function edit(field){
 dismiss()
 editing.value=field
 draft.value=profile.value[field]
 error.value=''
 await nextTick()
 dialog.value.showModal()
}
function close(){
 dialog.value?.close()
 editing.value=draft.value=error.value=''
}
async function upload(event){
 const file=event.target.files[0]
 event.target.value=''
 if(!file||locked.value)return
 draft.value=profile.value.avatar
 if(!['image/jpeg','image/png','image/webp'].includes(file.type)||file.size>5*1024*1024){
  error.value='请选择不超过 5 MB 的 JPG、PNG 或 WebP 图片'
  return
 }
 reading.value=true
 error.value=''
 let bitmap
 try{
  bitmap=await createImageBitmap(file)
  const side=Math.min(bitmap.width,bitmap.height)
  const canvas=document.createElement('canvas')
  canvas.width=canvas.height=192
  const ctx=canvas.getContext('2d')
  ctx.fillStyle='#fff'
  ctx.fillRect(0,0,192,192)
  ctx.drawImage(bitmap,(bitmap.width-side)/2,(bitmap.height-side)/2,side,side,0,0,192,192)
  draft.value=canvas.toDataURL('image/jpeg',0.85)
 }catch{
  error.value='无法读取图片，请选择其他图片'
 }finally{
  bitmap?.close()
  reading.value=false
 }
}
async function save(){
 if(!valid.value)return
 saving.value=true
 error.value=''
 try{
  const result=await post('admin/profile',{[editing.value]:draft.value.trim()},props.session.token)
  emit('saved',result)
  close()
 }catch(e){
  if(e.status===401||e.code==='password_change_required')emit('expired')
  else error.value=e.status===400?'请检查昵称或头像格式':e.status===403?'当前账号无法修改资料':e.message
 }finally{saving.value=false}
}
</script>

<template>
 <div class="admin-menu" ref="container" @keydown.esc="dismiss" @focusout="e=>{if(e.relatedTarget&&!container.contains(e.relatedTarget))expanded=false}">
  <button class="identity" ref="trigger" :disabled="busy" aria-label="管理员菜单" aria-describedby="admin-info" :aria-expanded="expanded" :aria-controls="expanded?'admin-actions':undefined" @click="expanded=!expanded">
   <img :src="photo(profile.avatar)" alt="">
   <span id="admin-info" class="caption"><strong :title="profile.nickname">{{profile.nickname}}</strong><small>{{session.schoolAdmin?'校级管理员':'普通管理员'}}</small></span>
   <Icon name="down" :size="15"/>
  </button>
  <div v-if="expanded" class="profile-dropdown" id="admin-actions">
   <button @click="dismiss();emit('change-password')"><Icon name="lock"/>修改密码</button>
   <button @click="edit('avatar')"><Icon name="banner"/>修改头像</button>
   <button @click="edit('nickname')"><Icon name="edit"/>修改昵称</button>
   <hr>
   <button class="logout" @click="dismiss();emit('logout')"><Icon name="logout"/>退出登录</button>
  </div>
 </div>
 <dialog v-if="editing" ref="dialog" aria-labelledby="profile-title" @cancel.prevent="!locked&&close()">
  <form @submit.prevent="save">
   <div class="row">
    <h2 id="profile-title">{{editing==='avatar'?'修改头像':'修改昵称'}}</h2>
    <button type="button" class="bare" :disabled="locked" aria-label="关闭" @click="close"><Icon name="x" :size="21"/></button>
   </div>
   <template v-if="editing==='nickname'">
    <label class="field">昵称<input v-model="draft" autofocus required autocomplete="off" placeholder="请输入管理员昵称" :disabled="locked" @input="error=''"></label>
    <div class="row tip"><span>修改昵称不会改变登录账号</span><span :class="{over:length>24}">{{length}} / 24</span></div>
   </template>
   <template v-else>
    <div class="choice">
     <img :src="photo(draft)" alt="头像预览">
     <div>
      <input ref="picker" type="file" accept="image/jpeg,image/png,image/webp" hidden @change="upload">
      <button type="button" class="btn" :disabled="locked" @click="picker.click()"><Icon name="upload" :size="16"/>{{reading?'处理中…':'上传图片'}}</button>
      <p class="tip">JPG、PNG 或 WebP，最大 5 MB<br>自动居中裁剪为正方形</p>
     </div>
    </div>
    <h3>校园头像</h3>
    <div class="presets">
     <button v-for="(src,key) in pictures" :key="key" type="button" :title="labels[key]" :aria-pressed="draft===key" :disabled="locked" @click="draft=key;error=''">
      <img :src="src" :alt="labels[key]">
     </button>
    </div>
   </template>
   <p v-if="!session.adminProfile" role="alert">当前服务未提供管理员资料，请重启新版后端并重新登录</p>
   <p v-else-if="error" role="alert">{{error}}</p>
   <footer>
    <button type="button" class="btn" :disabled="locked" @click="close">取消</button>
    <button class="btn primary" :disabled="!valid">{{saving?'保存中…':editing==='avatar'?'保存头像':'保存昵称'}}</button>
   </footer>
  </form>
 </dialog>
</template>

<style scoped>
.admin-menu{position:relative}
.identity{display:flex;align-items:center;gap:10px;text-align:left;border-radius:10px;padding:6px 9px;margin-right:-9px}
.identity:hover,.identity[aria-expanded=true]{background:#eff7f3}
img{display:block;object-fit:cover;border-radius:50%;aspect-ratio:1}
.identity img{width:39px;box-shadow:0 0 0 1px #14291e12}
.caption{display:grid;gap:2px;line-height:1.4}
.caption strong{max-width:150px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;font-size:15px}
.caption small{color:var(--g);white-space:nowrap}
.identity svg{color:var(--muted);transition:transform .15s}
.identity[aria-expanded=true] svg{transform:rotate(180deg)}
.profile-dropdown{position:absolute;right:-8px;top:calc(100% + 8px);z-index:20;width:182px;padding:6px;background:white;border:1px solid var(--line);border-radius:12px;box-shadow:0 8px 26px #173e311c,0 2px 6px #173e3107}
.profile-dropdown button{display:flex;align-items:center;gap:12px;width:100%;padding:11px 14px;border-radius:7px}
.profile-dropdown button:hover,.profile-dropdown button:focus-visible{color:var(--g);background:var(--mint)}
.profile-dropdown hr{margin:5px 7px;border:0;border-top:1px solid var(--line)}
.profile-dropdown .logout{color:#af4030}
.profile-dropdown .logout:hover{background:#fdf2ef;color:#a73224}
dialog{border:0;border-radius:16px;color:var(--text);width:min(430px,94vw);padding:0;box-shadow:0 16px 70px #10332726}
dialog::backdrop{background:#10292049}
form{padding:24px}
form .row:first-child{margin-bottom:24px}
form h2{font-size:19px}
.field{margin:0 0 8px}
.tip{font-size:13px;color:var(--muted);line-height:1.6}
.over{color:#ae3525}
.choice{display:flex;align-items:center;gap:20px;margin-bottom:24px}
.choice img{width:min(104px,27vw);box-shadow:0 0 0 1px var(--line)}
.choice .tip{margin-top:7px}
form h3{font-size:14px;margin-bottom:10px}
.presets{display:grid;grid-template-columns:repeat(6,1fr);gap:8px}
.presets button{border-radius:50%;padding:2px;border:2px solid transparent}
.presets button[aria-pressed=true],.presets button:hover{border-color:var(--g)}
.presets img{width:100%;background:#e6f2e3}
.presets button:nth-child(n+4){background:#eff6ea;background-clip:content-box}
.presets button:nth-child(n+4) img{mix-blend-mode:multiply}
[role=alert]{margin-top:16px}
footer{display:flex;justify-content:flex-end;gap:10px;border-top:1px solid var(--line);padding-top:18px;margin-top:24px}
@media(max-width:720px){
 .identity{gap:6px}
 .caption strong{max-width:24vw}
 .identity img{width:34px}
 form{padding:18px}
 .presets{gap:3px}
}
</style>
