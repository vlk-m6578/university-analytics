// Use a fresh, disposable docker-compose.yml project. This writes one survey.
const assert = require('node:assert/strict');
const url = 'http://127.0.0.1:' + process.env.WEB_PORT + '/api/';
const secret = process.env.WEBHOOK_SECRET;
async function api(path, code, payload, key) {
  const res = await fetch(url + path, payload && {
    method:'POST', headers:{'Content-Type':'application/json','X-Webhook-Secret':key || ''},
    body:JSON.stringify(payload)
  });
  assert.equal(res.status, code, path);
  return res.json();
}
async function run(){
  assert(secret && process.env.WEB_PORT);
  const config=await api('config',200);
  assert(!config.demo && !config.synthetic_rt);
  const restart=process.argv.includes('--after-restart');
  assert.equal((await api('stats',200)).summary.count,restart ? 1 : 0);
  await api('responses',403);
  const pred=(await api('prediction/pass-score',200)).predictions;
  assert.equal(pred.length,55);
  assert(pred.every(p=>!p.used_rt));
  // Capture Apps Script output with a local stand-in, then deliver that exact
  // payload to the disposable API. No external requests or trigger installation.
  let body;
  const settings = {API_ORIGIN:'https://test.invalid', WEBHOOK_SECRET:secret};
  const context = {
    PropertiesService:{getScriptProperties:()=>({getProperty:key=>settings[key]})},
    UrlFetchApp:{fetch:(endpoint,request)=>{
      assert.equal(endpoint,settings.API_ORIGIN+'/api/form-webhook');
      assert(request.headers['X-Webhook-Secret'] === secret);
      assert.equal(request.followRedirects,false);
      body=JSON.parse(request.payload);
      return {getResponseCode:()=>200,getContentText:()=>'{"response_token":"example"}'};
    }}
  };
  const script=require('node:fs').readFileSync(__dirname+'/../scripts/submit-form.gs','utf8');
  require('node:vm').runInNewContext(script,context);
  const fields={
    'Введите сумму баллов ЦТ и ЦЭ (0-300):':'294',
    'Введите средний балл аттестата:':'9,5',
    'В каком городе Вы живёте?':'Минск',
    'Какое IT-направление вас интересует?':'Backend',
    'Какой формат обучения Вам подходит?':'Очный (дневной)',
    'Адрес электронной почты':'omit@example.invalid'
  };
  const response={
    getTimestamp:()=>new Date('2026-04-15T10:00:00+03:00'),
    getId:()=>'smoke-1',
    getItemResponses:()=>Object.entries(fields).map(([title,value])=>({
      getItem:()=>({getTitle:()=>title}),getResponse:()=>value
    }))
  };
  assert.equal(context.onUniversityFormSubmit({response}),'example');
  assert.equal(Object.keys(body.answers).length,5);
  assert(!JSON.stringify(body).includes('omit@example.invalid'));
  await api('form-webhook',401,body);
  const first=await api('form-webhook',200,body,secret);
  assert.deepEqual(await api('form-webhook',200,body,secret),first);
  body.answers['Введите сумму баллов ЦТ и ЦЭ (0-300):']='210';
  await api('form-webhook',409,body,secret);
  await api('recommend',401,{response_token:first.response_token+'x'});
  const rec=await api('recommend',200,{response_token:first.response_token});
  assert.equal(rec.total_score,389);
  assert(rec.recommendations.length>0);
  assert.equal((await api('stats',200)).summary.count,1);
  assert.equal((await api('prediction/cohort',200)).total,1);
  await api('responses',403);
  console.log('Persistent stack verified. One event, retry, conflict, private recommendations and aggregates.');
}
run().catch(e=>{ console.error(e);process.exitCode=1; });
