const assert = require('node:assert/strict');
const { chromium } = require('playwright-core');
const root = 'http://127.0.0.1:' + (process.env.WEB_PORT || 8080);
async function request(path, status=200, data) {
  const response=await fetch(root+'/api/'+path,data && {
    method:'POST', headers:{'Content-Type':'application/json'},body:JSON.stringify(data)
  });
  assert.equal(response.status,status,path);
  return response.json();
}
async function verifyAPI(){
  const cfg = await request('config');
  assert(cfg.demo && cfg.synthetic_rt);
  const samples = await request('responses');
  assert.equal(samples.length,167);
  assert.equal(new Set(samples.map(s=>s._id)).size,167);
  assert(cfg.cities.includes('Барановичи') && cfg.cities.includes('Орша'));
  const {universities,specialties} = await request('catalog');
  assert.deepEqual(universities.map(u=>u.name).sort(),['БГУ','БГУИР','БНТУ']);
  assert(specialties.every(s=>s.study_format==='fulltime' && universities.some(u=>u.id===s.university_id)));
  for(const path of ['catalog','prediction/pass-score','prediction/cohort','prediction/backtest']){
    await request(path+'?university_id=4',400);
  }
  const bsu=await request('catalog?university_id=3');
  assert.equal(bsu.specialties.length,12);
  assert(bsu.specialties.every(s=>s.university==='БГУ'));
  assert.equal(specialties.length,58);
  const years=specialties.flatMap(s=>s.results);
  assert.equal(years.length,232);
  assert.equal(years.filter(r=>r.pass_score).length,176);
  assert.equal(years.filter(r=>r.partial_score && !r.pass_score).length,30);
  assert.equal(years.filter(r=>r.paid_score).length,127);
  assert.equal(years.filter(r=>r.paid_partial_score && !r.paid_score).length,20);
  assert(years.every(r=>r.pass_score || r.partial_score || r.note));
  assert(years.every(r=>r.paid_score || r.paid_partial_score || r.paid_note));
  const result=(id,year)=>specialties.find(s=>s.id===id).results.find(r=>r.year===year);
  assert.equal(result(158,2023).pass_score,275);
  assert.equal(result(127,2026).paid_score,null);
  assert.equal(result(127,2026).paid_partial_score,206);
  assert.equal(result(115,2025).pass_score,381);
  assert.equal(result(115,2025).paid_score,327);
  assert.equal(result(191,2025).paid_score,333);
  assert.equal(result(172,2024).pass_score,null);
  assert(years.every(r=>r.source_url.startsWith('http') && (!r.paid_score || r.paid_url.startsWith('http'))));
  assert.equal(specialties.filter(s=>s.rt1 && s.rt2 && s.synthetic_rt).length,55);
  await request('prediction/pass-score?year=2023',400);
  const next=await request('prediction/pass-score?year=2027');
  assert.equal(next.predictions.length,56);
  assert(next.predictions.every(p=>!p.used_rt));
  const test=await request('prediction/backtest');
  assert.equal(test.overall.model.n,120);
  assert.equal(test.overall.plain_mean.mae,16.2);
  const pred=await request('prediction/pass-score?year=2026&rt_weight=0');
  assert.equal(pred.predictions.find(p=>p.id===163).predicted,388);
  assert.equal(pred.predictions.length,55);
  assert(pred.predictions.every(p=>p.last_year<2026 && p.study_format==='fulltime'));
  assert.equal(pred.predictions.find(p=>p.id===115).years_used,2);
  const students=[{id:1,score:388,recs:[{specialty_id:163},{specialty_id:163}]},
    {id:2,score:150,recs:[{specialty_id:9000},{specialty_id:116,threshold:100}]}];
  const x = await request('prediction/enrollment',200,{year:2026,rt_weight:0,students});
  assert.equal(x.forecast.direct_passed,1);
  assert.equal(x.forecast.students,1);
  assert.equal(x.excluded,1);
  assert.deepEqual(x.skipped_specialty_ids,[116,9000]);
  await request('prediction/enrollment',400,{students:[{id:1,recs:[]}]});
  const cohort=await request('prediction/cohort');
  assert.equal(cohort.total,114);
  assert.equal(cohort.forecast.students+cohort.invalid+cohort.no_matches+cohort.missing_threshold,114);
  assert.deepEqual(cohort,await request('prediction/cohort'));
  await request('form-webhook',503,{});
  const invalid=await request('recommend',400,{avg_score:301});
  assert(invalid.error);
  console.log('API verified. Direct comparison',cohort.forecast.direct_passed,'of',cohort.forecast.students);
}
async function verifyUI(){
  const browser=await chromium.launch({executablePath:process.env.CHROMIUM_PATH || undefined});
  try {
    const page=await browser.newPage();
    const errors=[];
    page.on('pageerror',err=>errors.push(err.message));
    page.on('response',res=>{if(res.status()>=400)errors.push(res.status()+' '+res.url());});
    await page.goto(root);
    await page.waitForFunction(()=>document.querySelector('#totalRespondents')?.textContent==='167');
    await page.click('a[href="catalog.html"]');
    await page.waitForSelector('#matrix tr');
    assert.equal(await page.locator('#matrix tr').count(),58);
    assert.equal(await page.locator('#university option').count(),4);
    assert.equal(await page.locator('#format').count(),0);
    await page.fill('#search','115');
    await page.waitForSelector('#detail .tie-marker');
    assert.match(await page.innerText('#matrix'),/375\*/);
    await page.fill('#search','163');
    assert.equal(await page.locator('#matrix tr').count(),1);
    await page.click('#paid');
    assert.match(await page.innerText('#matrix'),/356/);
    await page.click('#detail summary');
    assert.match(await page.innerText('#detail'),/20 июля 2026/);
    await page.click('#detail a.btn');
    await page.waitForSelector('.outcomes');
    assert.equal(await page.inputValue('#program'),'163');
    assert.equal(await page.locator('#university option').count(),4);
    assert.equal(await page.locator('#format').count(),0);
    assert.match(await page.innerText('#detail'),/384,3/);
    await page.selectOption('#year','2027');
    await page.waitForSelector('.outcomes');
    assert(await page.isDisabled('#weight'));
    await page.selectOption('#year','2026');
    await page.selectOption('#method','mean');
    await page.waitForSelector('.outcomes');
    assert.match(await page.innerText('#detail'),/383,3/);
    await page.selectOption('#scope','direction');
    await page.waitForSelector('.outcomes');
    await page.selectOption('#university','1');
    await page.waitForSelector('.outcomes');
    assert.equal(await page.locator('.outcomes').first().locator('tbody tr').count(),1);
    await page.click('a[href="recommendations.html"]');
    await page.waitForSelector('#searchBtn:enabled');
    await page.fill('#userIdInput','2');
    await page.click('#searchBtn');
    await page.waitForSelector('.uni-card');
    assert.equal(await page.locator('.uni-card').count(),5);
    await page.click('a[href="simulation.html"]');
    await page.waitForSelector('#extendedResults',{timeout:90000});
    assert.equal(await page.innerText('#simStatus'),'Завершено');
    for (const [file, selector] of [['index','#dashboard'],['catalog','#matrix tr'],['forecast','.outcomes'],['recommendations','#picker'],['simulation','#extendedResults']]){
      await page.goto(root+'/'+file+'.html');
      await page.waitForSelector(selector);
      for(const width of [360,1366,1920,2560]){
        await page.setViewportSize({width,height:900});
        const layout=await page.evaluate(()=>({
          left:document.querySelector('.sidebar').getBoundingClientRect().left,
          overflow:document.documentElement.scrollWidth>innerWidth
        }));
        assert.deepEqual(layout,{left:0,overflow:false},file+' '+width);
      }
    }
    assert.deepEqual(errors,[]);
    console.log('Five pages verified in Chromium at desktop and mobile widths.');
  }finally{await browser.close();}
}
verifyAPI().then(verifyUI).catch(err=>{console.error(err);process.exitCode=1;});
