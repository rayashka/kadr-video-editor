const $ = id => document.getElementById(id);
let assets = [], selectedRatio = '16:9', taskController = null;
const fileInput = $('fileInput'), dropzone = $('dropzone');

async function checkServer() {
  try { const r = await fetch('/api/health'); const d = await r.json(); $('serverStatus').textContent = d.ffmpeg ? 'Сервер готов · FFmpeg подключён' : 'Сервер работает · FFmpeg не найден'; $('serverStatus').previousElementSibling.classList.toggle('online', d.ffmpeg); }
  catch { $('serverStatus').textContent = 'Сервер недоступен'; }
}
checkServer();
function humanSize(n) { return n < 1048576 ? Math.max(1, Math.round(n / 1024)) + ' КБ' : (n / 1048576).toFixed(1) + ' МБ'; }
function icon(kind) { return kind === 'video' ? '▶' : kind === 'audio' ? '♫' : '▧'; }
function escapeHtml(s) { return String(s).replace(/[&<>"']/g, c => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c])); }
function message(id, text, type='info') { const el=$(id); el.textContent=text; el.className='message '+type; }

fileInput.addEventListener('change', e => uploadFiles([...e.target.files]));
document.querySelector('.template-grid').addEventListener('click', async e => {
  const control=e.target.closest('button[data-template],.template-add-audio'); if(!control||control.disabled)return;
  const card=control.matches('button[data-template]')?control:control.closest('[data-template]');
  control.disabled=true; control.classList.add('loading');
  try { const response=await fetch('/templates/'+card.dataset.template); if(!response.ok)throw new Error('\u041d\u0435 \u0443\u0434\u0430\u043b\u043e\u0441\u044c \u0437\u0430\u0433\u0440\u0443\u0437\u0438\u0442\u044c \u0448\u0430\u0431\u043b\u043e\u043d'); const blob=await response.blob(); const file=new File([blob],decodeURIComponent(card.dataset.template),{type:blob.type}); await uploadFiles([file]); const added=assets[assets.length-1]; if(added?.kind==='image'){ $('sourceSelect').value=added.id; $('sourceSelect').dispatchEvent(new Event('change')); } if(added?.kind==='audio'){ $('audioMode').value='replace'; $('audioMode').dispatchEvent(new Event('change')); $('audioSelect').value=added.id; } }
  catch(err){message('message',err.message,'error');}
  finally{control.disabled=false;control.classList.remove('loading');}
});
['dragenter','dragover'].forEach(ev => dropzone.addEventListener(ev,e=>{e.preventDefault();dropzone.classList.add('drag');}));
['dragleave','drop'].forEach(ev => dropzone.addEventListener(ev,e=>{e.preventDefault();dropzone.classList.remove('drag');}));
dropzone.addEventListener('drop',e=>uploadFiles([...e.dataTransfer.files]));
async function uploadFiles(files) {
  for (const file of files) {
    const fd=new FormData(); fd.append('file',file);
    try { const r=await fetch('/api/upload',{method:'POST',body:fd}); if(!r.ok) throw new Error(await r.text()); assets.push({...await r.json(),size:file.size}); }
    catch(err){ message('message',err.message,'error'); }
  }
  renderAssets(); fileInput.value='';
}
function renderAssets() {
  $('fileCount').textContent=`${assets.length} файлов`;
  $('assetList').innerHTML=assets.length?assets.map(a=>`<div class="asset"><div class="asset-icon">${icon(a.kind)}</div><div class="asset-info"><strong title="${escapeHtml(a.name)}">${escapeHtml(a.name)}</strong><small>${a.kind==='video'?'Видео':a.kind==='audio'?'Аудио':'Изображение'} · ${humanSize(a.size)}</small></div><button title="Удалить из списка" data-remove="${a.id}">×</button></div>`).join(''):'<div class="empty-assets">Здесь появятся загруженные файлы</div>';
  const old=$('sourceSelect').value;
  $('sourceSelect').innerHTML='<option value="">Выбери исходный файл</option>'+assets.map(a=>`<option value="${a.id}">${escapeHtml(a.name)}</option>`).join('');
  if(assets.some(a=>a.id===old)) $('sourceSelect').value=old; else if(assets.length) $('sourceSelect').value=(assets.find(a=>a.kind!=='audio')||assets[0]).id;
  updateAudioOptions(); updatePreview();
}
function updateAudioOptions() {
  const old=$('audioSelect').value, audios=assets.filter(a=>a.kind==='audio');
  $('audioSelect').innerHTML='<option value="">Выбери аудиофайл</option>'+audios.map(a=>`<option value="${a.id}">${escapeHtml(a.name)}</option>`).join('');
  if(audios.some(a=>a.id===old)) $('audioSelect').value=old;
}
function updateFormatOptions(a) {
  const select=$('format'), current=select.value;
  const opts=a&&a.kind==='audio'?[['mp3','MP3 · Аудио'],['wav','WAV · Без сжатия'],['m4a','M4A · AAC']]:[['mp4','MP4 · Универсальный'],['webm','WebM · Для веба'],['mov','MOV · Для монтажа']];
  select.innerHTML=opts.map(([v,l])=>`<option value="${v}">${l}</option>`).join(''); if(opts.some(([v])=>v===current)) select.value=current;
}
function updatePreview() {
  const a=assets.find(x=>x.id===$('sourceSelect').value), box=$('preview'); updateFormatOptions(a);
  // Images have no original soundtrack. If a track is already available,
  // default to it so adding audio before a photo cannot silently export mute.
  const originalSoundOption=$('audioMode').querySelector('option[value="original"]');
  if(originalSoundOption)originalSoundOption.disabled=a?.kind==='image';
  if(a?.kind==='image'&&$('audioMode').value==='original'){
    const firstAudio=assets.find(x=>x.kind==='audio');
    if(firstAudio){$('audioMode').value='replace';$('audioSelect').value=firstAudio.id;}
    else $('audioMode').value='mute';
  }
  $('audioMode').disabled=!a||a.kind==='audio'; $('audioChoice').classList.toggle('hidden',!a||a.kind==='audio'||$('audioMode').value!=='replace'); $('audioSelect').required=!!a&&a.kind!=='audio'&&$('audioMode').value==='replace'; $('audioMode').closest('.field-block').classList.toggle('hidden',!a||a.kind==='audio');
  document.querySelectorAll('.ratio').forEach(b=>b.disabled=!!a&&a.kind==='audio'); $('format').closest('.field-block').classList.toggle('hidden',!a);
  $('startTime').disabled=!a; $('endTime').disabled=!a; $('customSize').classList.toggle('hidden',!a||a.kind==='audio'||selectedRatio!=='custom');
  if(!a){box.innerHTML='<div class="preview-placeholder"><div class="preview-play">▶</div><span>Выбери видео или изображение</span></div>';$('previewName').textContent='Нет выбранного файла';$('previewType').textContent='—';return;}
  $('previewName').textContent=a.name; $('previewType').textContent=a.kind.toUpperCase();
  if(a.kind==='video') box.innerHTML=`<video controls src="${a.url}"></video>`;
  else if(a.kind==='image') box.innerHTML=`<img src="${a.url}" alt="Предпросмотр">`;
  else box.innerHTML=`<audio controls src="${a.url}"></audio>`;
  $('format').closest('.field-block').querySelector('.field-label').textContent=a.kind==='audio'?'Формат аудио':'Формат экспорта';
}
$('sourceSelect').addEventListener('change',updatePreview);
$('assetList').addEventListener('click',e=>{const id=e.target.dataset.remove;if(!id)return;assets=assets.filter(a=>a.id!==id);renderAssets();});
$('audioMode').addEventListener('change',()=>{const a=assets.find(x=>x.id===$('sourceSelect').value);$('audioChoice').classList.toggle('hidden',!a||a.kind==='audio'||$('audioMode').value!=='replace');$('audioSelect').required=!!a&&a.kind!=='audio'&&$('audioMode').value==='replace';});
document.querySelectorAll('.ratio').forEach(btn=>btn.addEventListener('click',()=>{document.querySelectorAll('.ratio').forEach(b=>b.classList.remove('active'));btn.classList.add('active');selectedRatio=btn.dataset.ratio;$('customSize').classList.toggle('hidden',selectedRatio!=='custom');}));
function showResultPreview(source, file, hasAudio) {
  const box=$('resultPreview'); box.replaceChildren();
  const media=document.createElement(source.kind==='audio'?'audio':'video');
  media.controls=true; media.preload='auto'; media.src=file;
  if(source.kind==='audio') { box.append(media); return; }
  media.playsInline=true; media.defaultMuted=false; media.muted=false;
  try { media.volume=1; } catch {}
  const controls=document.createElement('label'); controls.className='preview-audio-controls';
  const caption=document.createElement('span'); caption.textContent='\u0413\u0440\u043e\u043c\u043a\u043e\u0441\u0442\u044c';
  const slider=document.createElement('input'); slider.type='range'; slider.min='0'; slider.max='1'; slider.step='0.05'; slider.value='1'; slider.setAttribute('aria-label','\u0413\u0440\u043e\u043c\u043a\u043e\u0441\u0442\u044c \u043f\u0440\u0435\u0434\u043f\u0440\u043e\u0441\u043c\u043e\u0442\u0440\u0430');
  const value=document.createElement('span'); value.textContent='100%';
  slider.addEventListener('input',()=>{media.muted=false;media.volume=Number(slider.value);value.textContent=Math.round(media.volume*100)+'%';});
  media.addEventListener('volumechange',()=>{slider.value=media.muted?'0':String(media.volume);value.textContent=Math.round(Number(slider.value)*100)+'%';});
  controls.append(caption,slider,value); box.append(media,controls);
  if(hasAudio){
    const trackPreview=document.createElement('div'); trackPreview.className='preview-track-audio';
    const trackLabel=document.createElement('span'); trackLabel.textContent='\u041f\u0440\u043e\u0441\u043b\u0443\u0448\u0430\u0442\u044c \u0437\u0432\u0443\u043a\u043e\u0432\u0443\u044e \u0434\u043e\u0440\u043e\u0436\u043a\u0443';
    const track=document.createElement('audio'); track.controls=true; track.preload='metadata'; track.src=file;
    try { track.volume=1; track.muted=false; } catch {}
    trackPreview.append(trackLabel,track); box.append(trackPreview);
  }
}
$('renderBtn').addEventListener('click',processMedia);
async function processMedia() {
  const inputId=$('sourceSelect').value; if(!inputId){message('message','Сначала загрузи и выбери видео или изображение.','error');return;}
  const source=assets.find(a=>a.id===inputId), mode=source.kind==='audio'?'original':$('audioMode').value, audioId=mode==='replace' ? $('audioSelect').value : '';
  if(source.kind==='image'&&mode==='original'){message('message','\u0423 \u0438\u0437\u043e\u0431\u0440\u0430\u0436\u0435\u043d\u0438\u044f \u043d\u0435\u0442 \u0438\u0441\u0445\u043e\u0434\u043d\u043e\u0433\u043e \u0437\u0432\u0443\u043a\u0430. \u0412\u044b\u0431\u0435\u0440\u0438 \u043c\u0443\u0437\u044b\u043a\u0443 \u0438\u043b\u0438 \u0440\u0435\u0436\u0438\u043c \u0431\u0435\u0437 \u0437\u0432\u0443\u043a\u0430.','error');return;}
  if(mode==='replace'&&!audioId){message('message','\u0412\u044b\u0431\u0435\u0440\u0438 \u0430\u0443\u0434\u0438\u043e\u0444\u0430\u0439\u043b \u0432 \u043c\u0435\u0434\u0438\u0430\u0442\u0435\u043a\u0435.','error');return;}
  const start=Number($('startTime').value), end=$('endTime').value===''?0:Number($('endTime').value);
  if(!Number.isInteger(start)||start<0||!Number.isInteger(end)||end<0){message('message','Время указывается целыми секундами: 0, 1, 2, 3…','error');return;}
  if(end>0&&end<=start){message('message','Конец должен быть больше начала.','error');return;}
  const payload={inputId,audioId,start,end,format:$('format').value,ratio:source.kind==='audio'?'original':selectedRatio,width:Number($('width').value),height:Number($('height').value),mute:mode==='mute'};
  const btn=$('renderBtn');btn.disabled=true;btn.textContent='Обработка…';$('resultPanel').classList.add('hidden');message('message','FFmpeg выполняет обработку. Не закрывай эту страницу.');
  try { const r=await fetch('/api/process',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(payload)});if(!r.ok)throw new Error(await r.text());const d=await r.json();$('downloadLink').href=d.file;$('downloadLink').download=d.name;$('resultName').textContent=`${d.name} · попыток: ${d.attempts}`;showResultPreview(source,d.file,mode!=='mute');$('resultPanel').classList.remove('hidden');$('resultPanel').scrollIntoView({behavior:'smooth',block:'center'});message('message','Обработка завершена. Готовый файл можно скачать.','success'); }
  catch(err){message('message',err.message||'Ошибка обработки','error');}
  finally{btn.disabled=false;btn.innerHTML='<span>✦</span> Обработать файл <b>→</b>';}
}

document.querySelectorAll('.mode-tab').forEach(btn=>btn.addEventListener('click',()=>{document.querySelectorAll('.mode-tab').forEach(b=>b.classList.toggle('active',b===btn));$('editorView').classList.toggle('hidden',btn.dataset.view!=='editorView');$('tasksView').classList.toggle('hidden',btn.dataset.view!=='tasksView');}));
$('runTasksBtn').addEventListener('click',runTaskDemo);
$('cancelTasksBtn').addEventListener('click',()=>{if(taskController)taskController.abort();});
async function runTaskDemo(){
  const maxParallel=Number($('maxParallel').value),maxRetries=Number($('maxRetries').value);
  if(!Number.isInteger(maxParallel)||maxParallel<1||maxParallel>16||!Number.isInteger(maxRetries)||maxRetries<0||maxRetries>5){message('taskMessage','N должно быть от 1 до 16, K — от 0 до 5.','error');return;}
  const tasks=[{id:'prepare-video',dependsOn:[],durationMs:1600,failTimes:0},{id:'prepare-audio',dependsOn:[],durationMs:1300,failTimes:1},{id:'inspect-assets',dependsOn:[],durationMs:900,failTimes:0},{id:'build-report',dependsOn:['prepare-video','prepare-audio','inspect-assets'],durationMs:500,failTimes:0}];
  $('taskResults').innerHTML='';$('runTasksBtn').disabled=true;$('cancelTasksBtn').disabled=false;taskController=new AbortController();message('taskMessage','Задачи выполняются на Backend Go…');
  try{const r=await fetch('/api/tasks/run',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({maxParallel,maxRetries,tasks}),signal:taskController.signal});if(!r.ok)throw new Error(await r.text());const d=await r.json();const labels={'prepare-video':'Подготовить видео','prepare-audio':'Подготовить аудио','inspect-assets':'Проверить файлы','build-report':'Собрать отчёт'};const status={success:'Успешно',failed:'Ошибка',skipped:'Пропущено',cancelled:'Отменено'};$('taskResults').innerHTML=d.results.map(x=>`<div class="task-result"><div><b>${labels[x.id]||escapeHtml(x.id)}</b><small>${x.attempts} попыток${x.error?' · '+escapeHtml(x.error):''}</small></div><span class="task-status ${x.status}">${status[x.status]||x.status}</span></div>`).join('');message('taskMessage',`Выполнение завершено за ${d.elapsedMs} мс. Лимит параллельности: ${d.maxParallel}.`,'success');}
  catch(err){message('taskMessage',err.name==='AbortError'?'Запрос отменён пользователем.':err.message,'error');}
  finally{$('runTasksBtn').disabled=false;$('cancelTasksBtn').disabled=true;taskController=null;}
}
